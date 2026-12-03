package validation

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/config"
	"github.com/blackwell-systems/technical-book-toolkit/internal/policy"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func TestRecordedDependencyGraphParity(t *testing.T) {
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := New(root, config.Config{GlobalDependencies: []string{"policy.json"}, GlobalPrefixes: []string{"styles/"}}, policy.Policy{})
	c.Dependencies = map[string]map[string]bool{
		"a.adoc": {"a.adoc": true, "shared.adoc": true, "optional.adoc": true},
		"b.adoc": {"b.adoc": true, "shared.adoc": true},
	}
	c.Optional = map[string]map[string]bool{"a.adoc": {"optional.adoc": true}}
	raw, err := json.Marshal(c.DependencyGraph())
	if err != nil {
		t.Fatal(err)
	}
	g, err := DecodeDependencyGraph(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"shared.adoc", []string{"a.adoc", "b.adoc"}},
		{"optional.adoc", []string{"a.adoc"}},
		{"policy.json", []string{"a.adoc", "b.adoc"}},
		{"styles/new.css", []string{"a.adoc", "b.adoc"}},
		{"unrelated.adoc", []string{}},
	} {
		live, err := c.Affected([]string{tc.path})
		recorded := []string{}
		for _, row := range g.Affected([]string{tc.path}) {
			recorded = append(recorded, row.Entry)
		}
		if err != nil || !reflect.DeepEqual(live, tc.want) || !reflect.DeepEqual(recorded, tc.want) {
			t.Fatal(tc, live, recorded, err)
		}
	}
	g.Entries[0].Required = append(g.Entries[0].Required, "../outside")
	raw, err = json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeDependencyGraph(raw); err == nil {
		t.Fatal("accepted invalid edge")
	}
}
