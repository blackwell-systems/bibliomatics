package knowledge

import (
	"context"
	"errors"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

func TestEditorialProjection(t *testing.T) {
	ctx := context.Background()
	p, err := Project(ctx, projectionFixture(t, false))
	if err != nil {
		t.Fatal(err)
	}
	report := validation.EditorialReport{SchemaVersion: 1, Registries: []validation.EditorialRegistry{
		{Kind: "claims", State: "recorded", Rows: []validation.EditorialEntry{
			{ID: "claim", Section: "base", Status: "verified"},
			{ID: "claim", Section: "another-entry", Status: "pending"},
			{ID: "", Status: "pending"},
		}},
		{Kind: "findings", State: "not-configured", Rows: []validation.EditorialEntry{}},
	}}
	overlay, err := p.Editorial(ctx, inputJSON(t, report))
	if err != nil {
		t.Fatal(err)
	}
	page, err := overlay.Page(ctx, 0, 2)
	if err != nil || page.Total != 3 || len(page.Registries) != 2 || page.Registries[1].State != "not-configured" ||
		page.Rows[0].IdentityState != "duplicate" || page.Rows[1].IdentityState != "duplicate" ||
		page.Rows[0].ID == page.Rows[1].ID || page.Rows[0].Resolution != "recorded_anchor" ||
		page.Rows[1].Resolution != "not_in_selected_entry" || page.Rows[0].Status != "verified" ||
		page.BaseDigest != p.Graph.Digest() || page.NextOffset == nil {
		t.Fatal(page, err)
	}
	last, err := overlay.Page(ctx, 2, 2)
	if err != nil || last.NextOffset != nil || last.Rows[0].IdentityState != "missing_or_invalid" || last.Rows[0].Section != nil {
		t.Fatal(last, err)
	}
	report.Registries[0].State = "policy-off"
	if _, err := p.Editorial(ctx, inputJSON(t, report)); !errors.Is(err, ErrInvalid) {
		t.Fatal("disabled registry with rows accepted", err)
	}
}
