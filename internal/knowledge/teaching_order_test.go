package knowledge

import (
	"context"
	"testing"
)

func TestTeachingOrder(t *testing.T) {
	ctx := context.Background()
	for _, reversed := range []bool{false, true} {
		p, err := Project(ctx, projectionFixture(t, reversed))
		if err != nil {
			t.Fatal(err)
		}
		a, err := p.Graph.ConceptAtlas(ctx, p.Graph.Digest())
		if err != nil {
			t.Fatal(err)
		}
		want := "earlier"
		if reversed {
			want = "not_earlier"
		}
		if len(a.Teaching) != 1 || a.Teaching[0].State != want || len(a.Definitions) != 2 {
			t.Fatal(a)
		}
		for _, d := range a.Definitions {
			if d.State != "recorded" || d.BlockIndex == nil || len(d.References) != 1 {
				t.Fatal(d)
			}
		}
	}
	g, _ := traversalFixture(t, 3)
	a, err := g.ConceptAtlas(ctx, g.Digest())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range a.Definitions {
		if d.State != "missing_marker" || d.BlockIndex != nil {
			t.Fatal(d)
		}
	}
	for _, e := range a.Teaching {
		if e.State != "unknown" {
			t.Fatal(e)
		}
	}
}
