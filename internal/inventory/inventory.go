// Package inventory reconciles language-independent API inventories with editorial evidence.
package inventory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
)

type Scope struct {
	Language string `json:"language"`
	Library  string `json:"library"`
	Version  string `json:"version"`
	Target   string `json:"target"`
}
type Symbol struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Signature  string `json:"signature"`
	Deprecated bool   `json:"deprecated,omitempty"`
}
type Inventory struct {
	SchemaVersion int      `json:"schema_version"`
	Scope         Scope    `json:"scope"`
	Provider      string   `json:"provider"`
	Symbols       []Symbol `json:"symbols"`
}
type Disposition struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Section     string `json:"section,omitempty"`
	Evidence    string `json:"evidence,omitempty"`
	Reviewer    string `json:"reviewer,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
}
type Plan struct {
	SchemaVersion int           `json:"schema_version"`
	Scope         Scope         `json:"scope"`
	Rows          []Disposition `json:"rows"`
}
type Row struct {
	Symbol
	Status              string `json:"status"`
	Section             string `json:"section,omitempty"`
	Fingerprint         string `json:"fingerprint"`
	Evidence            string `json:"evidence,omitempty"`
	Reviewer            string `json:"reviewer,omitempty"`
	ReviewedFingerprint string `json:"reviewed_fingerprint,omitempty"`
	Rationale           string `json:"rationale,omitempty"`
}
type Report struct {
	SchemaVersion       int            `json:"schema_version"`
	Scope               Scope          `json:"scope"`
	DocumentFingerprint string         `json:"document_fingerprint"`
	Total               int            `json:"total"`
	States              map[string]int `json:"states"`
	Unplanned           int            `json:"unplanned"`
	Rows                []Row          `json:"rows"`
	Errors              []string       `json:"errors"`
	Complete            bool           `json:"complete"`
}

func read[T any](name string) (T, error) {
	var v T
	b, err := os.ReadFile(name)
	if err != nil {
		return v, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&v); err != nil {
		return v, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return v, fmt.Errorf("trailing JSON data in %s", name)
	}
	return v, nil
}
func nonempty(s string) bool { return strings.TrimSpace(s) != "" }
func validScope(s Scope) bool {
	return nonempty(s.Language) && nonempty(s.Library) && nonempty(s.Version) && nonempty(s.Target)
}
func ReadInventory(name string) (Inventory, error) {
	v, err := read[Inventory](name)
	if err == nil {
		err = v.Validate()
	}
	return v, err
}
func ReadPlan(name string) (Plan, error) { return read[Plan](name) }

func (v Inventory) Validate() error {
	if v.SchemaVersion != 1 || !validScope(v.Scope) || !nonempty(v.Provider) || len(v.Symbols) == 0 {
		return fmt.Errorf("inventory requires schema 1, scope, provider and nonempty symbols")
	}
	seen := map[string]bool{}
	for _, s := range v.Symbols {
		if !nonempty(s.ID) || strings.TrimSpace(s.ID) != s.ID || strings.ContainsAny(s.ID, "\r\n\x00") ||
			!nonempty(s.Kind) || !nonempty(s.Name) || !nonempty(s.Signature) || seen[s.ID] {
			return fmt.Errorf("invalid or duplicate inventory symbol %q", s.ID)
		}
		seen[s.ID] = true
	}
	return nil
}

func DocumentFingerprint(d document.Document) string {
	b, _ := json.Marshal(d)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Fingerprint binds review evidence to the exact scope and declaration.
// A version, target, signature or deprecation change invalidates that review.
func Fingerprint(scope Scope, s Symbol) string {
	b, _ := json.Marshal(struct {
		Scope  Scope  `json:"scope"`
		Symbol Symbol `json:"symbol"`
	}{scope, s})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func Reconcile(v Inventory, plan Plan, doc document.Document) Report {
	r := Report{SchemaVersion: 1, Scope: v.Scope, DocumentFingerprint: DocumentFingerprint(doc), Total: len(v.Symbols), States: map[string]int{}, Rows: []Row{}, Errors: []string{}}
	if err := v.Validate(); err != nil {
		r.Errors = append(r.Errors, err.Error())
		return r
	}
	if plan.SchemaVersion != 1 || plan.Scope != v.Scope || plan.Rows == nil {
		r.Errors = append(r.Errors, "coverage plan requires schema 1, matching scope and row array")
	}
	for _, finding := range doc.Findings() {
		r.Errors = append(r.Errors, "document: "+finding)
	}
	anchors := map[string]bool{}
	for _, a := range doc.Anchors() {
		anchors[a] = true
	}
	symbols := map[string]Symbol{}
	for _, s := range v.Symbols {
		symbols[s.ID] = s
	}
	rows := map[string]Disposition{}
	for _, row := range plan.Rows {
		if _, ok := symbols[row.ID]; !ok {
			r.Errors = append(r.Errors, "unknown or removed API "+row.ID)
			continue
		}
		if _, ok := rows[row.ID]; ok {
			r.Errors = append(r.Errors, "duplicate disposition "+row.ID)
			continue
		}
		rows[row.ID] = row
	}
	ordered := append([]Symbol(nil), v.Symbols...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	for _, s := range ordered {
		fp := Fingerprint(v.Scope, s)
		row, ok := rows[s.ID]
		status := "unplanned"
		if ok {
			status = row.Status
			bad := func(msg string) { r.Errors = append(r.Errors, s.ID+": "+msg); status = "invalid" }
			switch row.Status {
			case "planned", "drafted", "reviewed", "complete", "excluded":
			default:
				bad("invalid status")
			}
			if row.Section != "" && !anchors[row.Section] {
				bad("unknown section anchor " + row.Section)
			}
			switch row.Status {
			case "drafted", "reviewed", "complete":
				if row.Section == "" {
					bad("section anchor required")
				}
			case "excluded":
				if row.Section != "" || !nonempty(row.Rationale) {
					bad("exclusion requires rationale and no section")
				}
			}
			switch row.Status {
			case "reviewed", "complete", "excluded":
				if !nonempty(row.Evidence) || !nonempty(row.Reviewer) || row.Fingerprint != fp {
					bad("current fingerprint, reviewer and evidence required")
				}
			}
		}
		if status == "unplanned" {
			r.Unplanned++
		} else {
			r.States[status]++
		}
		r.Rows = append(r.Rows, Row{Symbol: s, Status: status, Section: row.Section, Fingerprint: fp, Evidence: row.Evidence, Reviewer: row.Reviewer, ReviewedFingerprint: row.Fingerprint, Rationale: row.Rationale})
	}
	sort.Strings(r.Errors)
	r.Complete = len(r.Errors) == 0 && r.States["complete"]+r.States["excluded"] == r.Total
	return r
}

// ReadReport checks accounting before allowing downstream tools to consume it.
func ReadReport(name string) (Report, error) {
	r, err := read[Report](name)
	if err != nil {
		return r, err
	}
	return validateReport(r)
}

// DecodeReport uses the same accounting checks as ReadReport for sealed bytes.
func DecodeReport(data []byte) (Report, error) {
	var r Report
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("trailing JSON data in coverage report")
	}
	return validateReport(r)
}

func validateReport(r Report) (Report, error) {
	if r.SchemaVersion != 1 || !validScope(r.Scope) || len(r.DocumentFingerprint) != 64 || r.Total <= 0 || len(r.Rows) != r.Total || r.States == nil || r.Errors == nil {
		return r, fmt.Errorf("invalid inventory report")
	}
	seen, counts := map[string]bool{}, map[string]int{}
	for _, row := range r.Rows {
		if !nonempty(row.ID) || seen[row.ID] || row.Fingerprint != Fingerprint(r.Scope, row.Symbol) {
			return r, fmt.Errorf("invalid inventory report row %q", row.ID)
		}
		seen[row.ID] = true
		if row.Status == "reviewed" || row.Status == "complete" || row.Status == "excluded" {
			if !nonempty(row.Evidence) || !nonempty(row.Reviewer) || row.ReviewedFingerprint != row.Fingerprint {
				return r, fmt.Errorf("invalid review evidence for %q", row.ID)
			}
		}
		if (row.Status == "drafted" || row.Status == "reviewed" || row.Status == "complete") && !nonempty(row.Section) {
			return r, fmt.Errorf("missing reported section for %q", row.ID)
		}
		if row.Status == "excluded" && (row.Section != "" || !nonempty(row.Rationale)) {
			return r, fmt.Errorf("invalid reported exclusion for %q", row.ID)
		}
		switch row.Status {
		case "unplanned", "planned", "drafted", "reviewed", "complete", "excluded", "invalid":
			counts[row.Status]++
		default:
			return r, fmt.Errorf("invalid reported state %q", row.Status)
		}
	}
	if counts["unplanned"] != r.Unplanned {
		return r, fmt.Errorf("inconsistent unplanned count")
	}
	delete(counts, "unplanned")
	for k, n := range r.States {
		if n != counts[k] || n <= 0 {
			return r, fmt.Errorf("inconsistent coverage state %s", k)
		}
		delete(counts, k)
	}
	if len(counts) != 0 || r.Complete != (len(r.Errors) == 0 && r.States["complete"]+r.States["excluded"] == r.Total) {
		return r, fmt.Errorf("inconsistent coverage accounting")
	}
	return r, nil
}
