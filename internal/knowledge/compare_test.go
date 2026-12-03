package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSnapshotComparison(t *testing.T) {
	ctx := context.Background()
	s, n, e := fixture()
	block := ID{Kind: Block, Namespace: "book.adoc", Key: "0"}
	n = append(n, Node{block, n[0].References})
	e = append(e, Edge{block, n[2].ID, HasBlockAnchor, n[0].References})
	a, err := New(ctx, s, n, e)
	if err != nil {
		t.Fatal(err)
	}
	s.Snapshot = strings.Repeat("c", 64)
	n[0].References[0].Digest = strings.Repeat("d", 64)
	n[3].ID.Key = "1"
	e[2].Source = n[3].ID
	e = e[1:]
	b, err := New(ctx, s, n, e)
	if err != nil {
		t.Fatal(err)
	}
	q := CompareRequest{BeforeDigest: a.Digest(), AfterDigest: b.Digest(), Changes: MaxCompareChanges, Bytes: MaxQueryBytes}
	got, err := Compare(ctx, a, b, q)
	if err != nil {
		t.Fatal(err)
	}
	if got.BeforeOnly != 1 || got.AfterOnly != 0 || got.EvidenceChanges != 1 ||
		got.BeforeLocal != (ExcludedRecords{1, 1}) || got.AfterLocal != (ExcludedRecords{1, 1}) ||
		got.Truncated || len(got.Changes) != 2 || got.Coverage != "projected_labels_only" {
		t.Fatal(got)
	}
	repeat, err := Compare(ctx, a, b, q)
	if err != nil || !reflect.DeepEqual(got, repeat) {
		t.Fatal("nondeterministic diff", err)
	}
	q.Changes = 1
	short, err := Compare(ctx, a, b, q)
	if err != nil || !short.Truncated || len(short.Changes) != 1 || short.EvidenceChanges != 1 || short.BeforeOnly != 1 {
		t.Fatal("record budget", short, err)
	}
	q.Bytes = 1
	if _, err := Compare(ctx, a, b, q); !errors.Is(err, ErrLimit) {
		t.Fatal("byte budget", err)
	}
	q.Bytes = MaxQueryBytes
	q.AfterDigest = "wrong"
	if _, err := Compare(ctx, a, b, q); !errors.Is(err, ErrInvalid) {
		t.Fatal("wrong graph identity", err)
	}
	q.AfterDigest = b.Digest()
	s.Edition = "dark"
	c, err := New(ctx, s, n, e)
	if err != nil {
		t.Fatal(err)
	}
	q.AfterDigest = c.Digest()
	if _, err := Compare(ctx, a, c, q); !errors.Is(err, ErrInvalid) {
		t.Fatal("cross-edition diff", err)
	}
	s = a.Scope()
	c, err = New(ctx, s, n, e)
	if err != nil {
		t.Fatal(err)
	}
	q.AfterDigest = c.Digest()
	if _, err := Compare(ctx, a, c, q); !errors.Is(err, ErrInvalid) {
		t.Fatal("contradictory snapshot identity", err)
	}
	q.AfterDigest = a.Digest()
	same, err := Compare(ctx, a, a, q)
	if err != nil || len(same.Changes) != 0 || same.Truncated {
		t.Fatal("identical graph", same, err)
	}
	raw, err := json.Marshal(same)
	if err != nil || len(raw) > q.Bytes {
		t.Fatal("result size", err)
	}
}

func TestComparisonProjectionDoesNotClaimDeletion(t *testing.T) {
	ctx := context.Background()
	s, n, e := fixture()
	a, err := New(ctx, s, n, e)
	if err != nil {
		t.Fatal(err)
	}
	s.Snapshot = strings.Repeat("b", 64)
	b, err := New(ctx, s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	q := CompareRequest{BeforeDigest: a.Digest(), AfterDigest: b.Digest(), Changes: 256, Bytes: MaxQueryBytes}
	got, err := Compare(ctx, a, b, q)
	if err != nil || got.BeforeOnly != 5 || got.Coverage != "projected_labels_only" {
		t.Fatal("coverage boundary", got, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Compare(ctx, a, b, q); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel", err)
	}
}
