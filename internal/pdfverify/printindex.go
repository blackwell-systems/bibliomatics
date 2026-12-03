package pdfverify

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// IndexEntry declares the physical index page, term and rendered destination
// names. Numeric labels are derived from the PDF, not supplied as expectations.
type IndexEntry struct {
	Page int `json:"page"`
	Term string `json:"term"`
	Destinations []string `json:"destinations"`
}
type PrintIndex struct {
	FirstNumberedPage int `json:"first_numbered_page"`
	FirstLabel int `json:"first_label"`
	Entries []IndexEntry `json:"entries"`
}
type IndexResult struct {
	Page int `json:"page"`
	Term string `json:"term"`
	Expected []int `json:"expected"`
	Actual []int `json:"actual"`
	Passed bool `json:"passed"`
}

func (p PrintIndex) validate(pages int) error {
	if p.FirstNumberedPage < 1 || p.FirstLabel < 1 || p.FirstLabel > 1000000 || (pages > 0 && p.FirstNumberedPage > pages) || len(p.Entries) == 0 {
		return fmt.Errorf("invalid print-index numbering or empty entries")
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		term := strings.Join(strings.Fields(e.Term), " ")
		key := strconv.Itoa(e.Page)+":"+term
		if e.Page < 1 || (pages > 0 && e.Page > pages) || term == "" || strings.ContainsAny(e.Term, "\r\n") || len(e.Destinations) == 0 || seen[key] {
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
	sort.Ints(out)
	return slices.Compact(out), nil
}

// parseIndexRow is intentionally strict: one complete term and a comma-separated
// decimal list on a single extracted line. No guesses about columns or ranges.
func parseIndexRow(text, term string) ([]int, error) {
	term = strings.Join(strings.Fields(term), " ")
	var matches [][]int
	for _, line := range strings.Split(text, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		tail, ok := strings.CutPrefix(line, term+" ")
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

func (r *Report) inspectIndex(ctx context.Context, file string, p PrintIndex) error {
	r.Index = []IndexResult{}
	texts := map[int]string{}
	for _, e := range p.Entries {
		row := IndexResult{Page:e.Page, Term:e.Term, Expected:[]int{}, Actual:[]int{}}
		expected, err := expectedLabels(p,e,r.Destinations)
		if err != nil {
			r.add("print-index", e.Page, e.Term+": "+err.Error())
		} else if e.Page > r.Pages {
			r.add("print-index", e.Page, e.Term+": index page absent")
		} else {
			row.Expected = expected
			text, ok := texts[e.Page]
			if !ok {
				page := strconv.Itoa(e.Page)
				data, err := run(ctx,"pdftotext","-f",page,"-l",page,"-layout","-enc","UTF-8",file,"-")
				if err != nil {
					return err
				}
				text = string(data)
				texts[e.Page] = text
			}
			actual, err := parseIndexRow(text,e.Term)
			if err != nil {
				r.add("print-index",e.Page,e.Term+": "+err.Error())
			} else {
				row.Actual = actual
				row.Passed = slices.Equal(expected,actual)
				if !row.Passed {
					r.add("print-index",e.Page,fmt.Sprintf("%s: expected %v, got %v",e.Term,expected,actual))
				}
			}
		}
		r.Index = append(r.Index,row)
	}
	return nil
}
