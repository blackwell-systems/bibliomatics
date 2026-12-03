package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

func traversalFixture(t testing.TB, size int) (*Graph, ID) {
	t.Helper()
	s, n, _ := fixture()
	refs := n[0].References[:1]
	nodes := make([]Node, 0, size)
	edges := make([]Edge, 0, size)
	for i := 0; i < size; i++ {
		id := ID{Kind: Concept, Key: fmt.Sprintf("concept-%04d", i)}
		nodes = append(nodes, Node{id, refs})
		if i > 0 {
			edges = append(edges, Edge{nodes[i-1].ID, id, PrerequisiteOf, refs})
		}
	}
	// A cycle is legal evidence, not a valid topological order.
	edges = append(edges, Edge{nodes[size-1].ID, nodes[0].ID, PrerequisiteOf, refs})
	g, err := New(context.Background(), s, nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	return g, nodes[0].ID
}

func TestTraversalBoundaries(t *testing.T) {
	g, start := traversalFixture(t, 8)
	q := Traversal{GraphDigest: g.Digest(), Start: start, Direction: Outgoing, Predicates: []Predicate{PrerequisiteOf}, Nodes: 8, Edges: 8, Hops: 8, Bytes: MaxQueryBytes}
	ctx := context.Background()
	result, err := g.Traverse(ctx, q)
	if err != nil || result.Truncated || len(result.Nodes) != 8 || len(result.Edges) != 8 {
		t.Fatal("cycle walk", result, err)
	}
	second, err := g.Traverse(ctx, q)
	if err != nil || !reflect.DeepEqual(result, second) {
		t.Fatal("nondeterministic walk", err)
	}
	result.Nodes[0].Node.References[0].Locator = "changed"
	result.Edges[0].References[0].Locator = "changed"
	third, err := g.Traverse(ctx, q)
	if err != nil || !reflect.DeepEqual(second, third) {
		t.Fatal("mutation escaped result", err)
	}
	q.Direction = Incoming
	in, err := g.Traverse(ctx, q)
	if err != nil || in.Nodes[1].Node.ID.Key != "concept-0007" {
		t.Fatal("incorrect direction", err)
	}
	q.Direction = Both
	q.Hops = 1
	in, err = g.Traverse(ctx, q)
	if err != nil || !in.Truncated || len(in.Nodes) != 3 || !reflect.DeepEqual(in.Boundary, []string{"hops"}) {
		t.Fatal("hop boundary", in, err)
	}
	q.Hops = 8
	q.Nodes = 2
	in, err = g.Traverse(ctx, q)
	if err != nil || !in.Truncated || len(in.Nodes) != 2 {
		t.Fatal("node boundary", in, err)
	}
	q.Nodes = 8
	q.Edges = 1
	in, err = g.Traverse(ctx, q)
	if err != nil || !in.Truncated || len(in.Edges) != 1 {
		t.Fatal("edge boundary", in, err)
	}
	q.Edges = 8
	q.Bytes = 900
	in, err = g.Traverse(ctx, q)
	if err != nil || !in.Truncated {
		t.Fatal("byte boundary", in, err)
	}
	raw, err := json.Marshal(in)
	if err != nil || len(raw) > q.Bytes {
		t.Fatal("byte limit exceeded", len(raw), err)
	}
	q.Bytes = MaxQueryBytes
	q.Predicates = []Predicate{Contains}
	in, err = g.Traverse(ctx, q)
	if err != nil || in.Truncated || len(in.Nodes) != 1 || len(in.Edges) != 0 {
		t.Fatal("predicate filter", in, err)
	}
	q.GraphDigest = "wrong"
	if _, err := g.Traverse(ctx, q); !errors.Is(err, ErrInvalid) {
		t.Fatal("identity mismatch", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := g.Traverse(cancelled, q); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation", err)
	}
}

func TestDependencyImpactParity(t *testing.T) {
	in := projectionFixture(t, false)
	p, err := Project(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := validation.DecodeDependencyGraph(in.Dependencies.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range [][]string{
		{}, {"book.adoc"}, {"optional.adoc"}, {"config.json"}, {"assets/image.png"}, {"other.adoc"}, {"book.adoc", "optional.adoc"},
	} {
		got, err := p.AffectedEntries(context.Background(), p.Graph.Digest(), changed)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{}
		for _, e := range deps.Affected(changed) {
			want = append(want, e.Entry)
		}
		if !reflect.DeepEqual(want, got.Entries) {
			t.Fatal(changed, want, got.Entries)
		}
	}
	// Public descriptive metadata is not the internal impact rule authority.
	p.GlobalPrefixes[0] = "other"
	got, err := p.AffectedEntries(context.Background(), p.Graph.Digest(), []string{"other.adoc"})
	if err != nil || len(got.Entries) != 0 {
		t.Fatal("impact rules mutable", got, err)
	}
	if _, err := p.AffectedEntries(context.Background(), p.Graph.Digest(), []string{"../secret"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid label", err)
	}
	if _, err := p.AffectedEntries(context.Background(), "wrong", nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("wrong graph identity", err)
	}
}

func BenchmarkBoundedTraversal(b *testing.B) {
	for _, size := range []int{32, 256, 1024} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			g, start := traversalFixture(b, size)
			q := Traversal{GraphDigest: g.Digest(), Start: start, Direction: Both, Nodes: 32, Edges: 64, Hops: 8, Bytes: MaxQueryBytes}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := g.Traverse(context.Background(), q); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
