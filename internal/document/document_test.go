package document

import (
	"strings"
	"testing"
)

func TestModel(t *testing.T) {
	d, e := Decode([]byte(`{"schema_version":1,"format":"future-format","entry":"book.md","nodes":[{"kind":"section","id":"first"},{"kind":"listing","parent":0,"attributes":{"language":"python"}},{"kind":"image","parent":0,"attributes":{"alt":"Diagram"}}]}`))
	if e != nil {
		t.Fatal(e)
	}
	a := d.Anchors()
	if len(a) != 1 || a[0] != "first" {
		t.Fatal(a)
	}
	good := "first"
	bad := "missing"
	if r := d.Validate([]RegistryRow{{ID: "claim", Section: &good}}); len(r.Findings) != 0 {
		t.Fatal(r)
	}
	if r := d.Validate([]RegistryRow{{ID: "claim", Section: &bad}}); len(r.Findings) != 1 || !strings.Contains(r.Findings[0], "unknown AST anchor") {
		t.Fatal(r)
	}
}
func TestInvalid(t *testing.T) {
	for _, nodes := range []string{`[{"kind":"section","parent":0}]`, `[{"kind":"section","line":-1}]`, `[{"kind":"section","attributes":"bad"}]`, `[{"kind":""}]`, `null`} {
		if _, e := Decode([]byte(`{"schema_version":1,"format":"x","entry":"x","nodes":` + nodes + `}`)); e == nil {
			t.Errorf("accepted %s", nodes)
		}
	}
}
func TestFindings(t *testing.T) {
	d, e := Decode([]byte(`{"schema_version":1,"format":"x","entry":"x","nodes":[{"kind":"section","id":"a"},{"kind":"image","id":"a"}],"diagnostics":[{"severity":"WARN","message":"bad include"}]}`))
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Findings()) != 3 {
		t.Fatal(d.Findings())
	}
}
