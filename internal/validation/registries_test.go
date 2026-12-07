package validation

import (
	"context"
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
