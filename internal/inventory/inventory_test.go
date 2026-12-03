package inventory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
)

func fixture(t *testing.T) (Inventory, Plan, document.Document) {
	t.Helper()
	s := Scope{Language: "example", Library: "sample", Version: "1.0", Target: "portable"}
	v := Inventory{SchemaVersion: 1, Scope: s, Provider: "fixture", Symbols: []Symbol{
		{ID: "demo", Kind: "package", Name: "demo", Signature: "package demo"},
		{ID: "demo.run", Kind: "function", Name: "run", Signature: "run()"},
		{ID: "demo.old", Kind: "function", Name: "old", Signature: "old()", Deprecated: true},
	}}
	p := Plan{SchemaVersion: 1, Scope: s, Rows: []Disposition{
		{ID: "demo", Status: "complete", Section: "api", Evidence: "fixture review", Reviewer: "fixture", Fingerprint: Fingerprint(s, v.Symbols[0])},
		{ID: "demo.run", Status: "drafted", Section: "api"},
	}}
	d, err := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","nodes":[{"kind":"section","id":"api"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return v, p, d
}
func TestReconcile(t *testing.T) {
	v, p, d := fixture(t)
	r := Reconcile(v, p, d)
	if r.Complete || len(r.Errors) != 0 || r.Total != 3 || r.Unplanned != 1 || r.States["complete"] != 1 || r.States["drafted"] != 1 {
		t.Fatal(r)
	}
	p.Rows[1].Status = "complete"
	p.Rows[1].Evidence = "fixture review"
	p.Rows[1].Reviewer = "fixture"
	p.Rows[1].Fingerprint = Fingerprint(v.Scope, v.Symbols[1])
	p.Rows = append(p.Rows, Disposition{ID: "demo.old", Status: "excluded", Evidence: "fixture exclusion review", Reviewer: "fixture", Rationale: "Deprecated in sample", Fingerprint: Fingerprint(v.Scope, v.Symbols[2])})
	r = Reconcile(v, p, d)
	if !r.Complete || r.Unplanned != 0 || len(r.Errors) != 0 {
		t.Fatal(r)
	}
	name := filepath.Join(t.TempDir(), "coverage.json")
	write := func(r Report) {
		t.Helper()
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(r)
	if _, err := ReadReport(name); err != nil {
		t.Fatal(err)
	}
	r.States["complete"]++
	write(r)
	if _, err := ReadReport(name); err == nil {
		t.Fatal("accepted inconsistent counts")
	}
	v.Symbols[0].Signature = "changed"
	r = Reconcile(v, p, d)
	if r.Complete || r.States["invalid"] != 1 || len(r.Errors) == 0 {
		t.Fatal(r)
	}
}
func TestInvalidPlan(t *testing.T) {
	v, p, d := fixture(t)
	p.Rows[0].Section = "missing"
	p.Rows = append(p.Rows, p.Rows[0], Disposition{ID: "removed", Status: "planned"})
	r := Reconcile(v, p, d)
	for _, want := range []string{"unknown section", "duplicate disposition", "unknown or removed API"} {
		if !strings.Contains(strings.Join(r.Errors, "\n"), want) {
			t.Fatal(want, r)
		}
	}
	p.Scope.Version = "2"
	if r = Reconcile(v, p, d); r.Complete || len(r.Errors) == 0 {
		t.Fatal(r)
	}
	v.Symbols = append(v.Symbols, v.Symbols[0])
	if err := v.Validate(); err == nil {
		t.Fatal("accepted duplicate inventory ID")
	}
}
