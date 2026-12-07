package knowledge

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestConceptAtlas(t *testing.T) {
	ctx := context.Background()
	g, _ := traversalFixture(t, 64)
	a, err := g.ConceptAtlas(ctx, g.Digest())
	if err != nil {
		t.Fatal(err)
	}
	if !a.Truncated || a.TotalNodes != 64 || a.TotalEdges != 64 ||
		len(a.Nodes) != MaxAtlasNodes || len(a.Edges) != MaxAtlasNodes-1 {
		t.Fatal(a)
	}
	b, err := g.ConceptAtlas(ctx, g.Digest())
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("nondeterministic atlas", err)
	}
	a.Edges[0].References[0].Locator = "changed"
	c, err := g.ConceptAtlas(ctx, g.Digest())
	if err != nil || !reflect.DeepEqual(b, c) {
		t.Fatal("atlas mutates graph", err)
	}
	if _, err := g.ConceptAtlas(ctx, "wrong"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	s, n, e := fixture()
	mixed, err := New(ctx, s, n, e)
	if err != nil {
		t.Fatal(err)
	}
	a, err = mixed.ConceptAtlas(ctx, mixed.Digest())
	if err != nil || a.Truncated || len(a.Nodes) != 2 || len(a.Edges) != 1 {
		t.Fatal(a, err)
	}
}

// atlasChainFixture has 40 concepts c00..c39: a seven-edge chain c32..c39,
// a one-edge pair c05-c06, and isolated concepts (#26).
func atlasChainFixture(t *testing.T) *Graph {
	t.Helper()
	r := []Reference{{Artifact: "concepts.json", Digest: strings.Repeat("a", 64), Locator: "/x", Precision: "record", Basis: "declared"}}
	c := func(i int) ID { return ID{Kind: Concept, Key: fmt.Sprintf("c%02d", i)} }
	nodes, edges := []Node{}, []Edge{}
	for i := 0; i < 40; i++ {
		nodes = append(nodes, Node{ID: c(i), References: r})
	}
	for i := 32; i < 39; i++ {
		edges = append(edges, Edge{Source: c(i), Target: c(i + 1), Predicate: PrerequisiteOf, References: r})
	}
	edges = append(edges, Edge{Source: c(5), Target: c(6), Predicate: PrerequisiteOf, References: r})
	g, err := New(context.Background(), Scope{"p", "e", strings.Repeat("b", 64)}, nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestConceptAtlasPrefersConnectedConcepts(t *testing.T) {
	ctx := context.Background()
	g := atlasChainFixture(t)
	a, err := g.ConceptAtlas(ctx, g.Digest())
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, id := range a.Nodes {
		keys[id.Key] = true
	}
	for i := 32; i <= 39; i++ {
		if !keys[fmt.Sprintf("c%02d", i)] {
			t.Fatalf("chain concept c%02d omitted: %v", i, a.Nodes)
		}
	}
	if !keys["c05"] || !keys["c06"] {
		t.Fatal("smaller connected component omitted", a.Nodes)
	}
	if len(a.Nodes) != MaxAtlasNodes || len(a.Edges) != 8 || a.TotalEdges != 8 || !a.Truncated || a.Focus != "" {
		t.Fatalf("nodes %d edges %d total %d truncated %v", len(a.Nodes), len(a.Edges), a.TotalEdges, a.Truncated)
	}
	for i := 1; i < len(a.Nodes); i++ {
		if !idLess(a.Nodes[i-1], a.Nodes[i]) {
			t.Fatal("nodes not in canonical order", a.Nodes)
		}
	}
	if b, _ := g.ConceptAtlas(ctx, g.Digest()); !reflect.DeepEqual(a, b) {
		t.Fatal("nondeterministic selection")
	}
}

func TestConceptAtlasFocus(t *testing.T) {
	ctx := context.Background()
	g := atlasChainFixture(t)
	a, err := g.ConceptAtlasFocus(ctx, g.Digest(), "c35")
	if err != nil || a.Focus != "c35" || len(a.Nodes) != 8 || len(a.Edges) != 7 || !a.Truncated || a.TotalNodes != 40 {
		t.Fatal(a, err)
	}
	if a, err = g.ConceptAtlasFocus(ctx, g.Digest(), "c00"); err != nil || len(a.Nodes) != 1 || len(a.Edges) != 0 {
		t.Fatal("isolated focus", a, err)
	}
	if _, err = g.ConceptAtlasFocus(ctx, g.Digest(), "absent"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err = g.ConceptAtlasFocus(ctx, g.Digest(), ""); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err = g.ConceptAtlasFocus(ctx, "wrong", "c35"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
