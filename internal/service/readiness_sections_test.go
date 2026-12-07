package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/readiness"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// readinessWorkspace seals a run whose command copies prepared reports.
// With full=false only document.json is recorded.
func readinessWorkspace(t *testing.T, full bool) (workspace.Root, *Inspection) {
	t.Helper()
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	line := func(n int) *int { return &n }
	parent := func(n int) *int { return &n }
	d := document.Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser: &document.Parser{Name: "fixture", Version: "1"},
		Nodes: []document.Node{
			{Kind: "section", ID: "guide", Title: "Guide", Path: "book.adoc", Line: line(1)},
			{Kind: "paragraph", Path: "book.adoc", Line: line(3), Parent: parent(0)},
			{Kind: "section", ID: "child", Title: "Child", Path: "book.adoc", Line: line(5), Parent: parent(0)},
			{Kind: "paragraph", Path: "book.adoc", Line: line(7), Parent: parent(2)},
		},
		Includes: []string{}, Catalog: []string{"child", "guide"},
		Inline:              []document.Inline{{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "later"}}},
		PlannedDestinations: []string{"later"},
	}
	files := map[string]any{"document.json": d}
	if full {
		scope := inventory.Scope{Language: "go", Library: "fixture", Version: "1", Target: "test"}
		inv := inventory.Inventory{SchemaVersion: 1, Scope: scope, Provider: "fixture", Symbols: []inventory.Symbol{
			{ID: "A", Kind: "func", Name: "A", Signature: "func A()"},
			{ID: "B", Kind: "func", Name: "B", Signature: "func B()"},
			{ID: "C", Kind: "func", Name: "C", Signature: "func C()"},
		}}
		plan := inventory.Plan{SchemaVersion: 1, Scope: scope, Rows: []inventory.Disposition{
			{ID: "A", Status: "drafted", Section: "guide"},
			{ID: "B", Status: "excluded", Rationale: "internal helper", Evidence: "design note", Reviewer: "editor",
				Fingerprint: inventory.Fingerprint(scope, inventory.Symbol{ID: "B", Kind: "func", Name: "B", Signature: "func B()"})},
		}}
		files["coverage.json"] = inventory.Reconcile(inv, plan, d)
		files["editorial.json"] = validation.EditorialReport{SchemaVersion: 1, Registries: []validation.EditorialRegistry{
			{Kind: "claims", State: "recorded", Rows: []validation.EditorialEntry{{ID: "c1", Section: "child", Claim: "Pending claim.", Evidence: "spec", Status: "pending"}}},
			{Kind: "findings", State: "recorded", Rows: []validation.EditorialEntry{{ID: "f1", Section: "guide", Description: "Reopened.", Severity: "must-fix", Status: "open"}}},
		}}
		p, err := policy.New(policy.Config{})
		if err != nil {
			t.Fatal(err)
		}
		diagnostics, err := policy.Evaluate(p, []policy.Diagnostic{{Rule: "prose", Where: "book.adoc:3", Message: "forbidden term", Anchor: "guide"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		diagnostics.CheckScope = &policy.CheckScope{ExamplesRequested: false}
		files["diagnostics.json"] = diagnostics
	}
	if err := os.Mkdir(filepath.Join(string(root), "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, v := range files {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(string(root), "src", name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := json.Marshal(evidence.Plan{SchemaVersion: 1, Edition: "light", Command: []string{"cp", "-R", "src", "{output}"}, Inputs: []string{"src"}, Required: []string{"document.json"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "plan.json"), plan, 0600); err != nil {
		t.Fatal(err)
	}
	if err := evidence.Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	s, err := NewInspection(root, "plan.json", "run")
	if err != nil {
		t.Fatal(err)
	}
	return root, s
}

func TestSectionReadiness(t *testing.T) {
	root, s := readinessWorkspace(t, true)
	ctx := context.Background()
	r, err := s.SectionReadiness(ctx, SectionReadinessRequest{})
	if err != nil || r.Status != "current" || r.Data == nil {
		t.Fatal(r, err)
	}
	p := r.Data
	if p.Sources.Coverage != readiness.Recorded || p.Sources.Claims != "recorded" || p.Sources.Diagnostics != readiness.Recorded || p.Sources.Acceptance != readiness.NotRecorded {
		t.Fatalf("sources %+v", p.Sources)
	}
	if p.Matching != 2 || len(p.Sections) != 2 || p.Totals.Sections != 2 {
		t.Fatalf("sections %+v", p.Sections)
	}
	guide, child := p.Sections[0], p.Sections[1]
	kinds := func(s readiness.Section) string {
		out := []string{}
		for _, b := range s.Blockers.Items {
			out = append(out, b.Kind+":"+b.ID)
		}
		return strings.Join(out, " ")
	}
	if got := kinds(guide); !strings.HasPrefix(got, "coverage:A diagnostic:") || !strings.HasSuffix(got, " finding:f1 reference:later") {
		t.Fatalf("guide blockers: %s", got)
	}
	if got := kinds(child); got != "claim:c1" {
		t.Fatalf("child blockers: %s", got)
	}
	if p.Book.Coverage["unplanned"] != 1 || p.Book.Coverage["excluded"] != 1 || p.Book.Examples.Attribution != "unsupported" {
		t.Fatalf("book %+v", p.Book)
	}
	if p.StagesState != "recorded" || len(p.Stages) == 0 {
		t.Fatalf("book-level quality stages: %s %d", p.StagesState, len(p.Stages))
	}

	// Exact section filter; unknown and paging rules.
	one, err := s.SectionReadiness(ctx, SectionReadinessRequest{Filter: "child"})
	if err != nil || one.Data.Matching != 1 || one.Data.Sections[0].Anchor != "child" || one.Data.Totals != p.Totals {
		t.Fatal(one, err)
	}
	if _, err := s.SectionReadiness(ctx, SectionReadinessRequest{Filter: "absent"}); !errors.Is(err, ErrUnknownSection) || !errors.Is(err, ErrInvalidPage) {
		t.Fatal("absent section filter", err)
	}
	first, err := s.SectionReadiness(ctx, SectionReadinessRequest{Limit: 1})
	if err != nil || len(first.Data.Sections) != 1 || first.Data.NextCursor == "" {
		t.Fatal(first, err)
	}
	rest, err := s.SectionReadiness(ctx, SectionReadinessRequest{Limit: 1, Cursor: first.Data.NextCursor})
	if err != nil || len(rest.Data.Sections) != 1 || rest.Data.Sections[0].Anchor != "child" || rest.Data.NextCursor != "" {
		t.Fatal(rest, err)
	}
	if _, err := s.SectionReadiness(ctx, SectionReadinessRequest{Filter: "guide", Cursor: first.Data.NextCursor}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("cursor reused across filters", err)
	}

	// Dispatcher parity and the artifacts actually read.
	q, err := s.Query(ctx, QueryRequest{Operation: "section-readiness", Filter: "guide"})
	if err != nil || q.Status != "current" || strings.Join(q.Artifacts, ",") != "document.json,coverage.json,editorial.json,diagnostics.json" {
		t.Fatal(q, err)
	}
	if _, err := s.Query(ctx, QueryRequest{Operation: "section-readiness", Query: "x"}); !errors.Is(err, ErrInvalidPage) {
		t.Fatal(err)
	}

	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence|ReadSections|ReadCoverage|ReadDiagnostics)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.SectionReadiness(ctx, SectionReadinessRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal("editorial grant not required", err)
	}
	noQuality, err := NewInspectionWithCapabilities(root, "plan.json", "run", SectionReadinessCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := noQuality.SectionReadiness(ctx, SectionReadinessRequest{}); err != nil || r.Data.StagesState != "unavailable" || r.Data.Stages != nil {
		t.Fatal("quality stages without the quality grant", r, err)
	}

	// Stale evidence withholds every section fact.
	if err := os.WriteFile(filepath.Join(string(root), "src", "extra.txt"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	stale, err := s.SectionReadiness(ctx, SectionReadinessRequest{})
	if err != nil || stale.Status != "stale" || stale.Data != nil {
		t.Fatal(stale, err)
	}
}

// A run without coverage, editorial or diagnostics reports them as not-run,
// lists only the artifacts it read, and still reports pending references.
func TestSectionReadinessUnrunSources(t *testing.T) {
	_, s := readinessWorkspace(t, false)
	ctx := context.Background()
	q, err := s.Query(ctx, QueryRequest{Operation: "section-readiness"})
	if err != nil || q.Status != "current" || strings.Join(q.Artifacts, ",") != "document.json" {
		t.Fatal(q, err)
	}
	r, err := s.SectionReadiness(ctx, SectionReadinessRequest{})
	if err != nil || r.Data == nil {
		t.Fatal(r, err)
	}
	if r.Data.Sources.Coverage != readiness.NotRun || r.Data.Sources.Claims != readiness.NotRun || r.Data.Sources.Diagnostics != readiness.NotRun || r.Data.Book.Examples.Requested {
		t.Fatalf("sources %+v", r.Data.Sources)
	}
	if r.Data.Totals.Blockers.Total != 1 || r.Data.Sections[0].References.Events != 1 {
		t.Fatalf("pending reference blocker: %+v", r.Data.Totals.Blockers)
	}
}
