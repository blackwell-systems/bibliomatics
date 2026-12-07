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
