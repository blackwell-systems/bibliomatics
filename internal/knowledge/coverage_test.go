package knowledge

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
)

func TestCoverageProjection(t *testing.T) {
	ctx := context.Background()
	in := projectionFixture(t, false)
	p, err := Project(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	d, err := document.Decode(in.Document.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	scope := inventory.Scope{Language: "go", Library: "fixture", Version: "1", Target: "linux"}
	v := inventory.Inventory{SchemaVersion: 1, Scope: scope, Provider: "fixture", Symbols: []inventory.Symbol{
		{ID: "a", Kind: "func", Name: "A", Signature: "func A()"},
		{ID: "b", Kind: "func", Name: "B", Signature: "func B()"},
		{ID: "c", Kind: "func", Name: "C", Signature: "func C()"},
	}}
	plan := inventory.Plan{SchemaVersion: 1, Scope: scope, Rows: []inventory.Disposition{
		{ID: "a", Status: "drafted", Section: "base"},
		{ID: "b", Status: "drafted", Section: "absent"},
	}}
	report := inventory.Reconcile(v, plan, d)
	overlay, err := p.Coverage(ctx, inputJSON(t, report))
	if err != nil {
		t.Fatal(err)
	}
	page, err := overlay.Page(ctx, 0, 2)
	if err != nil || page.NextOffset == nil || *page.NextOffset != 2 || page.Total != 3 ||
		page.BaseDigest != p.Graph.Digest() || page.GraphDigest == page.BaseDigest ||
		page.Rows[0].Resolution != "recorded_anchor" || page.Rows[1].Resolution != "unresolved_anchor" ||
		page.Rows[1].State != "invalid" {
		t.Fatal(page, err)
	}
	page.Rows[0].Section.Key = "mutated"
	again, err := overlay.Page(ctx, 0, 2)
	if err != nil || again.Rows[0].Section.Key != "base" {
		t.Fatal("mutable overlay", again, err)
	}
	last, err := overlay.Page(ctx, 2, 2)
	if err != nil || last.NextOffset != nil || last.Rows[0].State != "unplanned" || last.Rows[0].Section != nil {
		t.Fatal(last, err)
	}
	report.DocumentFingerprint = strings.Repeat("0", 64)
	if _, err := p.Coverage(ctx, inputJSON(t, report)); !errors.Is(err, ErrInvalid) {
		t.Fatal("mismatched document accepted", err)
	}
}
