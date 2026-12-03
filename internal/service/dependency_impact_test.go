package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestDependencyImpact(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	p, err := s.DependencyImpact(ctx, ReportRequest{Filter: "shared.adoc", Limit: 1})
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Entry != "book.adoc" || p.NextCursor == "" {
		t.Fatal(p, err)
	}
	if _, err := s.DependencyImpact(ctx, ReportRequest{Filter: "policy.json", Cursor: p.NextCursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal(err)
	}
	p, err = s.DependencyImpact(ctx, ReportRequest{Filter: "shared.adoc", Cursor: p.NextCursor})
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Entry != "other.adoc" || p.NextCursor != "" {
		t.Fatal(p, err)
	}
	p, err = s.DependencyImpact(ctx, ReportRequest{Filter: "styles/new.css"})
	if err != nil || len(p.Rows) != 2 {
		t.Fatal(p, err)
	}
	p, err = s.DependencyImpact(ctx, ReportRequest{Filter: "not-in-graph.adoc"})
	if err != nil || len(p.Rows) != 0 || p.Status != "current" {
		t.Fatal(p, err)
	}
	if _, err := s.DependencyImpact(ctx, ReportRequest{Filter: "../outside"}); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}
}
