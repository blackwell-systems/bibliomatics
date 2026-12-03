package validation

import (
	"github.com/blackwell-systems/technical-book-toolkit/internal/config"
	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) *Check {
	t.Helper()
	root, e := workspace.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	c, p, e := config.Decode([]byte(`{"profile":"standard-v1","entries":["book.adoc"],"findings":"findings.json","attributes":{"codedir":"code"},"prose":{"no_em_dash":true,"forbidden":["seamless"]}}`))
	if e != nil {
		t.Fatal(e)
	}
	check := New(root, c, p)
	write(t, check, "book.adoc", "[#base]\n== Base\nSee <<next>>.\ninclude::next.adoc[]\n")
	write(t, check, "next.adoc", "[#next]\n== Next\n[source,go]\n----\ninclude::{codedir}/demo.go[tag=main,indent=0]\n----\n")
	write(t, check, "code/demo.go", "// tag::main[]\npackage main\n// end::main[]\n")
	return check
}
func write(t *testing.T, c *Check, name, s string) {
	t.Helper()
	p := filepath.Join(string(c.Root), name)
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func messages(c *Check) string {
	var s []string
	for _, d := range c.Diagnostics {
		s = append(s, d.Message)
	}
	return strings.Join(s, "\n")
}
func consumeFixture(t *testing.T, c *Check) {
	t.Helper()
	d, err := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":["next.adoc","code/demo.go"],"anchors":["base","next"],"inline":[],"nodes":[{"kind":"section","id":"base"},{"kind":"section","id":"next"},{"kind":"listing","attributes":{"source":"package main"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	c.consumeDocument(d)
}
