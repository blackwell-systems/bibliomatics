package validation

import (
	"github.com/blackwell-systems/technical-book-toolkit/internal/config"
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
func TestScanner(t *testing.T) {
	c := fixture(t)
	c.Manuscript()
	if len(c.Diagnostics) != 0 || !c.Dependencies["book.adoc"]["code/demo.go"] {
		t.Fatal(messages(c), c.Dependencies)
	}
	a, e := c.Affected([]string{"code/demo.go"})
	if e != nil || len(a) != 1 || a[0] != "book.adoc" {
		t.Fatal(a, e)
	}
}
func TestScannerFailures(t *testing.T) {
	c := fixture(t)
	write(t, c, "book.adoc", "[#base]\nThis is seamless — no. See <<missing>>.\ninclude::next.adoc[]\n")
	write(t, c, "code/demo.go", "package main\n")
	c.Manuscript()
	s := messages(c)
	for _, want := range []string{"missing tag", "em dash", "forbidden prose term", "unresolved cross-reference"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %s: %s", want, s)
		}
	}
}
func TestCycle(t *testing.T) {
	c := fixture(t)
	write(t, c, "next.adoc", "[#base]\ninclude::book.adoc[]\n")
	c.Manuscript()
	s := messages(c)
	if !strings.Contains(s, "duplicate ID") || !strings.Contains(s, "cyclic manuscript include") {
		t.Fatal(s)
	}
}
