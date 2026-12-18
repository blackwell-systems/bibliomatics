package units

import "testing"

const selectorDoc = `<html><body class="book"><div id="content">
<div class="sect1"><h2 id="preface">About</h2><div class="sectionbody"><p>Read first.</p></div></div>
<h1 id="_sector_1" class="sect0">Sector 1</h1>
<div class="sect1"><h2 id="unit-0" data-kind="Chapter one">1. Instrument</h2><div class="sectionbody"><p>Body.</p><p lang="en-US">More.</p></div></div>
<div class="sect1"><h2 id="appx-a">Appendix A</h2><div class="sectionbody"><p>Text.</p></div></div>
</div></body></html>`

// subjects returns the ids (or tag names) of the elements the selector matches.
func subjects(t *testing.T, sel string) []string {
	t.Helper()
	s, ok := parseSelector(sel)
	if !ok {
		t.Fatalf("unsupported %q", sel)
	}
	var out []string
	for _, sp := range spans(selectorDoc) {
		if s.matches(sp.chain) {
			e := sp.chain[len(sp.chain)-1]
			name := e.id
			if name == "" {
				name = e.tag
			}
			out = append(out, name)
		}
	}
	return out
}

func TestSelectorSubset(t *testing.T) {
	for sel, want := range map[string]string{
		`.sect1:has(> h2[id^="appx-"])`:         "div",
		`.sect1:has(> h2[id^=appx-]) h2`:        "appx-a",
		`.sect1:has(> h2#preface) > h2`:         "preface",
		`.sect1:has(h2#preface)`:                "div",
		`.sect1:has(> p)`:                       "",
		`.sect1:has(p) > h2`:                    "preface unit-0 appx-a",
		`h2[id$="-0"]`:                          "unit-0",
		`h2[id*=ppx]`:                           "appx-a",
		`h2[data-kind~=one]`:                    "unit-0",
		`h2[data-kind="chapter ONE" i]`:         "unit-0",
		`h2[data-kind="chapter ONE"]`:           "",
		`p[lang|=en]`:                           "p",
		`h2[id]:not([id^=appx-]):not(#preface)`: "unit-0",
		`:is(#preface, #appx-a)`:                "preface appx-a",
		`h1.sect0 + .sect1 > h2`:                "unit-0",
		`h1.sect0 ~ .sect1 > h2`:                "unit-0 appx-a",
		`#content > :first-child > h2`:          "preface",
		`#content > .sect1:last-child h2`:       "appx-a",
		`#content > :nth-child(2n+1) > h2`:      "preface unit-0",
		`.sectionbody > p:only-child`:           "p p",
		`:root > body`:                          "body",
		`.sect1:has(+ h1.sect0) > h2`:           "preface",
		`.sect1:has(~ .sect1 > #appx-a) > h2`:   "preface unit-0",
	} {
		got := ""
		for i, s := range subjects(t, sel) {
			if i > 0 {
				got += " "
			}
			got += s
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", sel, got, want)
		}
	}
	for sel, want := range map[string][3]int{
		`.sect1:has(> h2#preface)`:   {1, 1, 1},
		`.sect1:where(#content > *)`: {0, 1, 0},
		`h2[id^="appx-"]::before`:    {0, 1, 1},
		`:not(.a, #b)`:               {1, 0, 0},
	} {
		s, ok := parseSelector(sel)
		if !ok || s.specificity != want {
			t.Errorf("%s: specificity %v, want %v", sel, s.specificity, want)
		}
	}
}
