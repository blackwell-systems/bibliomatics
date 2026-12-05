package document

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestPlannedDestinations(t *testing.T) {
	plan, err := DecodeDestinationPlan([]byte(`{"schema_version":1,"entries":{"book.adoc":["later"],"other.adoc":["typo"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	d := Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser:   &Parser{Name: "fixture", Version: "1"},
		Nodes:    []Node{{Kind: "paragraph", Path: "book.adoc"}},
		Includes: []string{}, Catalog: []string{},
		Inline: []Inline{
			{Kind: "xref", Owner: 0, Attributes: map[string]any{"refid": "later"}},
			{Kind: "xref", Owner: 0, Attributes: map[string]any{"refid": "typo"}},
			{Kind: "xref", Owner: 0, Attributes: map[string]any{"refid": "later", "path": "other.html"}},
		},
	}
	plan.Apply(&d)
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	d, err = Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Anchors()) != 0 || len(d.PendingReferences()) != 1 || d.PendingReferences()[0].Target != "later" {
		t.Fatal(d.Anchors(), d.PendingReferences())
	}
	if f := d.Findings(); len(f) != 1 || !strings.Contains(f[0], "typo") {
		t.Fatal(f)
	}
	target := "later"
	if r := d.Validate([]RegistryRow{{ID: "claim", Section: &target}}); len(r.Findings) != 2 {
		t.Fatal("planned anchor satisfied registry", r)
	}
	d.Catalog = append(d.Catalog, "later")
	if len(d.PendingReferences()) != 0 || !slices.Equal(d.Anchors(), []string{"later"}) {
		t.Fatal("destination did not resolve", d.PendingReferences())
	}
	plan.Apply(&d)
	d.Catalog = nil
	if len(d.PendingReferences()) != 1 {
		t.Fatal("deleting actual destination failed to restore pending reference")
	}
}

func TestInvalidDestinationPlans(t *testing.T) {
	for _, raw := range []string{
		`{"schema_version":2,"entries":{}}`,
		`{"schema_version":1,"entries":{"../escape":["later"]}}`,
		`{"schema_version":1,"entries":{"book.adoc":["later","later"]}}`,
		`{"schema_version":1,"entries":{"book.adoc":["bad target"]}}`,
		`{"schema_version":1,"entries":{"book.adoc":null}}`,
		`{"schema_version":1,"entries":{}} {}`,
	} {
		if _, err := DecodeDestinationPlan([]byte(raw)); err == nil {
			t.Fatal("accepted invalid plan", raw)
		}
	}
}
