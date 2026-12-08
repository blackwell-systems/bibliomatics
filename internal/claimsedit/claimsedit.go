// Package claimsedit records an author's claim status transitions in a
// claims registry by editing only the targeted rows. Every byte outside the
// edited members is preserved: key order, unknown fields, spacing, escaping
// and the trailing newline. A transition records the author's status; it is
// not review or approval.
package claimsedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

// Op is a status transition.
type Op string

const (
	// Promote records pending claims as verified, with the version or
	// evidence revision they were checked against.
	Promote Op = "promote"
	// Reopen records verified claims as pending again and removes their
	// verified_against value.
	Reopen Op = "reopen"
)

// Request names the rows to change.
type Request struct {
	Op              Op
	IDs             []string
	VerifiedAgainst string
}

// Change is one edited row, before and after, as it appears in the file.
type Change struct {
	ID     string
	Before string
	After  string
}

type span struct{ start, end int }

type member struct {
	key   span // the quoted key, including quotes
	value span
}

type row struct {
	id      string
	span    span
	members map[string]member
	order   []string
}

// Apply returns the edited registry and the changed rows. It refuses the
// whole request on any problem, so nothing is half applied.
func Apply(data []byte, req Request) ([]byte, []Change, error) {
	if req.Op != Promote && req.Op != Reopen {
		return nil, nil, fmt.Errorf("unknown transition %q", req.Op)
	}
	if len(req.IDs) == 0 {
		return nil, nil, errors.New("at least one claim ID required")
	}
	if req.Op == Promote && strings.TrimSpace(req.VerifiedAgainst) == "" {
		return nil, nil, errors.New("promote requires a non-empty verified_against value")
	}
	if req.Op == Reopen && req.VerifiedAgainst != "" {
		return nil, nil, errors.New("reopen takes no verified_against value")
	}
	rows, err := scan(data)
	if err != nil {
		return nil, nil, err
	}
	byID := map[string][]int{}
	for i, r := range rows {
		byID[r.id] = append(byID[r.id], i)
	}
	wanted := map[string]bool{}
	targets := []int{}
	for _, id := range req.IDs {
		if id == "" || wanted[id] {
			return nil, nil, fmt.Errorf("empty or repeated claim ID %q", id)
		}
		wanted[id] = true
		switch len(byID[id]) {
		case 0:
			return nil, nil, fmt.Errorf("unknown claim ID %s", id)
		case 1:
		default:
			return nil, nil, fmt.Errorf("claim ID %s appears more than once in the registry", id)
		}
		targets = append(targets, byID[id][0])
	}
	// Edit from the end of the file so earlier offsets stay valid.
	edits := []edit{}
	changes := make([]Change, 0, len(targets))
	for _, i := range targets {
		r := rows[i]
		var entry validation.EditorialEntry
		if err := json.Unmarshal(data[r.span.start:r.span.end], &entry); err != nil {
			return nil, nil, fmt.Errorf("claim %s: %w", r.id, err)
		}
		rowEdits, err := transition(data, r, entry, req)
		if err != nil {
			return nil, nil, fmt.Errorf("claim %s: %w", r.id, err)
		}
		edits = append(edits, rowEdits...)
		changes = append(changes, Change{ID: r.id, Before: string(data[r.span.start:r.span.end])})
	}
	out := applyEdits(data, edits)
	// Validate the result as a whole and the edited rows with check's rules.
	after, err := scan(out)
	if err != nil {
		return nil, nil, fmt.Errorf("edited registry is invalid: %w", err)
	}
	if len(after) != len(rows) {
		return nil, nil, errors.New("edited registry changed its row count")
	}
	edited := []validation.EditorialEntry{}
	for n, i := range targets {
		r := after[i]
		changes[n].After = string(out[r.span.start:r.span.end])
		var entry validation.EditorialEntry
		if err := json.Unmarshal(out[r.span.start:r.span.end], &entry); err != nil {
			return nil, nil, err
		}
		edited = append(edited, entry)
	}
	anyAnchor := func(string) bool { return true }
	for _, issue := range validation.EditorialIssues("claims", edited, anyAnchor) {
		return nil, nil, fmt.Errorf("claim %s would be invalid: %s", issue.Where, issue.Message)
	}
	return out, changes, nil
}

func transition(data []byte, r row, entry validation.EditorialEntry, req Request) ([]edit, error) {
	status, ok := r.members["status"]
	if !ok {
		return nil, errors.New("no status field")
	}
	against, hasAgainst := r.members["verified_against"]
	switch req.Op {
	case Promote:
		if entry.Status != "pending" {
			return nil, fmt.Errorf("status is %q; only pending claims can be promoted", entry.Status)
		}
		value, err := encodeString(req.VerifiedAgainst)
		if err != nil {
			return nil, err
		}
		edits := []edit{{status.value, `"verified"`}}
		if hasAgainst {
			return append(edits, edit{against.value, value}), nil
		}
		// Insert after status, copying the separator before the status key
		// and the spacing around its colon, so the new member matches.
		sep := data[precedingSeparator(data, r, status):status.key.start]
		colon := data[status.key.end:status.value.start]
		insert := "," + string(sep) + `"verified_against"` + string(colon) + value
		return append(edits, edit{span{status.value.end, status.value.end}, insert}), nil
	default:
		if entry.Status != "verified" {
			return nil, fmt.Errorf("status is %q; only verified claims can be reopened", entry.Status)
		}
		edits := []edit{{status.value, `"pending"`}}
		if hasAgainst {
			edits = append(edits, edit{removal(data, r, "verified_against", against), ""})
		}
		return edits, nil
	}
}

// precedingSeparator returns the offset just after the comma or opening
// brace before a member's key, so the whitespace between them can be copied.
func precedingSeparator(data []byte, r row, m member) int {
	i := m.key.start - 1
	for i > r.span.start && isSpace(data[i]) {
		i--
	}
	return i + 1
}

// removal returns the span to delete for one member: from the comma before
// it, or, for the first member, through the comma and spacing after it.
func removal(data []byte, r row, key string, m member) span {
	first := r.order[0] == key
	if !first {
		i := m.key.start - 1
		for isSpace(data[i]) {
			i--
		}
		// data[i] is the comma that precedes this member.
		return span{i, m.value.end}
	}
	j := m.value.end
	for isSpace(data[j]) {
		j++
	}
	if data[j] == ',' {
		j++
		for isSpace(data[j]) {
			j++
		}
	}
	return span{m.key.start, j}
}

type edit struct {
	at   span
	text string
}

func applyEdits(data []byte, edits []edit) []byte {
	// Apply in descending offset order.
	for i := 1; i < len(edits); i++ {
		for j := i; j > 0 && edits[j].at.start > edits[j-1].at.start; j-- {
			edits[j], edits[j-1] = edits[j-1], edits[j]
		}
	}
	out := append([]byte(nil), data...)
	for _, e := range edits {
		out = append(out[:e.at.start:e.at.start], append([]byte(e.text), out[e.at.end:]...)...)
	}
	return out
}

func encodeString(s string) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// scan locates every top-level row and its members by byte offset.
func scan(data []byte) ([]row, error) {
	if !json.Valid(data) {
		return nil, errors.New("registry is not valid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, errors.New("registry must contain a row array")
	}
	rows := []row{}
	for dec.More() {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		end := int(dec.InputOffset())
		start := end - len(raw)
		if start < 0 || !bytes.Equal(data[start:end], raw) {
			return nil, errors.New("cannot locate registry row")
		}
		r, err := scanRow(data, span{start, end})
		if err != nil {
			return nil, err
		}
		rows = append(rows, r)
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim(']') {
		return nil, errors.New("registry must contain a row array")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the registry array")
	}
	return rows, nil
}

func scanRow(data []byte, s span) (row, error) {
	r := row{span: s, members: map[string]member{}}
	body := data[s.start:s.end]
	dec := json.NewDecoder(bytes.NewReader(body))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return r, errors.New("every registry row must be an object")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return r, err
		}
		key := tok.(string)
		keyEnd := int(dec.InputOffset())
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return r, err
		}
		valueEnd := int(dec.InputOffset())
		valueStart := valueEnd - len(raw)
		if _, dup := r.members[key]; dup {
			return r, fmt.Errorf("row has a repeated %q field", key)
		}
		quoted, _ := encodeString(key)
		keyStart := keyEnd - len(quoted)
		if keyStart < 0 || string(body[keyStart:keyEnd]) != quoted || !bytes.Equal(body[valueStart:valueEnd], raw) {
			if key == "status" || key == "verified_against" || key == "id" {
				return r, fmt.Errorf("cannot locate the %q field; write the key without escapes", key)
			}
		}
		r.members[key] = member{key: span{s.start + keyStart, s.start + keyEnd}, value: span{s.start + valueStart, s.start + valueEnd}}
		r.order = append(r.order, key)
		if key == "id" {
			_ = json.Unmarshal(raw, &r.id)
		}
	}
	return r, nil
}
