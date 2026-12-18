package units

import (
	"strings"
	"testing"
)

const converted = `<!DOCTYPE html>
<html lang="en">
<head><title>T</title><link rel="stylesheet" href="layout.css"></head>
<body class="book">
<div id="header"><h1>T</h1><div id="toc"><ul><li><a href="#unit-0">U0</a></li><li><a href="#unit-1">U1</a></li></ul></div></div>
<div id="content">
<h1 id="_sector_1" class="sect0">Sector 1</h1>
<div class="sect1"><h2 id="unit-0">U0</h2><p>See <span class="pageref"><a href="#unit-1">next</a></span>.<a id="_footnoteref_1" href="#_footnotedef_1">1</a></p></div>
<h1 id="_sector_2" class="sect0">Sector 2</h1>
<div class="sect1"><h2 id="unit-1">U1</h2><p><span id="tbk-ix-unit-1-1"></span>See <a href="#unit-0">previous</a>.</p></div>
</div>
<div id="footnotes"><div class="footnote" id="_footnotedef_1"><a href="#_footnoteref_1">1</a>. Note.</div>
<div class="sect1 tbk-print-index"><h2 id="tbk-print-index">Index</h2><a class="tbk-index-page" href="#tbk-ix-unit-1-1"></a></div>
</div>
<div id="footer"></div>
</body>
</html>
`

func splitFixture(t *testing.T) []Document {
	t.Helper()
	c := &Config{Split: Split{By: "part", IsolateIndex: true}, RunningStrings: []RunningString{{Name: "instrument", From: "h2"}}}
	docs, err := SplitEdition(c, converted, "unit")
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestSplitEdition(t *testing.T) {
	docs := splitFixture(t)
	var kinds []string
	for _, d := range docs {
		kinds = append(kinds, d.Name+":"+d.Kind+":"+d.First)
	}
	if strings.Join(kinds, " ") != "unit-0.html:front:header unit-1.html:part:_sector_1 unit-2.html:part:_sector_2 unit-3.html:index:tbk-print-index" {
		t.Fatal(kinds)
	}
	// Cross-unit links name the other unit; same-unit links stay local.
	if !strings.Contains(docs[0].HTML, `href="unit-1.html#unit-0"`) || !strings.Contains(docs[1].HTML, `href="unit-2.html#unit-1"`) ||
		!strings.Contains(docs[3].HTML, `href="unit-2.html#tbk-ix-unit-1-1"`) {
		t.Fatal("cross-unit links not rewritten")
	}
	// Targets that only other units link to get a hidden link on their own
	// unit's end sentinel page, which assembly drops; the targets are untouched.
	hidden := `<a class="tbk-unit-target" href="#unit-1" aria-hidden="true" tabindex="-1"></a>`
	if !strings.Contains(docs[2].HTML, `<h2 id="unit-1">U1</h2>`) || !strings.Contains(docs[2].HTML, `<span id="tbk-ix-unit-1-1"></span>`) ||
		!strings.Contains(docs[2].HTML, `<div class="tbk-unit-end">`) || !strings.Contains(docs[2].HTML, hidden+"</div>\n"+closing) ||
		!docs[2].Target["tbk-ix-unit-1-1"] {
		t.Fatal(docs[2].HTML)
	}
	// Every unit but the last ends with the recto sentinel; the last has no
	// exposure page when nothing links into it.
	for i, d := range docs {
		ends := strings.HasSuffix(d.HTML, "</div>\n"+closing) && strings.Contains(d.HTML, `<div class="tbk-unit-end">`)
		if ends != (i < len(docs)-1) || !strings.Contains(d.HTML, unitStyle) || d.Trailer {
			t.Fatal(i, d.HTML[len(d.HTML)-80:])
		}
	}
	// The running string current at the second cut is carried to its part heading.
	if !strings.Contains(docs[2].HTML, `<h1 id="_sector_2" class="sect0" style="string-set: instrument &#39;U0&#39;">`) {
		t.Fatal(docs[2].HTML)
	}
	if strings.Contains(docs[1].HTML, "string-set") {
		t.Fatal("the first part has no earlier value to carry")
	}
}

func TestNumberPrinted(t *testing.T) {
	docs := splitFixture(t)
	refs := []Reference{{Kind: "span", Span: "pageref", Before: " (p. ", After: ")"}}
	pages := map[string]int{"unit-0": 3, "unit-1": 7, "tbk-ix-unit-1-1": 8}
	text, shown, err := NumberPrinted(docs[1].HTML, pages, refs)
	if err != nil {
		t.Fatal(err)
	}
	want := `<a href="unit-2.html#unit-1">next<span class="tbk-ref-after"> (p. <span class="tbk-ref-page">7</span>)</span></a>`
	if !strings.Contains(text, want) || len(shown) != 1 || shown["unit-1"] != 7 {
		t.Fatal(text, shown)
	}
	// Footnote and hidden links print nothing and are unchanged.
	if strings.Contains(text, `data-tbk-page`) {
		t.Fatal(text)
	}
	front, shown, err := NumberPrinted(docs[0].HTML, pages, refs)
	if err != nil || !strings.Contains(front, `<a data-tbk-page="7" href="unit-2.html#unit-1">`) || len(shown) != 2 {
		t.Fatal(front, shown, err)
	}
	index, _, err := NumberPrinted(docs[3].HTML, pages, refs)
	if err != nil || !strings.Contains(index, `<a class="tbk-index-page" data-tbk-page="8" href="unit-2.html#tbk-ix-unit-1-1"`) {
		t.Fatal(index, err)
	}
	probe, _, err := NumberPrinted(docs[0].HTML, nil, refs)
	if err != nil || strings.Count(probe, `data-tbk-page="8888"`) != 2 {
		t.Fatal(probe, err)
	}
	if _, _, err := NumberPrinted(docs[0].HTML, map[string]int{"unit-0": 3}, refs); err == nil {
		t.Fatal("accepted a missing page")
	}
}

func TestNumberPrintedMaterializesContentsAndIndex(t *testing.T) {
	docs := splitFixture(t)
	refs := []Reference{{Kind: "toc", Before: " "}, {Kind: "index"}}
	pages := map[string]int{"unit-0": 3, "unit-1": 7, "tbk-ix-unit-1-1": 8}
	front, shown, err := NumberPrinted(docs[0].HTML, pages, refs)
	if err != nil || len(shown) != 2 {
		t.Fatal(shown, err)
	}
	want := `<a href="unit-2.html#unit-1">U1<span class="tbk-ref-after"> <span class="tbk-ref-page">7</span></span></a>`
	if !strings.Contains(front, want) || strings.Contains(front, "data-tbk-page") {
		t.Fatal(front)
	}
	index, _, err := NumberPrinted(docs[3].HTML, pages, refs)
	want = `href="unit-2.html#tbk-ix-unit-1-1"><span class="tbk-ref-after"><span class="tbk-ref-page">8</span></span></a>`
	if err != nil || !strings.Contains(index, want) || strings.Contains(index, "data-tbk-page") {
		t.Fatal(index, err)
	}
}

func TestSplitRefusals(t *testing.T) {
	c := &Config{Split: Split{By: "part", IsolateIndex: true}}
	for _, html := range []string{
		strings.ReplaceAll(converted, `class="sect0"`, `class="other"`),
		strings.Replace(converted, `<div class="sect1 tbk-print-index">`, `<div class="sect1">`, 1),
		strings.Replace(converted, `href="#unit-0">previous`, `href="#gone">previous`, 1),
	} {
		if _, err := SplitEdition(c, html, "unit"); err == nil {
			t.Fatal("accepted")
		}
	}
}

// A contents entry for the isolated index's heading makes the heading a
// target of the last unit, which units render then probes before it
// resolves the front unit's page references.
func TestContentsLinkToIndexHeadingTargetsTheLastUnit(t *testing.T) {
	c := &Config{Split: Split{By: "part", IsolateIndex: true}, RunningStrings: []RunningString{{Name: "instrument", From: "h2"}}}
	plain, err := SplitEdition(c, converted, "unit")
	if err != nil {
		t.Fatal(err)
	}
	if last := plain[len(plain)-1]; len(last.Target) != 0 {
		t.Fatal("unexpected targets in the index", last.Target)
	}
	linked := strings.Replace(converted, `<li><a href="#unit-1">U1</a></li></ul>`, `<li><a href="#unit-1">U1</a></li><li><a href="#tbk-print-index">Index</a></li></ul>`, 1)
	docs, err := SplitEdition(c, linked, "unit")
	if err != nil {
		t.Fatal(err)
	}
	last := docs[len(docs)-1]
	if last.Kind != "index" || !last.Target["tbk-print-index"] || !strings.Contains(docs[0].HTML, `href="unit-3.html#tbk-print-index"`) {
		t.Fatal(last.Kind, last.Target, docs[0].HTML)
	}
	// The last unit gets a page of its own for the exposure link, dropped by
	// assembly; its heading is untouched.
	if !last.Trailer || !strings.Contains(last.HTML, `<div class="tbk-unit-end-page"><a class="tbk-unit-target" href="#tbk-print-index" aria-hidden="true" tabindex="-1"></a></div>`) ||
		!strings.Contains(last.HTML, `<h2 id="tbk-print-index">Index</h2>`) {
		t.Fatal(last.HTML)
	}
	text, shown, err := NumberPrinted(docs[0].HTML, map[string]int{"unit-0": 3, "unit-1": 5, "tbk-print-index": 9}, nil)
	if err != nil || shown["tbk-print-index"] != 9 || !strings.Contains(text, `data-tbk-page="9" href="unit-3.html#tbk-print-index"`) {
		t.Fatal(err, shown, text)
	}
}

// Declared page reference forms of any evaluable selector are marked in the
// edition, numbered with the global page in renderer-shaped markup, and make
// their unit page-printing; href selectors keep matching the original href.
func TestMarkedPageReferencesAndKeptHrefs(t *testing.T) {
	css := `.lookup .list li a::after { content: " p. " target-counter(attr(href url), page); color: gray; }
a.xref::after { content: " (" target-counter(attr(href url), page) ")"; }
#toc li:has(> a[href="#unit-1"]) { counter-increment: none; }
`
	rules, err := appearanceRules(css)
	if err != nil {
		t.Fatal(err)
	}
	sheets := []sheetRules{{href: "layout.css", rules: rules}}
	refs, overrides := references(&Config{}, sheets)
	var marked []Reference
	for _, r := range refs {
		if r.Kind == "marked" {
			marked = append(marked, r)
		}
	}
	if len(marked) != 2 || marked[0].Selector != ".lookup .list li a" || marked[0].Before != " p. " || marked[1].Selector != "a.xref" ||
		!strings.Contains(overrides, ".lookup .list li a::after { content: none; }") ||
		!strings.Contains(overrides, ".lookup .list li a > .tbk-ref-after {") {
		t.Fatal(refs, overrides)
	}
	edition := strings.Replace(converted, `<p>See <span class="pageref">`,
		`<div class="lookup"><ul class="list"><li><a href="#unit-1">U1</a></li><li><a href="#unit-0">here</a></li></ul></div><p>See <a class="xref" href="#unit-1">x</a> <span class="pageref">`, 1)
	if uses, err := usesHrefSelectors([]string{css}); !uses || err != nil {
		t.Fatal("href selector detection", err)
	}
	if uses, err := usesHrefSelectors([]string{"a[hreflang] { color: red; }"}); uses || err != nil {
		t.Fatal("hreflang taken for href", err)
	}
	prepared, err := PrepareEdition(edition, refs, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<li><a href="#unit-1" data-tbk-href="#unit-1" data-tbk-ref="`,
		`<a class="xref" href="#unit-1" data-tbk-href="#unit-1" data-tbk-ref="`, `<li><a href="#unit-0" data-tbk-href="#unit-0" data-tbk-ref="`} {
		if !strings.Contains(prepared, want) {
			t.Fatal(want, prepared)
		}
	}
	if strings.Count(prepared, "data-tbk-ref=") != 3 {
		t.Fatal(strings.Count(prepared, "data-tbk-ref="), prepared)
	}
	c := &Config{Split: Split{By: "part", IsolateIndex: true}, RunningStrings: []RunningString{{Name: "instrument", From: "h2"}}}
	docs, err := splitEdition(c, prepared, "unit", sheets)
	if err != nil {
		t.Fatal(err)
	}
	// The cross-unit link is rewritten; its kept href is not.
	if !strings.Contains(docs[1].HTML, `<li><a href="unit-2.html#unit-1" data-tbk-href="#unit-1" data-tbk-ref="`) {
		t.Fatal(docs[1].HTML)
	}
	text, shown, err := NumberPrinted(docs[1].HTML, map[string]int{"unit-0": 3, "unit-1": 7}, refs)
	if err != nil || shown["unit-1"] != 7 || shown["unit-0"] != 3 ||
		!strings.Contains(text, `U1<span class="tbk-ref-after"> p. <span class="tbk-ref-page">7</span></span></a>`) ||
		!strings.Contains(text, `here<span class="tbk-ref-after"> p. <span class="tbk-ref-page">3</span></span></a>`) ||
		!strings.Contains(text, `x<span class="tbk-ref-after"> (<span class="tbk-ref-page">7</span>)</span></a>`) {
		t.Fatal(err, shown, text)
	}
	if got, err := rewriteHrefSelectors(css); err != nil || !strings.Contains(got, `li:has(> a[data-tbk-href="#unit-1"])`) || strings.Contains(got, "[href") {
		t.Fatal(got, err)
	}
}

// The href rewrite walks CSS tokens: only attribute selectors on href in
// selector preludes change (any operator and flag, nested in :is(),
// :where(), :not() and :has(), inside @media and @supports); declarations,
// strings, comments and other at-rules are copied; a selector on href that
// the units engine cannot evaluate is refused.
func TestRewriteHrefSheet(t *testing.T) {
	css := `/* a [href] in a comment */
@import url("base.css");
a[href="#x"], a[ href ^= "#pre-" i ] { color: red; content: attr(href); }
li:has(> a[href$='-end' s]):not([href*="mid"]) > :is(a[href~=word], b[href|=en]):where([HREF]) { color: blue; }
#toc:has(a[href="#y"]) li:has(> a[href^="#x"]) { counter-increment: none; }
@media print { @supports (display: grid) { .x a[href]::after { content: " " target-counter(attr(href url), page); } } }
@page { @top-center { content: "[href]"; } }
@font-face { font-family: "F[href]"; src: url(f.woff2); }
a[title="see [href]"], a[hreflang], a[data-href] { color: green; }
.q::after { content: "a[href=1]"; }
`
	got, err := rewriteHrefSelectors(css)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`a[data-tbk-href="#x"], a[ data-tbk-href ^= "#pre-" i ] { color: red; content: attr(href); }`,
		`li:has(> a[data-tbk-href$='-end' s]):not([data-tbk-href*="mid"]) > :is(a[data-tbk-href~=word], b[data-tbk-href|=en]):where([data-tbk-href])`,
		`#toc:has(a[data-tbk-href="#y"]) li:has(> a[data-tbk-href^="#x"]) { counter-increment: none; }`,
		`.x a[data-tbk-href]::after { content: " " target-counter(attr(href url), page); }`,
		`@page { @top-center { content: "[href]"; } }`, `font-family: "F[href]"`, `/* a [href] in a comment */`,
		`a[title="see [href]"], a[hreflang], a[data-href] { color: green; }`, `content: "a[href=1]";`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in\n%s", want, got)
		}
	}
	// The rewritten selectors are evaluable and keep their meaning.
	doc := `<html><body><div id="toc"><ul><li><a href="u.html#y" data-tbk-href="#y">Y</a></li><li><a href="u.html#xa" data-tbk-href="#xa">X</a></li></ul></div></body></html>`
	sel, ok := parseSelector(`#toc:has(a[data-tbk-href="#y"]) li:has(> a[data-tbk-href^="#x"])`)
	if !ok {
		t.Fatal("unparsed")
	}
	matched := 0
	for _, sp := range spans(doc) {
		if sel.matches(sp.chain) {
			matched++
		}
	}
	if matched != 1 {
		t.Fatal(matched)
	}
	// Unevaluable (a dynamic pseudo-class, a namespace prefix) or broken.
	for _, bad := range []string{"a[href]:hover { color: red; }", "a[ns|href] { color: red; }", "a[*|href] { color: red; }",
		"a[href] { color: red;", `a[href="x] { }`} {
		if _, err := rewriteHrefSelectors(bad); err == nil {
			t.Fatal("rewrote", bad)
		}
	}
	// A sheet that never names href is not refused for syntax it does not use.
	if uses, err := usesHrefSelectors([]string{"p { color: red"}); uses || err != nil {
		t.Fatal(uses, err)
	}
}
