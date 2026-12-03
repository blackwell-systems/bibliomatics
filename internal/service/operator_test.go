package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

func TestOperatorBindingAndReadiness(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	b := Binding{Root: string(root), Plan: "plan.json", Run: "run", Edition: "dark", Capabilities: AllReadCapabilities}
	wrong, err := Bind(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrong.EvidenceStatus(ctx); !errors.Is(err, ErrEditionMismatch) || ErrorCode(err) != Stale {
		t.Fatal("wrong edition accepted", err)
	}
	if r, err := wrong.QualitySummary(ctx); !errors.Is(err, ErrEditionMismatch) || len(r.Stages) != 0 {
		t.Fatal("wrong edition exposed stages", r, err)
	}
	if r, err := wrong.Search(ctx, SearchRequest{Query: "alpha"}); !errors.Is(err, ErrEditionMismatch) || r.Data != nil {
		t.Fatal(r, err)
	}
	b.Edition = "light"
	b.Capabilities = ReadEvidence | ReadOverview
	bound, err := Bind(b)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := bound.BookOverview(ctx); err != nil || r.Status != "current" || r.Data == nil || len(r.Data.Capabilities) != 2 {
		t.Fatal(r, err)
	}
	if _, err := bound.ReleaseReadiness(ctx); !errors.Is(err, ErrCapabilityDenied) || ErrorCode(err) != Denied {
		t.Fatal(err)
	}
	r, err := s.ReleaseReadiness(ctx)
	if err != nil || r.Status != "current" || r.ReportedChecksClear || r.ReleaseApproved || !r.ManualReviewRequired || len(r.Blockers) == 0 {
		t.Fatal(r, err)
	}
	layers, err := s.ConceptLayers(ctx, ReportRequest{Filter: "last"})
	if err != nil || len(layers.Rows) != 1 || layers.Rows[0].Layer != 1 {
		t.Fatal(layers, err)
	}
	findings, err := s.ConceptFindings(ctx, ReportRequest{})
	if err != nil || findings.Status != "current" {
		t.Fatal(findings, err)
	}
}

func TestEditorialRegistryQueries(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	claims, err := s.EditorialRegistry(ctx, ReportRequest{Filter: "claims", Limit: 1})
	if err != nil || len(claims.Rows) != 1 || claims.Rows[0].State != "recorded" || claims.Rows[0].Entry != nil || claims.NextCursor == "" {
		t.Fatal(claims, err)
	}
	claims, err = s.EditorialRegistry(ctx, ReportRequest{Filter: "claims", Cursor: claims.NextCursor})
	if err != nil || len(claims.Rows) != 1 || claims.Rows[0].Entry == nil || claims.Rows[0].Entry.ID != "claim-1" || claims.NextCursor != "" {
		t.Fatal(claims, err)
	}
	findings, err := s.EditorialRegistry(ctx, ReportRequest{Filter: "findings"})
	if err != nil || len(findings.Rows) != 1 || findings.Rows[0].State != "policy-off" || findings.Rows[0].Entry != nil {
		t.Fatal(findings, err)
	}
	if _, err := decodeEditorial([]byte(`{"schema_version":1,"registries":[{"kind":"claims","state":"policy-off","rows":[{"id":"bad"}]},{"kind":"findings","state":"recorded","rows":[]}]}`)); err == nil {
		t.Fatal("accepted rows in disabled registry")
	}
}
