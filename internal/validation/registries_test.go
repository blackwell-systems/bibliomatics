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
