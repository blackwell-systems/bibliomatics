package knowledge

import (
	"context"
	"errors"
	"reflect"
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
