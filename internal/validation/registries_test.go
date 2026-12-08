package validation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestEditorialAndConcepts(t *testing.T) {
	c := fixture(t)
	c.Config.Concepts = "concepts.json"
	c.Config.Claims = "claims.json"
	write(t, c, "concepts.json", `{"base":{"defined_at":"base","requires":["base"]}}`)
	write(t, c, "claims.json", `[{"id":"c","section":"base","claim":"claim","evidence":"source","status":"pending"}]`)
	write(t, c, "findings.json", `[{"id":"f","section":"base","description":"issue","severity":"must-fix","status":"open"}]`)
	consumeFixture(t, c)
	c.Concepts(true)
	c.Editorial(true)
	for _, want := range []string{"cycle", "awaits verification", "unresolved review finding"} {
		if !strings.Contains(messages(c), want) {
			t.Fatal(want, messages(c))
		}
	}
}
func TestExamples(t *testing.T) {
	c := fixture(t)
	c.Config.Examples = "examples.json"
	write(t, c, "examples.json", `[{"id":"bad","sources":["code/demo.go"],"command":["unavailable-example"]}]`)
	consumeFixture(t, c)
	c.Examples(context.Background(), true, true)
	if !strings.Contains(messages(c), "unavailable-example") {
		t.Fatal(messages(c))
	}
	c = fixture(t)
	consumeFixture(t, c)
	c.Examples(context.Background(), false, true)
	if !strings.Contains(messages(c), "release checks require example execution") {
		t.Fatal(messages(c))
	}
}

// The opt-in tagged scope measures example regions before any entry
// includes them, without double-reporting included regions (#24).
func TestTaggedListingScope(t *testing.T) {
	src := strings.Join([]string{
		"package demo",
		"// tag::ok[]",
		"func short() {}",
		"// end::ok[]",
		"// tag::outer[]",
		"// tag::wide[]",
		"func describe(name string, width int, fill byte, flags uint) (string, error) {",
		"\treturn name, nil",
		"}",
		"// end::wide[]",
		"// end::outer[]",
		"// tag::tall[]",
		"a", "b", "c", "d",
		"// end::tall[]",
		"// tag::unclosed[]",
		"func neverMeasured(aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa int) {}",
	}, "\n") + "\n"
	setup := func(scope string) *Check {
		c := fixture(t)
		c.Config.Examples = "examples.json"
		c.Config.Listing.Lines, c.Config.Listing.Columns, c.Config.Listing.Scope = 3, 72, scope
		write(t, c, "examples.json", `[{"id":"demo","sources":["code/demo.go"],"command":["true"]}]`)
		write(t, c, "code/demo.go", src)
		return c
	}
	c := setup("")
	c.Examples(context.Background(), false, false)
	if strings.Contains(located(c), "not yet included") {
		t.Fatal("default scope measured unincluded regions:", located(c))
	}

	c = setup("tagged")
	c.Examples(context.Background(), false, false)
	got := located(c)
	for _, want := range []string{
		"code/demo.go:7 (tag wide, not yet included): listing exceeds 72 columns",
		"code/demo.go:6 (tag outer, not yet included): listing exceeds 72 columns",
		"code/demo.go:13 (tag tall, not yet included): listing has 4 lines (limit 3)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	for _, bad := range []string{"tag ok", "unclosed", "tag::"} {
		if strings.Contains(got, bad) {
			t.Fatalf("unexpected %q in %s", bad, got)
		}
	}
	// The nested wide directive lines are excluded from the outer region: outer
	// spans 3 code lines, within the 3-line limit, and fails only on width.
	if strings.Contains(got, "tag outer, not yet included): listing has") {
		t.Fatal("directive lines counted in region:", got)
	}

	// Regions selected by parsed includes are measured at the include site only.
	c = setup("tagged")
	c.includedTags["code/demo.go"] = map[string]bool{"wide": true, "outer": true}
	c.Examples(context.Background(), false, false)
	if got := located(c); strings.Contains(got, "tag wide") || strings.Contains(got, "tag outer") || !strings.Contains(got, "tag tall") {
		t.Fatal(got)
	}
	c = setup("tagged")
	c.includedWhole["code/demo.go"] = true
	c.Examples(context.Background(), false, false)
	if strings.Contains(located(c), "not yet included") {
		t.Fatal("whole-file include still scanned:", located(c))
	}
}

func located(c *Check) string {
	var s []string
	for _, d := range c.Diagnostics {
		s = append(s, d.Where+": "+d.Message)
	}
	return strings.Join(s, "\n")
}

// editorialRuleRows exercises every claims and findings integrity rule.
const editorialClaimRows = `[
 {"id":"ok-pending","section":"base","claim":"c","evidence":"e","status":"pending"},
 {"id":"ok-verified","section":"base","claim":"c","evidence":"e","status":"verified","verified_against":"v1@abc"},
 {"id":"no-revision","section":"base","claim":"c","evidence":"e","status":"verified"},
 {"id":"bad-status","section":"base","claim":"c","evidence":"e","status":"approved"},
 {"id":"missing-fields","section":"base","status":"pending"},
 {"id":"unknown-anchor","section":"nowhere","claim":"c","evidence":"e","status":"pending"},
 {"id":"ok-pending","section":"base","claim":"c","evidence":"e","status":"pending"}
]`
const editorialFindingRows = `[
 {"id":"open-note","section":"base","description":"d","severity":"note","status":"open"},
 {"id":"closed-no-resolution","section":"base","description":"d","severity":"must-fix","status":"resolved"},
 {"id":"bad-severity","section":"next","description":"d","severity":"urgent","status":"open"},
 {"id":"bad-status","section":"base","description":"d","severity":"should-fix","status":"done","resolution":"r"}
]`

// check and the Docker-free document command share EditorialIssues (#32).
// Check.Editorial must report exactly its issues, interleaved per row with
// release rules in the order diagnostics have always been recorded.
func TestEditorialIssuesMatchCheck(t *testing.T) {
	c := fixture(t)
	c.Config.Claims = "claims.json"
	write(t, c, "claims.json", editorialClaimRows)
	write(t, c, "findings.json", editorialFindingRows)
	consumeFixture(t, c)
	c.Editorial(true)
	var got []string
	for _, d := range c.Diagnostics {
		got = append(got, d.Rule+" "+d.Where+": "+d.Message)
	}
	want := []string{
		"claims ok-pending: claim awaits verification",
		"integrity no-revision: verified claim needs version or evidence revision",
		"integrity bad-status: invalid claim status",
		"claims bad-status: claim awaits verification",
		"integrity missing-fields: claim, evidence and status required",
		"claims missing-fields: claim awaits verification",
		"integrity unknown-anchor: unknown section anchor",
		"claims unknown-anchor: claim awaits verification",
		"integrity claims: missing or duplicate ID ok-pending",
		"claims ok-pending: claim awaits verification",
		"integrity closed-no-resolution: closed finding needs resolution",
		"integrity bad-severity: invalid finding severity",
		"findings bad-severity: unresolved review finding",
		"integrity bad-status: invalid finding status",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	known := func(a string) bool { _, ok := c.IDs[a]; return ok }
	var shared []string
	for _, reg := range []struct{ kind, rows string }{{"claims", editorialClaimRows}, {"findings", editorialFindingRows}} {
		var rows []EditorialEntry
		if e := json.Unmarshal([]byte(reg.rows), &rows); e != nil {
			t.Fatal(e)
		}
		for _, issue := range EditorialIssues(reg.kind, rows, known) {
			shared = append(shared, "integrity "+issue.Where+": "+issue.Message)
		}
	}
	var integrity []string
	for _, line := range got {
		if strings.HasPrefix(line, "integrity ") {
			integrity = append(integrity, line)
		}
	}
	if strings.Join(shared, "\n") != strings.Join(integrity, "\n") {
		t.Fatalf("shared rules diverge from check:\n%s\nvs\n%s", strings.Join(shared, "\n"), strings.Join(integrity, "\n"))
	}
	// Draft mode applies no release rules.
	c.Diagnostics = nil
	c.Editorial(false)
	for _, d := range c.Diagnostics {
		if d.Rule != "integrity" {
			t.Fatalf("release rule in draft mode: %+v", d)
		}
	}
}
