package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestDocumentQueries(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if r, err := s.BookOverview(ctx); err != nil || r.Data != nil || r.Status != "incomplete" {
		t.Fatal(r, err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	overview, err := s.BookOverview(ctx)
	if err != nil || overview.Data == nil || overview.Data.Sections != 3 || overview.Data.Nodes != 4 || overview.Evidence.Edition != "light" {
		t.Fatal(overview, err)
	}
	sha := overview.Evidence.ReceiptSHA256
	page, err := s.ListSections(ctx, SectionRequest{Snapshot: sha, Offset: 1, Limit: 1})
	if err != nil || page.Total != 3 || len(page.Sections) != 1 || page.Sections[0].NodeIndex != 2 || page.NextOffset == nil || *page.NextOffset != 2 {
		t.Fatal(page, err)
	}
	content, err := s.SectionContent(ctx, ContentRequest{Snapshot: sha, NodeIndex: 0, Limit: 1})
	if err != nil || content.Data == nil || len(content.Data.Blocks) != 1 || content.Data.Blocks[0].Text != "First" || content.Data.NextCursor == "" {
		t.Fatal(content, err)
	}
	content, err = s.SectionContent(ctx, ContentRequest{Snapshot: sha, NodeIndex: 0, Limit: 1, Cursor: content.Data.NextCursor})
	if err != nil || content.Data == nil || len(content.Data.Blocks) != 1 || content.Data.Blocks[0].Text != "Alpha beta; literal search." || content.Data.NextCursor != "" {
		t.Fatal(content, err)
	}
	hits, err := s.Search(ctx, SearchRequest{Query: "ALPHA", Limit: 1})
	if err != nil || hits.Data == nil || len(hits.Data.Blocks) != 1 || hits.Data.Blocks[0].NodeIndex != 1 || hits.Data.NextCursor == "" {
		t.Fatal(hits, err)
	}
	if _, err := s.Search(ctx, SearchRequest{Query: "beta", Cursor: hits.Data.NextCursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("cursor reused for another query", err)
	}
	hits, err = s.Search(ctx, SearchRequest{Query: "alpha", Cursor: hits.Data.NextCursor})
	if err != nil || hits.Data == nil || len(hits.Data.Blocks) != 1 || hits.Data.Blocks[0].NodeIndex != 3 || hits.Data.NextCursor != "" {
		t.Fatal(hits, err)
	}
	if _, err := s.SectionContent(ctx, ContentRequest{Snapshot: "different", NodeIndex: 0}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal(err)
	}
	if _, err := s.SectionContent(ctx, ContentRequest{Snapshot: sha, NodeIndex: 1}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	edges, err := s.ConceptEdges(ctx, ReportRequest{Filter: "first"})
	if err != nil || len(edges.Rows) != 1 || edges.Rows[0].Dependent != "last" {
		t.Fatal(edges, err)
	}
	deps, err := s.Dependencies(ctx, ReportRequest{Filter: "missing_optional"})
	if err != nil || len(deps.Rows) != 1 || deps.Rows[0].Path != "optional.adoc" {
		t.Fatal(deps, err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	hits, err = s.Search(ctx, SearchRequest{Query: "alpha"})
	if err != nil || hits.Status != "stale" || hits.Data != nil {
		t.Fatal(hits, err)
	}
}

func TestExcerptBounds(t *testing.T) {
	text := strings.Repeat("é", 4096) + "NEEDLE" + strings.Repeat("😀", 4096)
	pos := findText(text, "needle")
	got, truncated := excerpt(text, pos)
	if pos < 0 || !truncated || len(got) > maxExcerptBytes || !utf8.ValidString(got) || !strings.Contains(got, "NEEDLE") {
		t.Fatal(pos, truncated, len(got))
	}
	if _, err := decodeDependencies([]byte(`{"required":["../outside"],"missing_optional":[]}`)); err == nil {
		t.Fatal("accepted escaping dependency label")
	}
}
