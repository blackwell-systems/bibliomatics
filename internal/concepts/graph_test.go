package concepts

import (
	"slices"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

func TestGraph(t *testing.T) {
	registry := map[string]Concept{
		"a": {DefinedAt: "a", Requires: []string{}},
		"b": {DefinedAt: "b", Requires: []string{"a"}},
		"c": {DefinedAt: "c", Requires: []string{"a", "b"}},
	}
	anchors := map[string]string{"a": "book", "b": "book", "c": "book"}
	events := []Event{{Kind: "defines", ID: "a", Anchor: "a", Position: 1}, {Kind: "defines", ID: "b", Anchor: "b", Position: 2}, {Kind: "defines", ID: "c", Anchor: "c", Position: 3}, {Kind: "requires", ID: "a", Position: 4}}
	r := Analyze(registry, anchors, events, true)
	if len(r.Findings) != 0 || !slices.Equal(r.Topological, []string{"a", "b", "c"}) || len(r.Layers) != 3 || !strings.Contains(r.DOT(), `"a" -> "b"`) {
		t.Fatal(r)
	}
	events[1].Position = 1
	r = Analyze(registry, anchors, events, true)
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "not defined earlier") {
		t.Fatal(r)
	}
	a := registry["a"]
	a.Requires = []string{"c"}
	registry["a"] = a
	r = Analyze(registry, anchors, events, true)
	if len(r.Topological) != 0 || !strings.Contains(r.Findings[0].Message, "cycle") {
		t.Fatal(r)
	}
}
func TestEvents(t *testing.T) {
	d, err := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","nodes":[{"kind":"section","id":"a","attributes":{"booktool-defines":"a","booktool-requires":"b"}},{"kind":"paragraph","attributes":{"booktool-requires":"a"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	e := Events(d, 10)
	if len(e) != 3 || e[0].Position != 10 || e[1].Position != 10 || e[2].Position != 11 {
		t.Fatal(e)
	}
}

func TestGraphLimits(t *testing.T) {
	registry := map[string]Concept{"large": {Requires: make([]string, 500001)}}
	r := Analyze(registry, nil, nil, false)
	if len(r.Findings) != 1 || len(r.Topological) != 0 || len(r.Edges) != 0 {
		t.Fatal(r)
	}
}

// Unquoted multi-ID markers lose later IDs at the first comma (#18). The
// parser records them; analysis reports each, without treating them as
// declared.
func TestTruncatedMarkers(t *testing.T) {
	d, err := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","nodes":[{"kind":"section","id":"a","path":"book.adoc","line":5,"attributes":{"booktool-defines":"a","booktool-defines-truncated":"b, c"}},{"kind":"paragraph","attributes":{"booktool-requires":"a","booktool-requires-truncated":"b"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	e := Events(d, 0)
	kinds := []string{}
	for _, x := range e {
		kinds = append(kinds, x.Kind+":"+x.ID)
	}
	if strings.Join(kinds, " ") != "defines:a truncated-defines:b truncated-defines:c requires:a truncated-requires:b" {
		t.Fatal(kinds)
	}
	registry := map[string]Concept{"a": {DefinedAt: "a", Requires: []string{}}, "b": {DefinedAt: "a", Requires: []string{}}, "c": {DefinedAt: "a", Requires: []string{}}}
	r := Analyze(registry, map[string]string{"a": "book.adoc"}, e, false)
	truncated := 0
	for _, f := range r.Findings {
		if strings.Contains(f.Message, "unquoted booktool-") {
			truncated++
			if f.Where != "book.adoc:5" && f.Where != "book.adoc" {
				t.Errorf("finding location %q", f.Where)
			}
		}
	}
	if truncated != 3 {
		t.Fatalf("expected 3 truncation findings, got %v", r.Findings)
	}
	// Dropped IDs are not counted as definitions.
	release := Analyze(registry, map[string]string{"a": "book.adoc"}, e, true)
	missing := 0
	for _, f := range release.Findings {
		if strings.Contains(f.Message, "missing definition marker") {
			missing++
		}
	}
	if missing != 2 {
		t.Fatalf("expected b and c still undefined, got %v", release.Findings)
	}
}
