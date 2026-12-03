package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestSectionPages(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	p, err := s.ListSections(ctx, SectionRequest{Limit: 1})
	if err != nil || p.Status != "incomplete" || len(p.Sections) != 0 {
		t.Fatal(p, err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	p, err = s.ListSections(ctx, SectionRequest{Limit: 1})
	if err != nil || p.Status != "current" || len(p.Sections) != 1 || p.Sections[0].Anchor != "first" || p.NextCursor == "" {
		t.Fatal(p, err)
	}
	if p.Sections[0].SourceLine == nil || *p.Sections[0].SourceLine != 1 || p.Sections[0].SourcePath != "book.adoc" {
		t.Fatal("lost source attribution", p)
	}
	if p.Sections[0].Depth != 0 || p.Sections[0].ParentSection != nil {
		t.Fatal("incorrect top-level hierarchy", p)
	}
	cursor := p.NextCursor
	p, err = s.ListSections(ctx, SectionRequest{Limit: 1, Cursor: cursor})
	if err != nil || len(p.Sections) != 1 || p.Sections[0].NodeIndex != 2 || p.Sections[0].Anchor != "" || p.Sections[0].SourceLine != nil || p.NextCursor == "" {
		t.Fatal(p, err)
	}
	p, err = s.ListSections(ctx, SectionRequest{Limit: 1, Cursor: p.NextCursor})
	if err != nil || len(p.Sections) != 1 || p.Sections[0].Anchor != "last" || p.NextCursor != "" {
		t.Fatal(p, err)
	}
	if p.Sections[0].Depth != 1 || p.Sections[0].ParentSection == nil || *p.Sections[0].ParentSection != 2 {
		t.Fatal("nested section lost parent across pages", p)
	}
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("new source"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = s.ListSections(ctx, SectionRequest{Cursor: cursor})
	if err != nil || p.Status != "stale" || len(p.Sections) != 0 || p.NextCursor != "" {
		t.Fatal(p, err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run2", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	next, err := NewInspection(root, "plan.json", "run2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next.ListSections(ctx, SectionRequest{Cursor: cursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("accepted old cursor", err)
	}
}

func TestSectionPageBoundaries(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	r, err := s.EvidenceStatus(ctx)
	if err != nil || r.Status != "current" {
		t.Fatal(r, err)
	}
	for _, req := range []SectionRequest{
		{Limit: -1},
		{Limit: MaxSectionPage + 1},
		{Cursor: "malformed"},
		{Cursor: r.ReceiptSHA256 + ":01"},
		{Cursor: r.ReceiptSHA256 + ":1"},
		{Cursor: r.ReceiptSHA256 + ":99"},
	} {
		if _, err := s.ListSections(ctx, req); !errors.Is(err, ErrInvalidPage) {
			t.Fatal("accepted invalid request", req, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.ListSections(canceled, SectionRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := evidence.ReadVerifiedArtifact(ctx, root, "run", "../outside", r, 1024); err == nil {
		t.Fatal("accepted escaping artifact")
	}
	if _, err := evidence.ReadVerifiedArtifact(ctx, root, "run", "document.json", r, 1); err == nil {
		t.Fatal("accepted artifact above byte limit")
	}
	if err := os.WriteFile(filepath.Join(string(root), "run", "artifacts", "document.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := evidence.ReadVerifiedArtifact(ctx, root, "run", "document.json", r, 1024); !errors.Is(err, evidence.ErrArtifactChanged) {
		t.Fatal("accepted modified artifact", err)
	}
}
