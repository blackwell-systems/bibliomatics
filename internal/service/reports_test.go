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

func TestReportQueries(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if p, err := s.Diagnostics(ctx, ReportRequest{}); err != nil || p.Status != "incomplete" || len(p.Rows) != 0 {
		t.Fatal(p, err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	d, err := s.Diagnostics(ctx, ReportRequest{Limit: 1, Filter: "blocking"})
	if err != nil || len(d.Rows) != 1 || d.Rows[0].Message != "first" || d.NextCursor == "" {
		t.Fatal(d, err)
	}
	if _, err := s.Diagnostics(ctx, ReportRequest{Cursor: d.NextCursor, Filter: "warning"}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("accepted cursor for another filter", err)
	}
	if _, err := s.Concepts(ctx, ReportRequest{Cursor: d.NextCursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("accepted cursor for another operation", err)
	}
	d, err = s.Diagnostics(ctx, ReportRequest{Cursor: d.NextCursor, Filter: "blocking"})
	if err != nil || len(d.Rows) != 1 || d.Rows[0].Message != "second" || d.NextCursor != "" {
		t.Fatal(d, err)
	}
	c, err := s.Concepts(ctx, ReportRequest{Filter: "last"})
	if err != nil || len(c.Rows) != 1 || len(c.Rows[0].Requires) != 1 || c.Rows[0].Requires[0] != "first" {
		t.Fatal(c, err)
	}
	a, err := s.APICoverage(ctx, ReportRequest{Filter: "unplanned"})
	if err != nil || len(a.Rows) != 1 || a.Rows[0].ID != "A" {
		t.Fatal(a, err)
	}
	if _, err := s.APICoverage(ctx, ReportRequest{Filter: "nonsense"}); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err = s.APICoverage(ctx, ReportRequest{})
	if err != nil || a.Status != "stale" || len(a.Rows) != 0 {
		t.Fatal(a, err)
	}
}

func TestReportQueryCancellation(t *testing.T) {
	_, s := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Concepts(ctx, ReportRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := decodeDiagnostics([]byte(`{"schema_version":1,"diagnostics":[]}`)); err == nil {
		t.Fatal("accepted malformed diagnostics")
	}
	if _, err := decodeCoverage([]byte(`{"schema_version":1,"rows":[]}`)); err == nil {
		t.Fatal("accepted malformed coverage")
	}
	if _, err := decodeConcepts([]byte(`{"schema_version":1,"vertices":[]}`)); err == nil {
		t.Fatal("accepted malformed concept report")
	}
}
