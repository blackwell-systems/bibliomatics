package config

import "testing"

func TestConfig(t *testing.T) {
	good := `{"schema_version":1,"profile":"strict-v1","entries":["book.adoc"],"concepts":"concepts.json","claims":"claims.json","findings":"findings.json","examples":"examples.json"}`
	c, p, e := Decode([]byte(good))
	if e != nil || p.Name != "strict-v1" || c.Listing.Lines != 30 {
		t.Fatal(c, p, e)
	}
	for _, bad := range []string{
		`{"entries":["book.adoc"]}`,
		`{"profile":"compatibility-v1","entries":[]}`,
		`{"profile":"compatibility-v1","entries":["book.adoc"],"listing":{"lines":-1}}`,
		`{"profile":"compatibility-v1","entries":["book.adoc"],"listing":{"lines":30,"columns":72,"scope":"everything"}}`,
		`{"profile":"compatibility-v1","entries":["book.adoc"],"unknown":true}`,
		good + " {}",
	} {
		if _, _, e := Decode([]byte(bad)); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestDerivedAssetsAndExampleScope(t *testing.T) {
	base := `{"profile":"compatibility-v1","entries":["book.adoc"]`
	if _, _, err := Decode([]byte(base + `,"example_scope":"tree"}`)); err != nil {
		t.Fatal(err)
	}
	ok := base + `,"example_scope":"directory","derived_assets":[{"pattern":"book/diagrams/generated/{name}-light.svg","inputs":["book/diagrams/{name}.svg.tmpl","book/style/*.css"]}]}`
	if c, _, err := Decode([]byte(ok)); err != nil || len(c.DerivedAssets) != 1 || c.ExampleScope != "directory" {
		t.Fatal(c, err)
	}
	for _, bad := range []string{
		base + `,"example_scope":"recursive"}`,
		base + `,"derived_assets":[{"pattern":"a/{name}/{name}.svg","inputs":["x"]}]}`,
		base + `,"derived_assets":[{"pattern":"a.svg","inputs":[]}]}`,
		base + `,"derived_assets":[{"pattern":"a.svg","inputs":["../outside"]}]}`,
		base + `,"derived_assets":[{"pattern":"/abs.svg","inputs":["x"]}]}`,
	} {
		if _, _, err := Decode([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
