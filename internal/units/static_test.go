package units

import (
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
)

const staticBook = `<!DOCTYPE html>
<html lang="en">
<head><title>T</title><link rel="stylesheet" href="layout.css"></head>
<body class="book">
<div id="header"><h1>T</h1><div id="toc"><div id="toctitle">Contents</div><ul><li><a href="#c1">C1</a></li></ul></div></div>
<div id="content">
<h1 id="_part_1" class="sect0">Part 1</h1>
<div class="sect1"><h2 id="c1">Gauge  &amp; dial</h2><p>One.</p></div>
<div class="sect1"><h2 id="c2">Second</h2><p>Two.</p></div>
<h1 id="_part_2" class="sect0">Part 2</h1>
<div class="sect1"><h2 id="c3">Third</h2><p>Three.</p></div>
<div class="sect1 appendix"><h2 id="a1">Tables</h2><p>Four.</p></div>
<div class="sect1 hidden"><h2 id="a2">Hidden</h2></div>
<h1 id="_part_3" class="sect0">Part 3</h1>
<div class="sect1"><h2 id="c4">Fourth</h2><p>Five.</p></div>
</div>
</body>
</html>
`

const staticCSS = `body { counter-reset: chapter appendix 0 figure; }
h2 { string-set: none; }
.sect1 > h2 { string-set: instrument content(text); counter-increment: chapter; }
.appendix > h2 { counter-increment: appendix; }
.sect1 > h2::before { content: counter(chapter) ". "; }
h1.sect0 { string-set: section content(text), instrument ""; }
#toctitle { string-set: instrument "Contents"; }
.hidden { display: none; }
`

func staticConfig() *Config {
	return &Config{Split: Split{By: "part"}, BookCounters: []string{"chapter", "appendix"},
		RunningStrings: []RunningString{{Name: "instrument", Setters: []string{".sect1 > h2", "h1.sect0", "#toctitle"}},
			{Name: "section", Setters: []string{"h1.sect0"}}}}
}

func TestStaticStateAtBoundaries(t *testing.T) {
	rules, err := appearance.ParseCSS(staticCSS)
	if err != nil {
		t.Fatal(err)
	}
	idx := newCascade([]sheetRules{{href: "layout.css", rules: rules}}, nil, nil)
	cuts := []int{strings.Index(staticBook, `<h1 id="_part_1"`), strings.Index(staticBook, `<h1 id="_part_2"`), strings.Index(staticBook, `<h1 id="_part_3"`)}
	states, err := staticState(staticConfig(), staticBook, idx, cuts)
	if err != nil {
		t.Fatal(err)
	}
	// Part 1 follows the contents title; part 2 follows "Gauge & dial" and
	// "Second" (chapter 2); part 3 follows an appendix, whose heading
	// increments only the appendix counter (the later rule of equal
	// specificity wins), and a hidden section that increments nothing.
	for i, want := range []struct {
		instrument, section string
		chapter, appendix   int
	}{{"Contents", "", 0, 0}, {"Second", "Part 1", 2, 0}, {"Tables", "Part 2", 3, 1}} {
		st := states[i]
		if st.strings["instrument"] != want.instrument || st.strings["section"] != want.section ||
			st.counters["chapter"] != want.chapter || st.counters["appendix"] != want.appendix {
			t.Errorf("cut %d: %+v", i, st)
		}
		if !st.selfSet["instrument"] || !st.selfSet["section"] {
			t.Errorf("cut %d: the part heading sets both strings itself: %v", i, st.selfSet)
		}
	}
	if got := carriedStrings(staticConfig(), states[1]); got != "" {
		t.Fatalf("carried %q onto a heading that sets every string", got)
	}
	if got, _ := carriedCounters(staticConfig(), states[2]); got != "figure 0 chapter 3 appendix 1" {
		t.Fatalf("counters %q", got)
	}
}

func TestSplitCarriesCountersAndStrings(t *testing.T) {
	css := strings.Replace(staticCSS, "h1.sect0 { string-set: section content(text), instrument \"\"; }\n", "h1.sect0 { string-set: section content(text); }\n", 1)
	rules, err := appearance.ParseCSS(css)
	if err != nil {
		t.Fatal(err)
	}
	c := staticConfig()
	c.RunningStrings[0].Setters = []string{".sect1 > h2", "#toctitle"}
	docs, err := splitEdition(c, staticBook, "u", []sheetRules{{href: "layout.css", rules: rules}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(docs[2].HTML, `<h1 id="_part_2" class="sect0" style="string-set: instrument &#39;Second&#39;, section content(text)">`) {
		t.Fatal(docs[2].HTML)
	}
	if !strings.Contains(docs[3].HTML, `<body class="book" style="counter-reset: figure 0 chapter 3 appendix 1">`) {
		t.Fatal(docs[3].HTML)
	}
	if strings.Contains(docs[0].HTML, "counter-reset: ") || strings.Contains(docs[0].HTML, "string-set: ") {
		t.Fatal("the first unit starts the edition and carries nothing")
	}
}

func TestParseStringSetAndCounters(t *testing.T) {
	parts, names, err := parseStringSet(`a content(text) " (" content() ")", b 'it\'s'`)
	if err != nil || len(names) != 2 || len(parts["a"]) != 4 || !parts["a"][0].text || parts["a"][1].literal != " (" || parts["b"][0].literal != "it's" {
		t.Fatal(parts, names, err)
	}
	for _, bad := range []string{"a content(before)", "a attr(title)", "a"} {
		if _, _, err := parseStringSet(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	ops, err := parseCounters("chapter appendix 3 figure -1", 1)
	if err != nil || len(ops) != 3 || ops[0].value != 1 || ops[1].value != 3 || ops[2].value != -1 {
		t.Fatal(ops, err)
	}
}

func TestMirrorAfterKeepsEveryAfterRuleInOrder(t *testing.T) {
	css := `#toc a::after { content: " " target-counter(attr(href url), page); letter-spacing: 0.05em; }
.note::before { color: blue; }
@media print { #toc li a::after, .x:after { letter-spacing: 0.2em !important; color: #a33; } }
`
	rules, err := appearance.ParseCSS(css)
	if err != nil {
		t.Fatal(err)
	}
	got := mirrorAfter([]sheetRules{{href: "a.css", rules: rules}})
	want := "#toc a > .tbk-ref-after { letter-spacing: 0.05em; }\n" +
		"@media print { #toc li a > .tbk-ref-after, .x > .tbk-ref-after { letter-spacing: 0.2em !important; color: #a33; } }\n"
	if got != want {
		t.Fatalf("%q\n%q", got, want)
	}
}
