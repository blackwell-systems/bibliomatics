package document

import (
	"encoding/json"
	"fmt"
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
		`{"schema_version":3,"entries":{}}`,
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

func TestPlannedOwners(t *testing.T) {
	plan, err := DecodeDestinationPlan([]byte(`{"schema_version":2,"entries":{"book.adoc":["later","unused"],"other.adoc":["far"]},"owners":{"book.adoc":{"later":{"id":"ch-later","title":"Later chapter"}},"other.adoc":{"far":{"id":"ch-far"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	d := Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc", Parser: &Parser{Name: "fixture", Version: "1"}, Nodes: []Node{{Kind: "paragraph", Path: "book.adoc"}}, Includes: []string{}, Catalog: []string{}, Inline: []Inline{}}
	plan.Apply(&d)
	if len(d.PlannedOwners) != 1 || d.PlannedOwners["later"] != (PlannedOwner{"ch-later", "Later chapter"}) {
		t.Fatal("owners not limited to the applied entry", d.PlannedOwners)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = Decode(raw); err != nil || d.PlannedOwners["later"].ID != "ch-later" {
		t.Fatal(d.PlannedOwners, err)
	}
	// A snapshot that names an owner for an undeclared target is rejected.
	bad := strings.Replace(string(raw), `"planned_owners":{"later"`, `"planned_owners":{"typo"`, 1)
	if _, err := Decode([]byte(bad)); err == nil {
		t.Fatal("accepted owner for undeclared target")
	}
	for _, raw := range []string{
		`{"schema_version":1,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":{"later":{"id":"x"}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":{"typo":{"id":"x"}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"other.adoc":{"later":{"id":"x"}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":{"later":{"id":""}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":{"later":{"id":"a\u0007b"}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":{"later":{"id":"` + strings.Repeat("x", 257) + `"}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":{"later":{"id":"x","extra":1}}}}`,
		`{"schema_version":2,"entries":{"book.adoc":["later"]},"owners":{"book.adoc":null}}`,
	} {
		if _, err := DecodeDestinationPlan([]byte(raw)); err == nil {
			t.Error("accepted invalid owner plan", raw)
		}
	}
	// Schema 2 without owners is valid and behaves like schema 1.
	if p, err := DecodeDestinationPlan([]byte(`{"schema_version":2,"entries":{"book.adoc":["later"]}}`)); err != nil || p.Owners != nil {
		t.Fatal(p, err)
	}
}

// Snapshots from plans without owners must serialize exactly as before, so
// fingerprints, receipts and graph inputs are unchanged.
func TestPlanWithoutOwnersKeepsSnapshotBytes(t *testing.T) {
	for _, raw := range []string{`{"schema_version":1,"entries":{"book.adoc":["later"]}}`, `{"schema_version":2,"entries":{"book.adoc":["later"]}}`} {
		plan, err := DecodeDestinationPlan([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		d := Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc", Parser: &Parser{Name: "fixture", Version: "1"}, Nodes: []Node{}, Includes: []string{}, Catalog: []string{}, Inline: []Inline{}}
		plan.Apply(&d)
		got, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		const want = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","nodes":[],"diagnostics":null,"parser":{"name":"fixture","version":"1"},"includes":[],"missing_optional_includes":null,"anchors":[],"inline":[],"planned_destinations":["later"]}`
		if string(got) != want {
			t.Fatalf("snapshot bytes changed\n got %s\nwant %s", got, want)
		}
	}
}

// The destination limit applies per entry, matching Apply and the renderer;
// the byte and entry caps bound the whole file (#22).
func TestDestinationPlanLimits(t *testing.T) {
	ids := func(prefix string, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%s%d", prefix, i)
		}
		return out
	}
	plan := func(entries map[string][]string) []byte {
		b, err := json.Marshal(DestinationPlan{SchemaVersion: 1, Entries: entries})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, err := DecodeDestinationPlan(plan(map[string][]string{"guide.adoc": ids("a", 6000), "other.adoc": ids("b", 6000)})); err != nil {
		t.Fatal("rejected two entries within the per-entry limit:", err)
	}
	_, err := DecodeDestinationPlan(plan(map[string][]string{"guide.adoc": ids("a", maxPlannedDestinations+1)}))
	if err == nil || !strings.Contains(err.Error(), `"guide.adoc"`) || !strings.Contains(err.Error(), "10001") || !strings.Contains(err.Error(), "10000") {
		t.Fatal("expected a per-entry limit error naming the entry and values:", err)
	}
	many := map[string][]string{}
	for i := 0; i <= maxPlanEntries; i++ {
		many[fmt.Sprintf("e%d.adoc", i)] = []string{"x"}
	}
	if _, err := DecodeDestinationPlan(plan(many)); err == nil || !strings.Contains(err.Error(), "257 entries") {
		t.Fatal("expected an entry-count error:", err)
	}
	big := []byte(`{"schema_version":1,"entries":{"a.adoc":[` + strings.Repeat(`"x",`, MaxPlanBytes/4) + `"y"]}}`)
	if _, err := DecodeDestinationPlan(big); err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatal("expected a byte-limit error:", err)
	}
}
