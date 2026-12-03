package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestSectionReference(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	e, err := s.EvidenceStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.ResolveSection(ctx, e.ReceiptSHA256, "last")
	if err != nil || ref.Status != "current" || ref.Data == nil || ref.Data.Resolution != "resolved" || ref.Data.Section == nil || ref.Data.Section.NodeIndex != 3 || ref.Data.Section.Depth != 1 {
		t.Fatal(ref, err)
	}
	for _, anchor := range []string{"missing", "../book.adoc", "LAST"} {
		r, err := s.ResolveSection(ctx, e.ReceiptSHA256, anchor)
		if err != nil || r.Data == nil || r.Data.Resolution != "missing" || r.Data.Section != nil {
			t.Fatal(r, err)
		}
	}
	if _, err := s.ResolveSection(ctx, strings.Repeat("0", 64), "last"); !errors.Is(err, ErrStaleCursor) {
		t.Fatal(err)
	}
	if _, err := s.ResolveSection(ctx, "", "last"); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}
	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.ResolveSection(ctx, e.ReceiptSHA256, "last"); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := s.Query(ctx, QueryRequest{Operation: "section-reference", Snapshot: e.ReceiptSHA256, Filter: "last"})
	if err != nil || r.Status != "stale" || len(r.Artifacts) != 0 || strings.Contains(string(r.Payload), "\"section\":") {
		t.Fatal(r, err)
	}
}
