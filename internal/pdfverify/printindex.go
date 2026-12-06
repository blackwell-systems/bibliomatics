package pdfverify

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// IndexEntry declares the physical index page, term and rendered destination
// names. Numeric labels are derived from the PDF, not supplied as expectations.
type IndexEntry struct {
	Page         int      `json:"page"`
	Term         string   `json:"term"`
	Column       int      `json:"column,omitempty"`
	Destinations []string `json:"destinations"`
	Separator    string   `json:"separator,omitempty"`
	ReferenceLabel string `json:"reference_label,omitempty"`
	AllowWrapped bool     `json:"allow_wrapped,omitempty"`
}

// IndexColumn is an explicit horizontal extraction region in 72-dpi PDF points.
type IndexColumn struct {
	X     int `json:"x_pt"`
	Width int `json:"width_pt"`
}
type PrintIndex struct {
	FirstNumberedPage int           `json:"first_numbered_page"`
	FirstLabel        int           `json:"first_label"`
	Entries           []IndexEntry  `json:"entries"`
	Columns           []IndexColumn `json:"columns,omitempty"`
	DestinationMode   string        `json:"destination_mode,omitempty"`
	RequireAscending  bool          `json:"require_ascending,omitempty"`
}
type IndexResult struct {
	Page     int    `json:"page"`
	Term     string `json:"term"`
	Column   int    `json:"column,omitempty"`
	Expected []int  `json:"expected"`
	Actual   []int  `json:"actual"`
	Passed   bool   `json:"passed"`
	ResolvedDestinations []string `json:"resolved_destinations,omitempty"`
}

func (p PrintIndex) validate(pages int) error {
	if p.FirstNumberedPage < 1 || p.FirstLabel < 1 || p.FirstLabel > 1000000 || (pages > 0 && p.FirstNumberedPage > pages) || len(p.Entries) == 0 {
		return fmt.Errorf("invalid print-index numbering or empty entries")
	}
	if p.DestinationMode != "" && p.DestinationMode != "source-anchor" {
		return fmt.Errorf("unsupported print-index destination mode %q", p.DestinationMode)
	}
	previousEnd := 0
	for _, c := range p.Columns {
		if c.X < previousEnd || c.Width <= 0 || c.X > 100000 || c.Width > 100000 || c.X+c.Width > 100000 {
			return fmt.Errorf("invalid or overlapping print-index columns")
		}
		previousEnd = c.X + c.Width
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		term := strings.Join(strings.Fields(e.Term), " ")
		key := strconv.Itoa(e.Page) + ":" + strconv.Itoa(e.Column) + ":" + term
		if e.Column < 0 || (len(p.Columns) == 0 && e.Column != 0) || (len(p.Columns) > 0 && e.Column >= len(p.Columns)) || e.Page < 1 || (pages > 0 && e.Page > pages) || term == "" || strings.ContainsAny(e.Term, "\r\n") || len(e.Destinations) == 0 || seen[key] {
			return fmt.Errorf("invalid or duplicate print-index entry %q", e.Term)
		}
		if e.Separator != "" && e.Separator != ":" && e.Separator != "," && e.Separator != " " {
			return fmt.Errorf("unsupported print-index separator %q", e.Separator)
		}
		if e.ReferenceLabel != "" && (strings.TrimSpace(e.ReferenceLabel) != e.ReferenceLabel ||
			len(strings.Fields(e.ReferenceLabel)) != 1 || strings.ContainsAny(e.ReferenceLabel, ",0123456789") ||
			len(e.ReferenceLabel) > 32) {
			return fmt.Errorf("invalid print-index reference label")
		}
		seen[key] = true
		for _, d := range e.Destinations {
			if strings.TrimSpace(d) == "" {
				return fmt.Errorf("empty print-index destination")
			}
		}
	}
	return nil
}

var numericReferences = regexp.MustCompile(`^[0-9]+(?:\s*,\s*[0-9]+)*$`)

// Vivliostyle's destination names encode URL punctuation as :hhhh. Decode
// only this known namespace, then compare the actual URI fragment, not a
// substring or suffix. Exact source-ID destinations remain supported.
var vivEscape = regexp.MustCompile(`:[0-9a-fA-F]{4}`)

func sourceAnchor(name string) string {
	encoded, ok := strings.CutPrefix(name, "viv-id-")
	if !ok {
		return name
	}
	decoded := vivEscape.ReplaceAllStringFunc(encoded, func(s string) string {
		n, _ := strconv.ParseUint(s[1:], 16, 16)
		return string(rune(n))
	})
	if !utf8.ValidString(decoded) || strings.ContainsRune(decoded, '\uFFFD') {
		return ""
	}
	u, err := url.Parse(decoded)
	if err != nil || u.Fragment == "" {
		return ""
	}
	return u.Fragment
}

func destinationLookup(p PrintIndex, dests map[string]int) map[string][]string {
	out := map[string][]string{}
	if p.DestinationMode != "source-anchor" {
		return out
	}
	for name := range dests {
		if anchor := sourceAnchor(name); anchor != "" {
			out[anchor] = append(out[anchor], name)
		}
	}
	return out
}

func resolveLabels(p PrintIndex, e IndexEntry, dests map[string]int, lookup map[string][]string) ([]int, []string, error) {
	out := []int{}
	var resolved []string
	for _, target := range e.Destinations {
		name := target
		if p.DestinationMode == "source-anchor" {
			matches := lookup[target]
			if len(matches) != 1 {
				return nil, nil, fmt.Errorf("source anchor %q has %d destination matches; expected one", target, len(matches))
			}
			name = matches[0]
			resolved = append(resolved, name)
		}
		page := dests[name]
		if page < p.FirstNumberedPage {
			return nil, nil, fmt.Errorf("destination %q absent or outside numbered pages", name)
		}
		out = append(out, p.FirstLabel+page-p.FirstNumberedPage)
	}
	return out, resolved, nil
}

// parseIndexRow is intentionally strict: one complete term and a comma-separated
// decimal list on a single extracted line, optionally separated by a comma.
// No guesses about columns or ranges.
func parseIndexRow(text, term string) ([]int, error) {
	term = strings.Join(strings.Fields(term), " ")
	var matches [][]int
	for _, line := range strings.Split(text, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		tail, ok := strings.CutPrefix(line, term+",")
		if ok {
			tail = strings.TrimSpace(tail)
		} else {
			tail, ok = strings.CutPrefix(line, term+" ")
		}
		if !ok || !numericReferences.MatchString(tail) {
			continue
		}
		labels := []int{}
		for _, n := range strings.Split(tail, ",") {
			v, err := strconv.Atoi(strings.TrimSpace(n))
			if err != nil || v < 1 {
				return nil, fmt.Errorf("invalid printed page number")
			}
			labels = append(labels, v)
		}
		matches = append(matches, labels)
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("expected exactly one matching single-line index entry, got %d", len(matches))
	}
	return matches[0], nil
}

// The legacy parser remains the default. Opt-in syntax supports a labelled
// decimal list and same-region continuation at a comma or incomplete label.
// It never skips a blank line or joins a different entry/column.
func parseConfiguredRow(text string, e IndexEntry) ([]int, error) {
	if e.Separator == "" && e.ReferenceLabel == "" && !e.AllowWrapped {
		return parseIndexRow(text, e.Term)
	}
	term := strings.Join(strings.Fields(e.Term), " ")
	prefix := term + e.Separator
	if e.Separator == "" {
		prefix = term + ","
	}
	unit := `[0-9]+`
	if e.ReferenceLabel != "" {
		unit = regexp.QuoteMeta(e.ReferenceLabel) + `\s+[0-9]+`
	}
	pattern := regexp.MustCompile(`^` + unit + `(?:\s*,\s*` + unit + `)*package pdfverify

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// IndexEntry declares the physical index page, term and rendered destination
// names. Numeric labels are derived from the PDF, not supplied as expectations.
type IndexEntry struct {
	Page         int      `json:"page"`
	Term         string   `json:"term"`
	Column       int      `json:"column,omitempty"`
	Destinations []string `json:"destinations"`
	Separator    string   `json:"separator,omitempty"`
	ReferenceLabel string `json:"reference_label,omitempty"`
	AllowWrapped bool     `json:"allow_wrapped,omitempty"`
}

// IndexColumn is an explicit horizontal extraction region in 72-dpi PDF points.
type IndexColumn struct {
	X     int `json:"x_pt"`
	Width int `json:"width_pt"`
}
type PrintIndex struct {
	FirstNumberedPage int           `json:"first_numbered_page"`
	FirstLabel        int           `json:"first_label"`
	Entries           []IndexEntry  `json:"entries"`
	Columns           []IndexColumn `json:"columns,omitempty"`
	DestinationMode   string        `json:"destination_mode,omitempty"`
	RequireAscending  bool          `json:"require_ascending,omitempty"`
}
type IndexResult struct {
	Page     int    `json:"page"`
	Term     string `json:"term"`
	Column   int    `json:"column,omitempty"`
	Expected []int  `json:"expected"`
	Actual   []int  `json:"actual"`
	Passed   bool   `json:"passed"`
	ResolvedDestinations []string `json:"resolved_destinations,omitempty"`
}

func (p PrintIndex) validate(pages int) error {
	if p.FirstNumberedPage < 1 || p.FirstLabel < 1 || p.FirstLabel > 1000000 || (pages > 0 && p.FirstNumberedPage > pages) || len(p.Entries) == 0 {
		return fmt.Errorf("invalid print-index numbering or empty entries")
	}
	if p.DestinationMode != "" && p.DestinationMode != "source-anchor" {
		return fmt.Errorf("unsupported print-index destination mode %q", p.DestinationMode)
	}
	previousEnd := 0
	for _, c := range p.Columns {
		if c.X < previousEnd || c.Width <= 0 || c.X > 100000 || c.Width > 100000 || c.X+c.Width > 100000 {
			return fmt.Errorf("invalid or overlapping print-index columns")
		}
		previousEnd = c.X + c.Width
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		term := strings.Join(strings.Fields(e.Term), " ")
		key := strconv.Itoa(e.Page) + ":" + strconv.Itoa(e.Column) + ":" + term
		if e.Column < 0 || (len(p.Columns) == 0 && e.Column != 0) || (len(p.Columns) > 0 && e.Column >= len(p.Columns)) || e.Page < 1 || (pages > 0 && e.Page > pages) || term == "" || strings.ContainsAny(e.Term, "\r\n") || len(e.Destinations) == 0 || seen[key] {
			return fmt.Errorf("invalid or duplicate print-index entry %q", e.Term)
		}
		if e.Separator != "" && e.Separator != ":" && e.Separator != "," && e.Separator != " " {
			return fmt.Errorf("unsupported print-index separator %q", e.Separator)
		}
		if e.ReferenceLabel != "" && (strings.TrimSpace(e.ReferenceLabel) != e.ReferenceLabel ||
			len(strings.Fields(e.ReferenceLabel)) != 1 || strings.ContainsAny(e.ReferenceLabel, ",0123456789") ||
			len(e.ReferenceLabel) > 32) {
			return fmt.Errorf("invalid print-index reference label")
		}
		seen[key] = true
		for _, d := range e.Destinations {
			if strings.TrimSpace(d) == "" {
				return fmt.Errorf("empty print-index destination")
			}
		}
	}
	return nil
}

var numericReferences = regexp.MustCompile(`^[0-9]+(?:\s*,\s*[0-9]+)*$`)

// Vivliostyle's destination names encode URL punctuation as :hhhh. Decode
// only this known namespace, then compare the actual URI fragment, not a
// substring or suffix. Exact source-ID destinations remain supported.
var vivEscape = regexp.MustCompile(`:[0-9a-fA-F]{4}`)

func sourceAnchor(name string) string {
	encoded, ok := strings.CutPrefix(name, "viv-id-")
	if !ok {
		return name
	}
	decoded := vivEscape.ReplaceAllStringFunc(encoded, func(s string) string {
		n, _ := strconv.ParseUint(s[1:], 16, 16)
		return string(rune(n))
	})
	if !utf8.ValidString(decoded) || strings.ContainsRune(decoded, '\uFFFD') {
		return ""
	}
	u, err := url.Parse(decoded)
	if err != nil || u.Fragment == "" {
		return ""
	}
	return u.Fragment
}

func destinationLookup(p PrintIndex, dests map[string]int) map[string][]string {
	out := map[string][]string{}
	if p.DestinationMode != "source-anchor" {
		return out
	}
	for name := range dests {
		if anchor := sourceAnchor(name); anchor != "" {
			out[anchor] = append(out[anchor], name)
		}
	}
	return out
}

func resolveLabels(p PrintIndex, e IndexEntry, dests map[string]int, lookup map[string][]string) ([]int, []string, error) {
	out := []int{}
	var resolved []string
	for _, target := range e.Destinations {
		name := target
		if p.DestinationMode == "source-anchor" {
			matches := lookup[target]
			if len(matches) != 1 {
				return nil, nil, fmt.Errorf("source anchor %q has %d destination matches; expected one", target, len(matches))
			}
			name = matches[0]
			resolved = append(resolved, name)
		}
		page := dests[name]
		if page < p.FirstNumberedPage {
			return nil, nil, fmt.Errorf("destination %q absent or outside numbered pages", name)
		}
		out = append(out, p.FirstLabel+page-p.FirstNumberedPage)
	}
	return out, resolved, nil
}

// parseIndexRow is intentionally strict: one complete term and a comma-separated
// decimal list on a single extracted line, optionally separated by a comma.
// No guesses about columns or ranges.
func parseIndexRow(text, term string) ([]int, error) {
	term = strings.Join(strings.Fields(term), " ")
	var matches [][]int
	for _, line := range strings.Split(text, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		tail, ok := strings.CutPrefix(line, term+",")
		if ok {
			tail = strings.TrimSpace(tail)
		} else {
			tail, ok = strings.CutPrefix(line, term+" ")
		}
		if !ok || !numericReferences.MatchString(tail) {
			continue
		}
		labels := []int{}
		for _, n := range strings.Split(tail, ",") {
			v, err := strconv.Atoi(strings.TrimSpace(n))
			if err != nil || v < 1 {
				return nil, fmt.Errorf("invalid printed page number")
			}
			labels = append(labels, v)
		}
		matches = append(matches, labels)
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("expected exactly one matching single-line index entry, got %d", len(matches))
	}
	return matches[0], nil
}

)
	lines := strings.Split(text, "\n")
	var matches [][]int
	for i, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		tail, ok := strings.CutPrefix(line, prefix)
		if !ok && e.Separator == "" {
			tail, ok = strings.CutPrefix(line, term+" ")
		}
		if !ok {
			continue
		}
		tail = strings.TrimSpace(tail)
		if e.AllowWrapped {
			for j := i + 1; j < len(lines); j++ {
				next := strings.Join(strings.Fields(lines[j]), " ")
				if next == "" {
					break
				}
				dangling := strings.HasSuffix(tail, ",") ||
					(e.ReferenceLabel != "" && strings.HasSuffix(tail, e.ReferenceLabel))
				if !dangling && tail != "" && !strings.HasPrefix(next, ",") {
					break
				}
				tail += " " + next
				tail = strings.TrimSpace(tail)
				// A complete next row has a term, not a decimal reference.
				// A malformed continuation will fail the grammar below.
			}
		}
		if !pattern.MatchString(tail) {
			return nil, fmt.Errorf("malformed index entry or unsupported continuation")
		}
		var labels []int
		for _, n := range strings.Split(tail, ",") {
			n = strings.TrimSpace(n)
			if e.ReferenceLabel != "" {
				n = strings.TrimSpace(strings.TrimPrefix(n, e.ReferenceLabel))
			}
			v, err := strconv.Atoi(n)
			if err != nil || v < 1 {
				return nil, fmt.Errorf("invalid printed page number")
			}
			labels = append(labels, v)
		}
		matches = append(matches, labels)
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("expected exactly one matching configured index entry, got %d", len(matches))
	}
	return matches[0], nil
}

func (r *Report) inspectIndex(ctx context.Context, file string, p PrintIndex, geometry [][2]float64) error {
	r.Index = []IndexResult{}
	texts := map[[2]int]string{}
	lookup := destinationLookup(p, r.Destinations)
	for _, e := range p.Entries {
		row := IndexResult{Page: e.Page, Term: e.Term, Column: e.Column, Expected: []int{}, Actual: []int{}}
		expected, resolved, err := resolveLabels(p, e, r.Destinations, lookup)
		if err != nil {
			r.add("print-index", e.Page, e.Term+": "+err.Error())
		} else if e.Page > r.Pages {
			r.add("print-index", e.Page, e.Term+": index page absent")
		} else {
			row.Expected = expected
			row.ResolvedDestinations = resolved
			key := [2]int{e.Page, e.Column}
			text, ok := texts[key]
			if !ok {
				page := strconv.Itoa(e.Page)
				args := []string{"-f", page, "-l", page, "-layout", "-cropbox", "-r", "72", "-enc", "UTF-8"}
				if len(p.Columns) > 0 {
					column := p.Columns[e.Column]
					size := geometry[e.Page-1]
					if float64(column.X+column.Width) > math.Ceil(size[0]) {
						return fmt.Errorf("index column extends past page %d", e.Page)
					}
					args = append(args, "-x", strconv.Itoa(column.X), "-W", strconv.Itoa(column.Width), "-H", strconv.Itoa(int(math.Ceil(size[1]))))
				}
				data, err := run(ctx, "pdftotext", append(args, file, "-")...)
				if err != nil {
					return err
				}
				text = string(data)
				texts[key] = text
			}
			actual, err := parseConfiguredRow(text, e)
			if err != nil {
				r.add("print-index", e.Page, e.Term+": "+err.Error())
			} else {
				row.Actual = actual
				row.Passed = slices.Equal(expected, actual) && (!p.RequireAscending || slices.IsSorted(actual))
				if p.RequireAscending && !slices.IsSorted(actual) {
					r.add("print-index-order", e.Page, e.Term+": printed page labels are not ascending")
				}
				if !slices.Equal(expected, actual) {
					r.add("print-index", e.Page, fmt.Sprintf("%s: expected %v, got %v", e.Term, expected, actual))
				}
			}
		}
		r.Index = append(r.Index, row)
	}
	return nil
}
