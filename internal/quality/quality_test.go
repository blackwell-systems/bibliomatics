package quality

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/inventory"
)

func TestQuality(t *testing.T) {
	dir := t.TempDir()
	scope := inventory.Scope{Language: "example", Library: "sample", Version: "1", Target: "portable"}
	v := inventory.Inventory{SchemaVersion: 1, Scope: scope, Provider: "fixture", Symbols: []inventory.Symbol{{ID: "demo", Kind: "function", Name: "demo", Signature: "demo()"}}}
	d := document.Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc", Nodes: []document.Node{}}
	report := inventory.Reconcile(v, inventory.Plan{SchemaVersion: 1, Scope: scope, Rows: []inventory.Disposition{}}, d)
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if e := os.WriteFile(filepath.Join(dir, "coverage.json"), data, 0600); e != nil {
		t.Fatal(e)
	}
	r, e := Summarize(dir)
	if e != nil || r.ReleaseApproved || len(r.Stages) != 6 || r.Stages[2].Status != "incomplete" {
		t.Fatal(r, e)
	}
	if e = os.WriteFile(filepath.Join(dir, "diagnostics.json"), []byte(`{"blocking":1,"diagnostics":[{"disposition":"blocking"}]}`), 0600); e != nil {
		t.Fatal(e)
	}
	r, e = Summarize(dir)
	if e != nil || r.Stages[0].Status != "fail" {
		t.Fatal(r, e)
	}
	var b bytes.Buffer
	if e = RenderHTML(&b, r); e != nil || !strings.Contains(b.String(), "1 blocking") {
		t.Fatal(b.String(), e)
	}
	if e = os.WriteFile(filepath.Join(dir, "diagnostics.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Summarize(dir); e == nil {
		t.Fatal("accepted missing report fields")
	}
}
