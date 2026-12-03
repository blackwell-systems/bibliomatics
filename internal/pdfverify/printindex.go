package pdfverify

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// IndexEntry declares the physical index page, term and rendered destination
// names. Numeric labels are derived from the PDF, not supplied as expectations.
type IndexEntry struct {
	Page         int      `json:"page"`
	Term         string   `json:"term"`
	Column       int      `json:"column,omitempty"`
	Destinations []string `json:"destinations"`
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
}
type IndexResult struct {
	Page     int    `json:"page"`
	Term     string `json:"term"`
	Column   int    `json:"column,omitempty"`
	Expected []int  `json:"expected"`
	Actual   []int  `json:"actual"`
	Passed   bool   `json:"passed"`
}

func (p PrintIndex) validate(pages int) error {
	if p.FirstNumberedPage < 1 || p.FirstLabel < 1 || p.FirstLabel > 1000000 || (pages > 0 && p.FirstNumberedPage > pages) || len(p.Entries) == 0 {
		return fmt.Errorf("invalid print-index numbering or empty entries")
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

func expectedLabels(p PrintIndex, e IndexEntry, dests map[string]int) ([]int, error) {
	out := []int{}
	for _, name := range e.Destinations {
		page := dests[name]
		if page < p.FirstNumberedPage {
			return out, fmt.Errorf("destination %q absent or outside numbered pages", name)
		}
		out = append(out, p.FirstLabel+page-p.FirstNumberedPage)
	}
	return out, nil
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

func (r *Report) inspectIndex(ctx context.Context, file string, p PrintIndex, geometry [][2]float64) error {
	r.Index = []IndexResult{}
	texts := map[[2]int]string{}
	for _, e := range p.Entries {
		row := IndexResult{Page: e.Page, Term: e.Term, Column: e.Column, Expected: []int{}, Actual: []int{}}
		expected, err := expectedLabels(p, e, r.Destinations)
		if err != nil {
			r.add("print-index", e.Page, e.Term+": "+err.Error())
		} else if e.Page > r.Pages {
			r.add("print-index", e.Page, e.Term+": index page absent")
		} else {
			row.Expected = expected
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
			actual, err := parseIndexRow(text, e.Term)
			if err != nil {
				r.add("print-index", e.Page, e.Term+": "+err.Error())
			} else {
				row.Actual = actual
				row.Passed = slices.Equal(expected, actual)
				if !row.Passed {
					r.add("print-index", e.Page, fmt.Sprintf("%s: expected %v, got %v", e.Term, expected, actual))
				}
			}
		}
		r.Index = append(r.Index, row)
	}
	return nil
}
