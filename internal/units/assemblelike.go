package units

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
)

// The PL4 assembly reuse (first prototyped in the PL4 research units runner,
// since removed): appearances printed from one layout per unit have the same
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

// stageDifferences lists where a derived appearance's concatenated stage
// differs from the primary's in what the primary's rewrite relies on: the
// same object numbering, the objects the rewrite replaces, and the objects
// those reference, compared up to stream data, stream lengths, node IDs and
// dates. Paint-only resources (graphics states, shadings, functions and
// patterns) may differ, since the rewrite never touches them and the
// appearance's own values must stay. Objects the rewrite neither writes nor
// references are not compared; every output still passes the full gates.
func stageDifferences(reference, candidate *graph, rewritten map[string]any, limit int) []string {
	if len(reference.objects) != len(candidate.objects) {
		return []string{fmt.Sprintf("objects: %d and %d", len(reference.objects), len(candidate.objects))}
	}
	for k := range reference.objects {
		if _, ok := candidate.objects[k]; !ok {
			return []string{"object numbering differs at " + k}
		}
	}
	compare := map[string]bool{}
	for key, v := range rewritten {
		if _, ok := reference.objects[key]; ok {
			compare[key] = true
		}
		for _, r := range objectRefs(v, nil) {
			if _, done := rewritten["obj:"+r]; !done {
				compare["obj:"+r] = true
			}
		}
		if orig, ok := reference.objects[key]; ok {
			for _, r := range objectRefs(orig, nil) {
				if _, done := rewritten["obj:"+r]; !done {
					compare["obj:"+r] = true
				}
			}
		}
	}
	keys := make([]string, 0, len(compare))
	for k := range compare {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, key := range keys {
		xe, _ := reference.objects[key].(map[string]any)
		ye, _ := candidate.objects[key].(map[string]any)
		if xe == nil || ye == nil {
			continue
		}
		var a, b any
		switch {
		case key == "trailer":
			a, b = without(xe["value"], "/ID"), without(ye["value"], "/ID")
		case (xe["stream"] != nil) != (ye["stream"] != nil):
			return append(out, key+": stream and value")
		case xe["stream"] != nil:
			xs, _ := xe["stream"].(map[string]any)
			ys, _ := ye["stream"].(map[string]any)
			if paintOnly(xs["dict"]) && paintOnly(ys["dict"]) {
				continue
			}
			a, b = without(xs["dict"], "/Length"), without(ys["dict"], "/Length")
		default:
			if paintOnly(xe["value"]) && paintOnly(ye["value"]) {
				continue
			}
			a, b = xe["value"], ye["value"]
		}
		if out = append(out, sameShape(a, b, key, limit)...); len(out) >= limit {
			break
		}
	}
	return out
}

var objectRef = regexp.MustCompile(`^([0-9]+ [0-9]+ R)$`)

// objectRefs collects the indirect references in a qpdf JSON value.
func objectRefs(v any, out []string) []string {
	switch x := v.(type) {
	case string:
		if objectRef.MatchString(x) {
			out = append(out, x)
		}
	case map[string]any:
		for _, y := range x {
			out = objectRefs(y, out)
		}
	case []any:
		for _, y := range x {
			out = objectRefs(y, out)
		}
	}
	return out
}

// paintOnly reports whether a dictionary is a paint-only resource: a
// graphics state (by /Type or, as printed without one, by having only
// graphics state parameters), shading, function or pattern.
func paintOnly(v any) bool {
	d, ok := v.(map[string]any)
	if !ok || len(d) == 0 {
		return false
	}
	if d["/Type"] == "/ExtGState" || d["/Type"] == "/Pattern" {
		return true
	}
	for _, k := range []string{"/ShadingType", "/FunctionType", "/PatternType"} {
		if _, ok := d[k]; ok {
			return true
		}
	}
	for k := range d {
		if !graphicsStateKeys[k] {
			return false
		}
	}
	return true
}

// graphicsStateKeys are the entries of a graphics state parameter
// dictionary (ISO 32000-1, table 58).
var graphicsStateKeys = map[string]bool{"/Type": true, "/LW": true, "/LC": true, "/LJ": true, "/ML": true, "/D": true,
	"/RI": true, "/OP": true, "/op": true, "/OPM": true, "/Font": true, "/BG": true, "/BG2": true, "/UCR": true,
	"/UCR2": true, "/TR": true, "/TR2": true, "/HT": true, "/FL": true, "/SM": true, "/SA": true, "/BM": true,
	"/SMask": true, "/CA": true, "/ca": true, "/AIS": true, "/TK": true}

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

// ReferenceCache holds the full assemblies that derived appearances may
// reuse, each loaded once (the stage's graph and the recorded rewrite).
type ReferenceCache struct {
	mu   sync.Mutex
	refs map[string]*reference
}

type reference struct {
	once      sync.Once
	graph     *graph
	rewritten map[string]any
	err       error
}

func (c *ReferenceCache) get(dir string) (*reference, error) {
	c.mu.Lock()
	if c.refs == nil {
		c.refs = map[string]*reference{}
	}
	r := c.refs[dir]
	if r == nil {
		r = &reference{}
		c.refs[dir] = r
	}
	c.mu.Unlock()
	r.once.Do(func() {
		if r.graph, r.err = loadGraph(filepath.Join(dir, "stage.pdf")); r.err != nil {
			return
		}
		rewrite := filepath.Join(dir, "assemble.json")
		var update struct {
			Qpdf []json.RawMessage `json:"qpdf"`
		}
		b, err := os.ReadFile(rewrite)
		if err != nil {
			r.err = err
			return
		}
		if err := json.Unmarshal(b, &update); err != nil || len(update.Qpdf) != 2 {
			r.err = fmt.Errorf("unreadable rewrite %s", rewrite)
			return
		}
		r.err = json.Unmarshal(update.Qpdf[1], &r.rewritten)
	})
	return r, r.err
}

// AssembleLike assembles units, a derived appearance's prints of the layouts
// that earlier full assemblies (their work directories, in preference order)
// used, by concatenating them exactly as those were and applying the first
// reference's recorded rewrite whose concatenation has the same object graph
// where the rewrite relies on it, with extra qpdf options (for example a
// folio overlay) in the same pass. It returns the reference used, or -1 with
// the first reference's differences (the caller then assembles in full).
func AssembleLike(units []AssemblyUnit, refs []string, cache *ReferenceCache, out, work string, post ...string) (int, []string, error) {
	return assembleLike(units, refs, cache, out, work, true, post...)
}

// assembleLike is AssembleLike that runs qpdf --check on the output only
// when check is set (the caller may check it alongside other gates).
func assembleLike(units []AssemblyUnit, refs []string, cache *ReferenceCache, out, work string, check bool, post ...string) (int, []string, error) {
	stage := filepath.Join(work, "stage.pdf")
	args := []string{units[0].PDF, "--pages"}
	for _, u := range units {
		args = append(args, u.PDF, fmt.Sprintf("%d-%d", u.Skip+1, u.Skip+u.Pages))
	}
	if err := runQPDF(append(args, "--", stage)...); err != nil {
		return -1, nil, err
	}
	candidate, err := loadGraph(stage)
	if err != nil {
		return -1, nil, err
	}
	var first []string
	for k, dir := range refs {
		ref, err := cache.get(dir)
		if err != nil {
			return -1, nil, err
		}
		var diff []string
		// The rewrite's new objects take numbers after the reference's last.
		if candidate.maxObject() > ref.graph.maxObject() {
			diff = []string{fmt.Sprintf("objects: %d and %d", ref.graph.maxObject(), candidate.maxObject())}
		} else {
			diff = stageDifferences(ref.graph, candidate, ref.rewritten, 10)
		}
		if len(diff) > 0 {
			if k == 0 {
				first = diff
			}
			continue
		}
		update := append(append([]string{stage, "--update-from-json=" + filepath.Join(dir, "assemble.json")}, post...), out)
		if err := runQPDF(update...); err != nil {
			return -1, nil, err
		}
		if !check {
			return k, nil, nil
		}
		return k, nil, checkPDF(out)
	}
	return -1, first, nil
}
