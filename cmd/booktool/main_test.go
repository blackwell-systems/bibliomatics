package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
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
