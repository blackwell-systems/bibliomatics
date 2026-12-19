package units

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
)

// Shaped like Asciidoctor output with the bundled print index and
// section-local occurrence anchors.
const book = `<!DOCTYPE html>
<html lang="en">
<head><title>T</title><link rel="stylesheet" href="./layout.css"></head>
<body class="book">
<div id="header"><h1>T</h1><div id="toc"><ul><li><a href="#unit-0">U0</a></li><li><a href="#unit-1">U1</a></li></ul></div></div>
<div id="content">
<h1 id="_part_one" class="sect0">Part one</h1>
<div class="sect1"><h2 id="unit-0">U0</h2><div class="paragraph"><p><span id="tbk-ix-unit-0-1" class="tbk-index-anchor"></span>See <a href="#unit-1">next</a>.</p></div></div>
<h1 id="_part_two" class="sect0">Part two</h1>
<div class="sect1"><h2 id="unit-1">U1</h2><div class="imageblock"><img src="a.svg" alt="A"></div></div>
</div>
<div id="footnotes"><div class="sect1 tbk-print-index"><h2 id="tbk-print-index">Index</h2>
<div class="tbk-index-entry"><span class="tbk-index-term">Sensor</span> <a class="tbk-index-page" href="#tbk-ix-unit-0-1"></a></div></div></div>
</body>
</html>
`

const layout = `@page {
  size: A5;
  margin: 16mm;
  @bottom-center { content: counter(page); font: 9pt sans-serif; }
  @top-center { content: string(instrument); }
}
@page :blank { @top-center { content: none; } }
.tbk-print-index { break-before: page; }
.tbk-index-page::after { content: attr(data-ref); content: target-counter(attr(href url), page); }
#toc a::after { content: " " target-counter(attr(href url), page); }
.sect1, #content > h1 { break-before: right; }
.sect1 { counter-reset: station; }
h2 { string-set: instrument content(text); }
.station::before { content: "Observation " counter(station); }
@media screen { h1 { break-before: auto; } }
`

const config = `{"schema_version": 1, "entry": "book.html", "split": {"by": "part", "isolate_index": true},
  "running_strings": [{"name": "instrument", "from": "h2"}], "local_counters": ["station"]%s}`

func run(t *testing.T, html, css, extra string) *Report {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"book.html": html, "layout.css": css, "units.json": strings.Replace(config, "%s", extra, 1)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := ReadConfig(filepath.Join(dir, "units.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(c)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// renderSection names the port, which fixes the destination name prefix.
const renderSection = `, "render": {"viewer_lib": "v", "browser": "b", "output": "o.pdf", "cache": "c", "port": 14571}`

func TestContractPasses(t *testing.T) {
	r := run(t, book, layout, "")
	if !r.Passed {
		t.Fatal(r.Refusals)
	}
	// Destination names within the limit: a 43-byte anchor fits after the
	// 84-byte prefix of book.html on port 14571.
	fits := strings.ReplaceAll(book, "tbk-ix-unit-0-1", "tbk-ix-_calibration_of_the_long_range_pre-1")
	if r := run(t, fits, layout, renderSection); !r.Passed {
		t.Fatal(r.Refusals)
	}
	over := strings.ReplaceAll(book, "tbk-ix-unit-0-1", "tbk-ix-_calibration_of_the_long_range_pres-1")
	if r := run(t, over, layout, renderSection); r.Passed || !strings.Contains(r.Refusals[0].Detail, "84 bytes of prefix, 43 left") {
		t.Fatal("a 44-byte anchor after an 84-byte prefix passed", r.Refusals)
	}
	var kinds []string
	for _, u := range r.Units {
		kinds = append(kinds, u.Kind+":"+u.FirstAnchor)
	}
	if strings.Join(kinds, " ") != "front: part:_part_one part:_part_two index:" {
		t.Fatal(kinds)
	}
}

func TestContractRefusals(t *testing.T) {
	for _, tt := range []struct {
		name, rule string
		html       func(string) string
		css        func(string) string
		extra      string
	}{
		{"part not recto", "boundaries", nil, func(s string) string { return s + "#content > h1 { break-before: page; }\n" }, ""},
		{"recto lost to a more specific rule", "boundaries", nil, func(s string) string { return s + "div#content > h1.sect0 { break-before: page; }\n" }, ""},
		{"index not recto", "boundaries", nil, func(s string) string { return s + ".sect1.tbk-print-index { break-before: left; }\n" }, ""},
		{"unevaluated selector", "boundaries", nil, func(s string) string { return s + "h1:hover { break-before: page; }\n" }, ""},
		{"no parts", "boundaries", func(s string) string { return strings.ReplaceAll(s, `class="sect0"`, `class="title"`) }, nil, ""},
		{"first page rule", "folios", nil, func(s string) string { return s + "@page :first { margin-top: 30mm; }\n" }, ""},
		{"blank folio replaced", "folios", nil, func(s string) string { return s + "@page :blank { @bottom-center { content: \"-\"; } }\n" }, ""},
		{"nth page folio suppressed", "folios", nil, func(s string) string { return s + "@page :nth(3) { @bottom-center { content: none; } }\n" }, ""},
		{"label reset", "folios", nil, func(s string) string { return s + ".sect0 { counter-reset: page 1; }\n" }, ""},
		{"roman folio", "folios", nil, func(s string) string {
			return strings.Replace(s, "content: counter(page);", "content: counter(page, lower-roman);", 1)
		}, ""},
		{"no folio", "folios", nil, func(s string) string { return strings.Replace(s, "content: counter(page);", "content: none;", 1) }, ""},
		{"undeclared page reference", "page-references", nil, func(s string) string {
			return s + `.pageref a::after { content: " (p. " target-counter(attr(href url), page) ")"; }` + "\n"
		}, ""},
		{"target text", "page-references", nil, func(s string) string {
			return s + `#toc a::before { content: target-text(attr(href url)); }` + "\n"
		}, ""},
		{"undeclared string", "running-strings", nil, func(s string) string {
			return s + "@page { @top-left { content: string(chapter); } }\n"
		}, ""},
		{"undeclared counter", "generated-content", nil, func(s string) string {
			return s + `.figure::before { content: "Figure " counter(figure); }` + "\n"
		}, ""},
		{"margin counter", "generated-content", nil, func(s string) string {
			return s + "@page { @top-right { content: counter(chapter); } }\n"
		}, ""},
		{"document-wide index anchors", "index-anchors", func(s string) string {
			return strings.ReplaceAll(s, "tbk-ix-unit-0-1", "tbk-index-occurrence-1")
		}, nil, ""},
		{"missing link target", "link-targets", func(s string) string { return strings.Replace(s, `href="#unit-1">next`, `href="#gone">next`, 1) }, nil, ""},
		{"void link target", "link-targets", func(s string) string {
			return strings.Replace(strings.Replace(s, `<img src="a.svg"`, `<img id="pic" src="a.svg"`, 1), `href="#unit-1">next`, `href="#pic">next`, 1)
		}, nil, ""},
		{"destination name over the PDF limit", "link-targets", func(s string) string {
			return strings.ReplaceAll(s, "tbk-ix-unit-0-1", "tbk-ix-_calibration_of_the_long_range_pressure_sensor_array-1")
		}, nil, renderSection},
		{"style element", "stylesheet", func(s string) string { return strings.Replace(s, "</head>", "<style>p{}</style></head>", 1) }, nil, ""},
		{"content after the document", "document-end", func(s string) string {
			return s + `<div class="sect1 extra"><h2 id="late">Late</h2></div>` + "\n"
		}, nil, ""},
		{"content between body and html ends", "document-end", func(s string) string {
			return strings.Replace(s, "</body>\n</html>", "</body>\n<p>stray</p>\n</html>", 1)
		}, nil, ""},
		{"no body end", "document-end", func(s string) string { return strings.Replace(s, "</body>", "", 1) }, nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			html, css := book, layout
			if tt.html != nil {
				html = tt.html(html)
			}
			if tt.css != nil {
				css = tt.css(css)
			}
			r := run(t, html, css, tt.extra)
			if r.Passed {
				t.Fatal("passed")
			}
			for _, f := range r.Refusals {
				if f.Rule == tt.rule {
					return
				}
			}
			t.Fatal(r.Refusals)
		})
	}
}

// The end tags are found in the original bytes: runes whose lower case has
// another byte length (U+0130, the Kelvin sign) and upper-case tags do not
// shift them.
func TestTrailingContentOffsets(t *testing.T) {
	for _, html := range []string{
		"<html><body><p>İ</p></body></html>",
		"<html><body><p>\u212a\u212aİ</p></body></html>\n",
		"<HTML><BODY><P>İ</P></BODY></HTML>",
		"<html><body><p>\u212a</p></BODY>\n<!-- c -->\n</Html>",
	} {
		if msg := trailingContent(html); msg != "" {
			t.Errorf("%q refused: %s", html, msg)
		}
	}
	for _, html := range []string{
		"<html><body><p>İ</p></body></html><p>late</p>",
		"<HTML><BODY><P>\u212a</P></BODY><DIV>stray</DIV></HTML>",
	} {
		if msg := trailingContent(html); msg == "" {
			t.Errorf("%q accepted", html)
		}
	}
	if r := run(t, strings.Replace(book, "Part one", "Part İ\u212a one", 1), layout, ""); !r.Passed {
		t.Fatal(r.Refusals)
	}
}

// Whitespace and comments after the document end are allowed.
func TestContractDocumentEndAllowsComments(t *testing.T) {
	if r := run(t, book+"<!-- generated -->\n\n", layout, ""); !r.Passed {
		t.Fatal(r.Refusals)
	}
}

func TestContractDeclaredFormsPass(t *testing.T) {
	css := layout + `.pageref a::after { content: " (p. " target-counter(attr(href url), page) ")"; }` + "\n" +
		"h1.sect0 { break-before: page; }\n#content > h1.sect0 { break-before: right !important; }\n"
	r := run(t, book, css, `, "page_references": [".pageref a::after"]`)
	if !r.Passed {
		t.Fatal(r.Refusals)
	}
}

func TestContractIndexPageBreakPasses(t *testing.T) {
	if r := run(t, book, layout+".sect1.tbk-print-index { break-before: page; }\n", ""); !r.Passed {
		t.Fatal(r.Refusals)
	}
	if r := run(t, book, layout+"#content > h1.sect0 { break-before: page !important; }\n", ""); r.Passed {
		t.Fatal("accepted a part heading with a page break")
	}
}

func TestContractSuppressedFoliosPass(t *testing.T) {
	css := layout + "@page :blank { @bottom-center { content: none; } }\n" +
		"h1.sect0 { page: opener; }\n@page opener { @bottom-center { content: none; } @top-center { content: none; } }\n"
	if r := run(t, book, css, ""); !r.Passed {
		t.Fatal(r.Refusals)
	}
}

func TestContractFirstPageSuppressionPasses(t *testing.T) {
	css := layout + "@page :right { @top-left { content: \"Field notes\"; } }\n" +
		"@page :first { @top-left { content: none; } @top-right { content: none; } }\n"
	if r := run(t, book, css, ""); !r.Passed {
		t.Fatal(r.Refusals)
	}
	for _, bad := range []string{"@page :first { @top-left { content: \"x\"; } }\n", "@page cover:first { @top-left { content: none; } }\n"} {
		if r := run(t, book, layout+bad, ""); r.Passed {
			t.Fatalf("accepted %q", bad)
		}
	}
	sheets := []sheetRules{{href: "a.css", rules: mustRules(t, css)}}
	got := restoreCSS(firstRestore(sheets))
	want := "@page :first { @top-left { content: \"Field notes\"; } @top-right { content: none; } }\n"
	if got != want {
		t.Fatalf("%q\n%q", got, want)
	}
}

func mustRules(t *testing.T, css string) []appearance.Rule {
	t.Helper()
	rules, err := appearance.ParseCSS(css)
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestReadConfigRefusals(t *testing.T) {
	dir := t.TempDir()
	for _, text := range []string{
		`{"schema_version": 2, "entry": "b.html", "split": {"by": "part"}}`,
		`{"schema_version": 1, "split": {"by": "part"}}`,
		`{"schema_version": 1, "entry": "b.html", "split": {"by": "chapter"}}`,
		`{"schema_version": 1, "entry": "b.html", "split": {"by": "part"}, "local_counters": ["page"]}`,
		`{"schema_version": 1, "entry": "b.html", "split": {"by": "part"}, "unknown": true}`,
	} {
		name := filepath.Join(dir, "c.json")
		if err := os.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(name); err == nil {
			t.Fatal("accepted", text)
		}
	}
}

func TestSelectors(t *testing.T) {
	chain := []element{{tag: "html"}, {tag: "body", classes: []string{"book"}}, {tag: "div", id: "content"},
		{tag: "h1", id: "p1", classes: []string{"sect0"}}}
	for s, want := range map[string]bool{
		"h1": true, ".sect0": true, "#content > h1": true, "body h1.sect0": true, "body > h1": false,
		"div#content h1#p1": true, "* > .sect0": true, ".sect1": false, "#toc h1": false,
	} {
		sel, ok := parseSelector(s)
		if !ok || sel.matches(chain) != want {
			t.Fatal(s, ok, want)
		}
	}
	for _, s := range []string{"h1:hover", "h1::first-line", "h1:nth-of-type(1)", "a[href=x", "> h1", "h1 >", "h1 + ", ":has(> h2)::after x",
		"h1:not(p::before)", "a[href|]", "h\\31"} {
		if _, ok := parseSelector(s); ok {
			t.Fatal("parsed unsupported selector", s)
		}
	}
	sel, _ := parseSelector("#content > h1.sect0::after")
	if sel.pseudo != "::after" || sel.specificity != [3]int{1, 1, 1} {
		t.Fatal(sel)
	}
}

func TestRenderHelpers(t *testing.T) {
	css := layout + `.pageref a::after { content: " (p. " target-counter(attr(href url), page) ")"; }` + "\n"
	rules, err := appearanceRules(css)
	if err != nil {
		t.Fatal(err)
	}
	sheets := []sheetRules{{href: "layout.css", rules: rules}}
	refs, overrides := references(&Config{}, sheets)
	// Every page reference form is materialized in the renderer's shape.
	want := map[string]Reference{"span": {Kind: "span", Span: "pageref", Before: " (p. ", After: ")"},
		"toc": {Kind: "toc", Before: " "}, "index": {Kind: "index"}}
	if len(refs) != 3 {
		t.Fatal(refs)
	}
	for _, r := range refs {
		w := want[r.Kind]
		if r.Kind != w.Kind || r.Span != w.Span || r.Before != w.Before || r.After != w.After || r.Selector != "" {
			t.Fatal(refs)
		}
	}
	for _, want := range []string{".pageref a::after { content: none; }", "#toc a::after { content: none; }",
		".tbk-index-page::after { content: none; }"} {
		if !strings.Contains(overrides, want) {
			t.Fatal(overrides)
		}
	}
	if folioBox(sheets) != "bottom-center" {
		t.Fatal(folioBox(sheets))
	}
	style := sheetStyle("bottom-center")
	if strings.Contains(style, "@bottom-center") || !strings.Contains(style, "@top-center { content: none; }") {
		t.Fatal(style)
	}
	if sheetSize(1) != 64 || sheetSize(515) != 1024 || sheetSize(2021) != 2048 {
		t.Fatal("sheet sizes")
	}
}

func TestVerifyRefusesAMissingRender(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "units.json")
	if err := os.WriteFile(name, []byte(`{"schema_version": 1, "entry": "book.html", "split": {"by": "part"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := ReadConfig(name)
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "m.json")
	if err := os.WriteFile(manifest, []byte(`{"schema_version": 1, "passed": false, "gates": {}}`), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Verify(c, manifest)
	if err != nil || r.Passed || len(r.Findings) < 2 {
		t.Fatal(r, err)
	}
}
