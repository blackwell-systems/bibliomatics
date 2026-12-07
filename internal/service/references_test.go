package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

func TestReferences(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	unsealed, err := s.References(ctx, ReferenceRequest{})
	if err != nil || unsealed.Status != "incomplete" || unsealed.Data != nil {
		t.Fatal(unsealed, err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	e, err := s.EvidenceStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.References(ctx, ReferenceRequest{Snapshot: e.ReceiptSHA256})
	if err != nil || r.Status != "current" || r.Data == nil {
		t.Fatal(r, err)
	}
	p := r.Data
	if p.Identity != (document.ReferenceIdentity{Kind: "receipt", Digest: e.ReceiptSHA256, Edition: "light"}) || p.Entry != "book.adoc" {
		t.Fatal(p.Identity, p.Entry)
	}
	if p.Totals.Resolved.Targets != 1 || p.Totals.Pending.Targets != 2 || p.Totals.Pending.Events != 2 || p.Totals.Pending.Sources != 2 || p.Totals.UnusedPlanned != 1 || p.Matching != 3 || len(p.Targets) != 3 {
		t.Fatalf("%+v", p)
	}
	if len(p.PendingByOwner) != 2 || p.PendingByOwner[0].Owner != nil || p.PendingByOwner[0].Unused != 1 || p.PendingByOwner[1].Owner == nil || p.PendingByOwner[1].Owner.ID != "ch-later" || p.PendingByOwner[1].Events != 2 {
		t.Fatalf("pending_by_owner: %+v", p.PendingByOwner)
	}
	later := p.Targets[1]
	if later.Target != "later" || later.Class != document.ReferencePending || later.OwnerState != "declared" || later.DeclaredOwner == nil || len(later.Sources) != 2 ||
		later.Sources[0].Section == nil || later.Sources[0].Section.Anchor != "first" || later.Sources[1].Section == nil || later.Sources[1].Section.Anchor != "last" {
		t.Fatalf("%+v", later)
	}

	// Paging and exact target filtering; totals still describe the snapshot.
	first, err := s.References(ctx, ReferenceRequest{Limit: 2})
	if err != nil || len(first.Data.Targets) != 2 || first.Data.NextCursor == "" {
		t.Fatal(first, err)
	}
	rest, err := s.References(ctx, ReferenceRequest{Limit: 2, Cursor: first.Data.NextCursor})
	if err != nil || len(rest.Data.Targets) != 1 || rest.Data.Targets[0].Target != "unused" || rest.Data.NextCursor != "" {
		t.Fatal(rest, err)
	}
	if _, err := s.References(ctx, ReferenceRequest{Filter: "later", Cursor: first.Data.NextCursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("cursor reused across filters:", err)
	}
	one, err := s.References(ctx, ReferenceRequest{Filter: "later"})
	if err != nil || one.Data.Matching != 1 || one.Data.Targets[0].Target != "later" || one.Data.Totals != p.Totals {
		t.Fatal(one, err)
	}
	none, err := s.References(ctx, ReferenceRequest{Filter: "absent"})
	if err != nil || none.Data.Matching != 0 || len(none.Data.Targets) != 0 {
		t.Fatal(none, err)
	}
	for _, bad := range []ReferenceRequest{{Limit: MaxReportPage + 1}, {Filter: "a\nb"}, {Cursor: "garbage"}} {
		if _, err := s.References(ctx, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}

	// Shared dispatcher parity and artifact accounting.
	q, err := s.Query(ctx, QueryRequest{Operation: "references", Filter: "later"})
	if err != nil || q.Status != "current" || len(q.Artifacts) != 1 || q.Artifacts[0] != "document.json" {
		t.Fatal(q, err)
	}
	var viaQuery DocumentResult[ReferencePage]
	if err := json.Unmarshal(q.Payload, &viaQuery); err != nil || viaQuery.Data == nil || viaQuery.Data.Matching != 1 {
		t.Fatal(viaQuery, err)
	}
	for _, bad := range []QueryRequest{{Operation: "references", Query: "x"}, {Operation: "references", Offset: 1}, {Operation: "references", NodeIndex: new(int)}} {
		if _, err := s.Query(ctx, bad); !errors.Is(err, ErrInvalidPage) {
			t.Errorf("accepted %+v: %v", bad, err)
		}
	}

	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.References(ctx, ReferenceRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}

	// Stale evidence withholds the projection.
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	stale, err := s.References(ctx, ReferenceRequest{})
	if err != nil || stale.Status != "stale" || stale.Data != nil {
		t.Fatal(stale, err)
	}
}
