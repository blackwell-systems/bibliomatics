package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestDrilldown(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	rows, err := s.DependencyEdges(ctx, ReportRequest{Filter: "shared.adoc", Limit: 1})
	if err != nil || len(rows.Rows) != 1 || rows.Rows[0].Entry != "book.adoc" || rows.NextCursor == "" {
		t.Fatal(rows, err)
	}
	next, err := s.DependencyEdges(ctx, ReportRequest{Filter: "shared.adoc", Cursor: rows.NextCursor})
	if err != nil || len(next.Rows) != 1 || next.Rows[0].Entry != "other.adoc" {
		t.Fatal(next, err)
	}
	if _, err := s.DependencyEdges(ctx, ReportRequest{Filter: "book.adoc", Cursor: rows.NextCursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal(err)
	}
	all, err := s.DependencyEdges(ctx, ReportRequest{})
	if err != nil || len(all.Rows) != 7 || all.Rows[5].Kind != "global_exact" || all.Rows[6].Kind != "global_prefix" {
		t.Fatal(all, err)
	}
	if _, err := s.DependencyEdges(ctx, ReportRequest{Filter: "../secret"}); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}
	api, err := s.SearchCoverage(ctx, ReportRequest{Filter: "FUNC A"})
	if err != nil || len(api.Rows) != 1 || api.Rows[0].ID != "A" || api.Rows[0].Scope.Library != "fixture" || api.Rows[0].Status != "unplanned" {
		t.Fatal(api, err)
	}
	missing, err := s.SearchCoverage(ctx, ReportRequest{Filter: "absent"})
	if err != nil || len(missing.Rows) != 0 {
		t.Fatal(missing, err)
	}
	if _, err := s.SearchCoverage(ctx, ReportRequest{}); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}
}
