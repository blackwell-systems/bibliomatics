package units

import (
	"strings"
	"testing"
)

func TestStageDifferencesTargetsTheRewrite(t *testing.T) {
	obj := func(v any) any { return map[string]any{"value": v} }
	reference := &graph{objects: map[string]any{
		"obj:1 0 R": obj(map[string]any{"/Type": "/Page", "/Resources": "2 0 R", "/Annots": "3 0 R"}),
		"obj:2 0 R": obj(map[string]any{"/Type": "/ExtGState", "/LW": 1.5}),
		"obj:3 0 R": obj([]any{"4 0 R"}),
		"obj:4 0 R": obj(map[string]any{"/Subtype": "/Link"}),
		"obj:5 0 R": obj(map[string]any{"/Info": "light"}),
	}}
	candidate := func(edit func(map[string]any)) *graph {
		g := &graph{objects: map[string]any{}}
		for k, v := range reference.objects {
			g.objects[k] = v
		}
		edit(g.objects)
		return g
	}
	rewritten := map[string]any{"obj:1 0 R": map[string]any{"value": map[string]any{"/Type": "/Page", "/Resources": "2 0 R",
		"/Annots": "3 0 R", "/StructParents": 7}}}
	// A paint-only graphics state and an object nothing rewritten references may differ.
	ok := candidate(func(o map[string]any) {
		o["obj:2 0 R"] = obj(map[string]any{"/Type": "/ExtGState", "/LW": 2})
		o["obj:4 0 R"] = obj(map[string]any{"/Subtype": "/Link"})
		o["obj:5 0 R"] = obj(map[string]any{"/Info": "dark"})
	})
	if d := stageDifferences(reference, ok, rewritten, 10); len(d) != 0 {
		t.Fatal(d)
	}
	// A referenced annotation array may not.
	bad := candidate(func(o map[string]any) { o["obj:3 0 R"] = obj([]any{"5 0 R"}) })
	if d := stageDifferences(reference, bad, rewritten, 10); len(d) == 0 || !strings.Contains(d[0], "obj:3 0 R") {
		t.Fatal(d)
	}
	// Nor may the numbering.
	shifted := candidate(func(o map[string]any) { delete(o, "obj:5 0 R"); o["obj:6 0 R"] = obj(nil) })
	if d := stageDifferences(reference, shifted, rewritten, 10); len(d) == 0 {
		t.Fatal("accepted different numbering")
	}
}

func TestPaintOnlyGraphicsStateWithoutType(t *testing.T) {
	if !paintOnly(map[string]any{"/LW": 2, "/CA": 1, "/ca": 1}) || paintOnly(map[string]any{"/LW": 2, "/Subtype": "/Link"}) || paintOnly(map[string]any{}) {
		t.Fatal("graphics state detection")
	}
}
