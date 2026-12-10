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

// document --claims applies check's integrity rules without Docker (#32),
// while --registry keeps validating anchors only.
func TestDocumentClaimsUseCheckRules(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "doc.json")
	claims := filepath.Join(dir, "claims.json")
	writeFile := func(p, s string) {
		t.Helper()
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	writeFile(in, `{"schema_version":1,"format":"asciidoc","entry":"book/sample.adoc","nodes":[{"kind":"document"},{"kind":"section","id":"sec-alpha"},{"kind":"paragraph"},{"kind":"paragraph"}]}`)
	unverified := `[{"id":"alpha-claim","section":"sec-alpha","claim":"Alpha text exists.","evidence":"https://example.com/alpha","status":"verified"}]`
	cases := []struct {
		name, registry string
		args           []string
		code           int
		stderr         string
	}{
		{"untyped registry keeps anchor-only rules", unverified, []string{"--registry", claims}, 0, ""},
		{"typed claims reports the check rule", unverified, []string{"--claims", claims}, 1, "alpha-claim: verified claim needs version or evidence revision\n"},
		{"verified_against satisfies both paths", `[{"id":"alpha-claim","section":"sec-alpha","claim":"Alpha text exists.","evidence":"https://example.com/alpha","status":"verified","verified_against":"https://example.com/review@abc123"}]`, []string{"--claims", claims}, 0, ""},
		{"pending claims are not release-blocked here", `[{"id":"alpha-claim","section":"sec-alpha","claim":"Alpha text exists.","evidence":"https://example.com/alpha","status":"pending"}]`, []string{"--claims", claims}, 0, ""},
		{"typed claims check anchors with check's message", `[{"id":"alpha-claim","section":"sec-beta","claim":"c","evidence":"e","status":"pending"}]`, []string{"--claims", claims}, 1, "alpha-claim: unknown section anchor\n"},
		{"open findings pass, closed ones need a resolution", `[{"id":"f1","section":"sec-alpha","description":"d","severity":"must-fix","status":"open"},{"id":"f2","section":"sec-alpha","description":"d","severity":"note","status":"accepted"}]`, []string{"--findings", claims}, 1, "f2: closed finding needs resolution\n"},
		{"null registry is rejected", `null`, []string{"--claims", claims}, 1, "registry must contain a row array"},
	}
	for _, c := range cases {
		writeFile(claims, c.registry)
		var out, errs bytes.Buffer
		code := run(append([]string{"document", "--input", in}, c.args...), &out, &errs)
		if code != c.code || (c.stderr == "" && errs.Len() != 0) || !strings.Contains(errs.String(), c.stderr) {
			t.Fatalf("%s: exit %d stderr %q", c.name, code, errs.String())
		}
	}
	var out, errs bytes.Buffer
	if code := run([]string{"document", "--input", in, "--includes", "--claims", claims}, &out, &errs); code != 2 {
		t.Fatalf("--includes with --claims: %d", code)
	}
}

func TestPDFReviewUsage(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "review.json")
	for _, c := range []struct {
		body string
		args []string
		code int
	}{
		{"", []string{"pdf-review"}, 2},
		{"", []string{"pdf-review", "--help"}, 0},
		{`{"schema_version":1,"themes":[]}`, []string{"pdf-review", "--manifest", manifest}, 1},
		{`{"schema_version":1,"themes":[{"name":"light","pdf":"absent.pdf"}],"unknown":true}`, []string{"pdf-review", "--manifest", manifest}, 1},
		{`{"schema_version":1,"themes":[{"name":"light","pdf":"absent.pdf"}]}`, []string{"pdf-review", "--manifest", manifest, "--gate"}, 1},
	} {
		if c.body != "" {
			if err := os.WriteFile(manifest, []byte(c.body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		var out, errs bytes.Buffer
		if code := run(c.args, &out, &errs); code != c.code {
			t.Fatalf("%v %s: %d %s", c.args, c.body, code, errs.String())
		}
	}
}

func TestLintCommand(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "doc.json")
	body := `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"fixture","version":"1"},"includes":[],"inline":[],"anchors":[],"nodes":[
 {"kind":"document","path":"book.adoc","line":1},
 {"kind":"paragraph","path":"book.adoc","line":3,"parent":0,"attributes":{"prose_source":"First line.\nCompare ` + "`x <= y`" + ` and build--run."}},
 {"kind":"listing","path":"book.adoc","line":6,"parent":0,"attributes":{"source":"x <= y","title_source":"Listing ` + "`a->b`" + `"}},
 {"kind":"table_cell","path":"book.adoc","line":9,"parent":0,"attributes":{"prose_source":"a...b","style":"monospaced"}}]}`
	if err := os.WriteFile(in, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{"lint", "--document", in}, &out, &errs); code != 0 || !strings.Contains(errs.String(), "book.adoc:4:12: code arrow \"<=\"") || !strings.Contains(errs.String(), "lint: 3 findings (advisory)") {
		t.Fatalf("%d %s", code, errs.String())
	}
	out.Reset()
	errs.Reset()
	if code := run([]string{"lint", "--document", in, "--prose-dashes", "--gate"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "prose double-hyphen") || !strings.Contains(errs.String(), "lint: 4 findings (gated)") {
		t.Fatalf("%d %s", code, errs.String())
	}
	if code := run([]string{"lint"}, &out, &errs); code != 2 {
		t.Fatal(code)
	}
}
