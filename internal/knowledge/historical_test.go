package knowledge

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

func historicalFixture(t *testing.T, reverse bool) HistoricalInput {
	t.Helper()
	p := projectionFixture(t, reverse)
	plan := evidence.Plan{SchemaVersion: 1, Edition: "light", Command: []string{"fixture", "{output}"}, Inputs: []string{"book.adoc"}, Required: []string{"document.json", "concepts.json", "dependency-graph.json"}}
	planInput := inputJSON(t, plan)
	exit := 0
	receipt := evidence.Receipt{SchemaVersion: 1, Edition: "light", PlanSHA256: planInput.SHA256, Command: plan.Command,
		Inputs: map[string]string{"book.adoc": strings.Repeat("a", 64)}, ExitCode: &exit,
		Artifacts: map[string]string{"document.json": p.Document.SHA256, "concepts.json": p.Concepts.SHA256, "dependency-graph.json": p.Dependencies.SHA256}}
	return HistoricalInput{Publication: "fixture", Edition: "light", Receipt: inputJSON(t, receipt), Plan: planInput,
		Document: p.Document, Concepts: p.Concepts, Dependencies: p.Dependencies}
}

func TestHistoricalProjection(t *testing.T) {
	ctx := context.Background()
	a, b := historicalFixture(t, false), historicalFixture(t, true)
	before, err := ProjectHistorical(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	after, err := ProjectHistorical(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	q := CompareRequest{BeforeDigest: before.GraphDigest(), AfterDigest: after.GraphDigest(), Changes: 128, Bytes: MaxQueryBytes}
	diff, err := CompareHistorical(ctx, before, after, q)
	if err != nil || diff.Status != "historical_reports_only" || diff.Comparison.Before.Snapshot != a.Receipt.SHA256 || diff.Comparison.EvidenceChanges == 0 {
		t.Fatal(diff, err)
	}
	a.Document = b.Document
	if _, err := ProjectHistorical(ctx, a); !errors.Is(err, ErrInvalid) {
		t.Fatal("mixed historical reports", err)
	}
	a = historicalFixture(t, false)
	a.Receipt.SHA256 = strings.Repeat("0", 64)
	if _, err := ProjectHistorical(ctx, a); !errors.Is(err, ErrInvalid) {
		t.Fatal("unpinned receipt", err)
	}
	a = historicalFixture(t, false)
	a.Edition = "dark"
	if _, err := ProjectHistorical(ctx, a); !errors.Is(err, ErrInvalid) {
		t.Fatal("mixed edition", err)
	}
	a = historicalFixture(t, false)
	a.Plan = inputJSON(t, evidence.Plan{})
	if _, err := ProjectHistorical(ctx, a); !errors.Is(err, ErrInvalid) {
		t.Fatal("wrong plan", err)
	}
	a = historicalFixture(t, false)
	a.Publication = "other"
	other, err := ProjectHistorical(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	q.BeforeDigest = other.GraphDigest()
	if _, err := CompareHistorical(ctx, other, after, q); !errors.Is(err, ErrInvalid) {
		t.Fatal("mixed publication", err)
	}
}
