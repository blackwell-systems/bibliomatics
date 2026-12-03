package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestInspectionByteBudget(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{1, 512, 1024} {
		bounded := evidence.WithReadBudget(ctx, limit)
		if r, err := s.EvidenceStatus(bounded); !errors.Is(err, evidence.ErrReadBudget) || r.Status == "current" {
			t.Fatal("budget did not fail closed", limit, r, err)
		}
	}
	// A nested caller cannot increase or reset a previously installed allowance.
	bounded := evidence.WithReadBudget(ctx, 1)
	bounded = evidence.WithReadBudget(bounded, MaxInspectionBytes)
	if _, err := s.QualitySummary(bounded); !errors.Is(err, evidence.ErrReadBudget) {
		t.Fatal("quality reset the caller's budget", err)
	}
	if _, err := s.ListSections(evidence.WithReadBudget(ctx, 1), SectionRequest{}); !errors.Is(err, evidence.ErrReadBudget) {
		t.Fatal(err)
	}
	if _, err := s.Diagnostics(evidence.WithReadBudget(ctx, 1), ReportRequest{}); !errors.Is(err, evidence.ErrReadBudget) {
		t.Fatal(err)
	}
}
