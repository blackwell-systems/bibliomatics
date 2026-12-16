package knowledge

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCapacityCompatibility(t *testing.T) {
	ctx := context.Background()
	in := projectionFixture(t, false)
	small, err := Project(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	large, err := LargeCapacity().Project(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	// Captured from the unchanged projectionFixture at 04b0839.
	const want = "079b7308a9ae3697d46e856da415a3094ddf28bed702a4f5184799ff13e9f92d"
	if small.Graph.Digest() != want || large.Graph.Digest() != want || !bytes.Equal(small.Graph.canonical, large.Graph.canonical) {
		t.Fatal("canonical graph changed")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if p, err := LargeCapacity().Project(canceled, in); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation", err)
	}
	in.Document.SHA256 = strings.Repeat("0", 64)
	if p, err := LargeCapacity().Project(ctx, in); p != nil || !errors.Is(err, ErrInvalid) {
		t.Fatal("identity", err)
	}
}

func TestLargeCapacityLimits(t *testing.T) {
	ctx := context.Background()
	c := LargeCapacity()
	in := projectionFixture(t, false)
	// All three reports fit separately. The final byte crosses the shared cap.
	in.Dependencies.Bytes = make([]byte, c.projectionBytes-len(in.Document.Bytes)-len(in.Concepts.Bytes)+1)
	if p, err := c.Project(ctx, in); p != nil || !errors.Is(err, ErrLimit) {
		t.Fatal("aggregate", err)
	}
	s, n, _ := fixture()
	reject := func(name string, cap Capacity, nodes []Node, edges []Edge) {
		t.Helper()
		if g, err := cap.build(ctx, s, nodes, edges); g != nil || !errors.Is(err, ErrLimit) {
			t.Fatal(name, err)
		}
	}
	reject("nodes", c, make([]Node, c.nodes+1), nil)
	reject("edges", c, nil, make([]Edge, MaxEdges+1))
	// Reusing string storage must still charge every occurrence.
	many := make([]Node, c.inputBytes/MaxLabelBytes)
	key := strings.Repeat("x", MaxLabelBytes-8)
	for i := range many {
		many[i] = Node{ID: ID{Kind: Concept, Key: rowLocator(key, i)}, References: n[0].References}
	}
	reject("cumulative", c, many, nil)
	// Exercise the exact serialized boundary with escaping and sorted refs.
	n[0].ID.Key = "<&>"
	g, err := c.build(ctx, s, n, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.graphBytes = len(g.canonical)
	if _, err := c.build(ctx, s, n, nil); err != nil {
		t.Fatal(err)
	}
	c.graphBytes--
	reject("serialized", c, n, nil)
}
