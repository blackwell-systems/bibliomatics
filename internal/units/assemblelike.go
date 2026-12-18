package units

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
)

// The PL4 assembly reuse (ported from examples/pagination/geometry_units.py
// assemble_like): appearances printed from one layout per unit have the same
// object graph after concatenation, differing only in what the content
// streams draw, so the primary assembly's recorded rewrite (destinations,
// links, outline, merged structure tree, parent-tree keys) applies to a
// derived appearance's concatenation unchanged.

var (
	nodeIDValue = regexp.MustCompile(`^u:(?:u[0-9]+-)?node[0-9]+$`)
	dateValue   = regexp.MustCompile(`^u:D:[0-9]{14}`)
)

// sameShape lists where two qpdf JSON values differ, ignoring structure
// node IDs and dates, up to limit.
func sameShape(a, b any, at string, limit int) []string {
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		if ok && (x == y || (nodeIDValue.MatchString(x) && nodeIDValue.MatchString(y)) || (dateValue.MatchString(x) && dateValue.MatchString(y))) {
			return nil
		}
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			break
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			if _, ok := y[k]; !ok {
				return []string{at + ": keys differ"}
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []string
		for _, k := range keys {
			if out = append(out, sameShape(x[k], y[k], at+"/"+k, limit)...); len(out) >= limit {
				break
			}
		}
		return out
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			break
		}
		var out []string
		for i := range x {
			if out = append(out, sameShape(x[i], y[i], fmt.Sprintf("%s[%d]", at, i), limit)...); len(out) >= limit {
				break
			}
		}
		return out
	default:
		if fmt.Sprint(a) == fmt.Sprint(b) {
			return nil
		}
	}
	return []string{fmt.Sprintf("%s: %.60v differs from %.60v", at, a, b)}
}

// stageDifferences lists where two concatenated stages differ in anything
// but stream data, stream lengths, the trailer ID, node IDs and dates.
func stageDifferences(reference, candidate *graph, limit int) []string {
	if fmt.Sprint(reference.header) != fmt.Sprint(candidate.header) {
		return []string{"header"}
	}
	if len(reference.objects) != len(candidate.objects) {
		return []string{fmt.Sprintf("objects: %d and %d", len(reference.objects), len(candidate.objects))}
	}
	keys := make([]string, 0, len(reference.objects))
	for k := range reference.objects {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, key := range keys {
		y, ok := candidate.objects[key]
		if !ok {
			return append(out, key+": missing")
		}
		xe, _ := reference.objects[key].(map[string]any)
		ye, _ := y.(map[string]any)
		var a, b any
		switch {
		case key == "trailer":
			a, b = without(xe["value"], "/ID"), without(ye["value"], "/ID")
		case (xe["stream"] != nil) != (ye["stream"] != nil):
			return append(out, key+": stream and value")
		case xe["stream"] != nil:
			xs, _ := xe["stream"].(map[string]any)
			ys, _ := ye["stream"].(map[string]any)
			a, b = without(xs["dict"], "/Length"), without(ys["dict"], "/Length")
		default:
			a, b = xe["value"], ye["value"]
		}
		if out = append(out, sameShape(a, b, key, limit)...); len(out) >= limit {
			break
		}
	}
	return out
}

func without(v any, key string) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	out := map[string]any{}
	for k, x := range m {
		if k != key {
			out[k] = x
		}
	}
	return out
}

// AssembleLike assembles units, a derived appearance's prints of the layouts
// a primary assembly in primaryWork used, by concatenating them exactly as
// the primary's were and applying the primary's recorded rewrite when the
// two concatenations have the same object graph. It returns the differences
// that refuse the reuse (the caller then assembles in full), or none.
func AssembleLike(units []AssemblyUnit, primaryWork, out, work string) ([]string, error) {
	stage := filepath.Join(work, "stage.pdf")
	args := []string{units[0].PDF, "--pages"}
	for _, u := range units {
		args = append(args, u.PDF, fmt.Sprintf("%d-%d", u.Skip+1, u.Skip+u.Pages))
	}
	if err := runQPDF(append(args, "--", stage)...); err != nil {
		return nil, err
	}
	var reference, candidate *graph
	var errs [2]error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); reference, errs[0] = loadGraph(filepath.Join(primaryWork, "stage.pdf")) }()
	go func() { defer wg.Done(); candidate, errs[1] = loadGraph(stage) }()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	if diff := stageDifferences(reference, candidate, 10); len(diff) > 0 {
		return diff, nil
	}
	if err := runQPDF(stage, "--update-from-json="+filepath.Join(primaryWork, "assemble.json"), out); err != nil {
		return nil, err
	}
	return nil, checkPDF(out)
}
