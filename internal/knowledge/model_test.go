package knowledge

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func fixture() (Scope, []Node, []Edge) {
	s := Scope{"public-fixture", "light", strings.Repeat("a", 64)}
	r := Reference{"concepts.json", strings.Repeat("b", 64), "vertices/0", "record", "declared"}
	r2 := r
	r2.Locator = "vertices/1"
	a := ID{Kind: Concept, Key: "函数"}
	b := ID{Kind: Concept, Key: "value with spaces"}
	c := ID{Kind: Anchor, Namespace: "book.adoc", Key: "value"}
	return s, []Node{{a, []Reference{r2, r}}, {b, []Reference{r}}, {c, []Reference{r}}}, []Edge{
		{b, a, PrerequisiteOf, []Reference{r2, r}},
		{b, c, DeclaresDefinitionAt, []Reference{r}},
	}
}

func TestCanonicalAndOwnership(t *testing.T) {
	s, nodes, edges := fixture()
	a, err := New(context.Background(), s, nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	nodes[0], nodes[2] = nodes[2], nodes[0]
	edges[0], edges[1] = edges[1], edges[0]
	nodes[2].References[0], nodes[2].References[1] = nodes[2].References[1], nodes[2].References[0]
	b, err := New(context.Background(), s, nodes, edges)
	if err != nil || a.Digest() != b.Digest() || !bytes.Equal(a.CanonicalJSON(), b.CanonicalJSON()) {
		t.Fatal("canonical identity differs", err)
	}
	raw := a.CanonicalJSON()
	nodes[2].References[0].Locator = "mutated"
	edges[0].References[0].Locator = "mutated"
	raw[0] = '!'
	if !bytes.Equal(a.CanonicalJSON(), b.CanonicalJSON()) {
		t.Fatal("mutable graph")
	}
	s.Edition = "dark"
	c, err := New(context.Background(), s, nodes, edges)
	if err != nil || c.Digest() == a.Digest() {
		t.Fatal("edition identity conflated", err)
	}
	s, nodes, edges = fixture()
	s.Snapshot = strings.Repeat("c", 64)
	d, err := New(context.Background(), s, nodes, edges)
	if err != nil || d.Digest() == a.Digest() {
		t.Fatal("snapshot identity conflated", err)
	}
	n, e := a.Counts()
	if n != 3 || e != 2 {
		t.Fatal(n, e)
	}
}

func TestInvalidGraph(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Scope, *[]Node, *[]Edge)
	}{
		{"invalid digest", func(s *Scope, _ *[]Node, _ *[]Edge) { s.Snapshot = "bad" }},
		{"duplicate node", func(_ *Scope, n *[]Node, _ *[]Edge) { *n = append(*n, (*n)[0]) }},
		{"dangling target", func(_ *Scope, _ *[]Node, e *[]Edge) { (*e)[0].Target.Key = "absent" }},
		{"wrong predicate kind", func(_ *Scope, _ *[]Node, e *[]Edge) { (*e)[0].Predicate = SourceFile }},
		{"duplicate edge", func(_ *Scope, _ *[]Node, e *[]Edge) { *e = append(*e, (*e)[0]) }},
		{"no provenance", func(_ *Scope, n *[]Node, _ *[]Edge) { (*n)[0].References = nil }},
		{"duplicate provenance", func(_ *Scope, n *[]Node, _ *[]Edge) {
			(*n)[0].References = append((*n)[0].References, (*n)[0].References[0])
		}},
		{"path escape", func(_ *Scope, n *[]Node, _ *[]Edge) { (*n)[0].References[0].Artifact = "../secret" }},
		{"invented basis", func(_ *Scope, n *[]Node, _ *[]Edge) { (*n)[0].References[0].Basis = "verified" }},
		{"unscoped anchor", func(_ *Scope, n *[]Node, _ *[]Edge) { (*n)[2].ID.Namespace = "" }},
		{"invalid label", func(_ *Scope, n *[]Node, _ *[]Edge) { (*n)[0].ID.Key = "bad\nlabel" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, n, e := fixture()
			tc.change(&s, &n, &e)
			if _, err := New(context.Background(), s, n, e); !errors.Is(err, ErrInvalid) {
				t.Fatal("invalid graph accepted", err)
			}
		})
	}
}

func TestEntryNamespacesAndLimits(t *testing.T) {
	s, n, _ := fixture()
	r := n[0].References
	a := ID{Kind: Block, Namespace: "one.adoc", Key: "0"}
	b := ID{Kind: Anchor, Namespace: "two.adoc", Key: "anchor"}
	nodes := []Node{{a, r}, {b, r}}
	if _, err := New(context.Background(), s, nodes, []Edge{{a, b, ReferencesAnchor, r}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("cross-entry local reference accepted", err)
	}
	if _, err := New(context.Background(), s, make([]Node, MaxNodes+1), nil); !errors.Is(err, ErrLimit) {
		t.Fatal("node limit", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(ctx, s, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation", err)
	}
	g, err := New(context.Background(), s, nil, nil)
	if err != nil || !strings.Contains(string(g.CanonicalJSON()), `"nodes":[],"edges":[]`) {
		t.Fatal("empty graph shape", err)
	}
}

func BenchmarkCanonicalGraph(b *testing.B) {
	s, n, e := fixture()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := New(context.Background(), s, n, e); err != nil {
			b.Fatal(err)
		}
	}
}
