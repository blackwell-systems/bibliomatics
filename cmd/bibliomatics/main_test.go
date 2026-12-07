package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

func TestDocumentCommand(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "doc.json")
	report := filepath.Join(dir, "report.json")
	if e := os.WriteFile(in, []byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","nodes":[{"kind":"section","id":"a"}]}`), 0600); e != nil {
		t.Fatal(e)
	}
	var out, errs bytes.Buffer
	if code := run([]string{"document", "--input", in, "--report", report}, &out, &errs); code != 0 {
		t.Fatalf("%d %s", code, errs.String())
	}
	if _, e := os.Stat(report); e != nil {
		t.Fatal(e)
	}
	if code := run([]string{"document"}, &out, &errs); code != 2 {
		t.Fatal(code)
	}
}

func TestPDFCompareUsage(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"pdf-compare", "--help"}, &out, &errs); code != 0 {
		t.Fatal(code)
	}
	if code := run([]string{"pdf-compare", "--reference", "a.pdf", "--candidate", "b.pdf", "--mode", "unknown"}, &out, &errs); code != 2 {
		t.Fatal(code)
	}
}

// A failing parse explains itself on stderr (#21).
func TestParseFindingsAreReported(t *testing.T) {
	line := 6
	d := document.Document{SchemaVersion: 1, Format: "asciidoc", Entry: "guide.adoc", Parser: &document.Parser{Name: "fixture", Version: "1"},
		Nodes: []document.Node{{Kind: "paragraph", Path: "guide.adoc", Line: &line}}, Includes: []string{}, Catalog: []string{},
		Inline: []document.Inline{{Kind: "xref", Owner: 0, Attributes: map[string]any{"refid": "later-section"}}}}
	var errs bytes.Buffer
	if code := reportParseFindings(&errs, d); code != 1 || !strings.Contains(errs.String(), "guide.adoc:6: unresolved inline cross-reference later-section") || !strings.Contains(errs.String(), "parse: 1 findings") {
		t.Fatalf("%d %q", code, errs.String())
	}
	d.Catalog = []string{"later-section"}
	errs.Reset()
	if code := reportParseFindings(&errs, d); code != 0 || errs.Len() != 0 {
		t.Fatalf("%d %q", code, errs.String())
	}
}
