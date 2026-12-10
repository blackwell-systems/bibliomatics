package inlinesubs

import (
	"strings"
	"testing"
)

func summary(traps []Trap) string {
	out := []string{}
	for _, t := range traps {
		out = append(out, t.Context+":"+t.Construct+"@"+t.Text)
	}
	return strings.Join(out, " ")
}

// Each case's expectation was read from Asciidoctor 2.0.23 HTML for the same
// source (asciidoctor -s), rendered in the parser image.
func TestScanMatchesAsciidoctor(t *testing.T) {
	cases := []struct{ src, want string }{
		{"the `Widget`'s `Render` method runs.", "prose:unclosed-code@`'"},
		{"two `Reader`s here.", "prose:unclosed-code@`s"},
		{"say `Widget`\" now.", "prose:unclosed-code@`\""},
		{"`a&amp;b` and `<r>&amp;&x;</r>` and `&#169;` and `&#x41;` and `&lt;`.", "code:character-reference@&amp; code:character-reference@&amp; code:character-reference@&#169; code:character-reference@&#x41; code:character-reference@&lt;"},
		{"the pointer `/a~1b/m~0n`.", "code:subscript@~1b/m~"},
		{"the expression `x^2^ + y`.", "code:superscript@^2^"},
		{"call `f(args...)` here.", "code:ellipsis@..."},
		{"`<-ch` and `ch<-v` and `a->b` and `x <= y` and `a => b`.", "code:arrow@<- code:arrow@<- code:arrow@-> code:arrow@<= code:arrow@=>"},
		{"build--run, build -- run, and in code `build--run` and `go test --run` and `a -- b`.", "code:double-hyphen@-- code:double-hyphen@--"},
		{"`f(C)` and `g(R)` and `h(TM)`.", "code:mark-symbol@(C) code:mark-symbol@(R) code:mark-symbol@(TM)"},
		{"`it's` and `'a'` and `x'y`.", "code:apostrophe@t's code:apostrophe@x'y"},
		// Escaped forms render literally.
		{"`a\\->b` and `x \\<= y` and `f(args\\...)` and `/a\\~1b/m~0n` and `x\\^2^` and `a\\&amp;b` and `f\\(C)` and `it\\'s`.", ""},
		// Passthroughs are protected.
		{"`+a&amp;b+` and `+x <= y+` and +a->b+ and `pass:[x <= y]` and pass:[a->b] and ++a->b++ and +++a->b+++ and $$a->b$$.", ""},
		{"``x <= y`` and ``a->b``.", "code:arrow@<= code:arrow@->"},
		// One finding per rendered replacement, in Asciidoctor's order.
		{"`<--` and `-->` and `....` and `<=>` and `a<-->b`.", "code:arrow@<- code:arrow@-> code:ellipsis@... code:arrow@=> code:arrow@<- code:arrow@->"},
		{"role: [.lang]`x <= y` here.", "code:arrow@<="},
		// Quote markup inside code, including bold that pairs across spans.
		{"A `__init__` B `**kwargs**` C `*p*` D `_x_` E `a_b_c` F `#x#` G `##x##` H `*T` I `a*b` J `x * y * z` K `_test.go` L `p.__dict__` M `a**b` N `{name}` O `*p, *q` P `x^y` Q `a~b` R `~/.config` S `a^b^c` T `&` U `&amp` V `a\\b`",
			"code:emphasis@__init__ code:strong@**kwargs** code:strong@*p* code:emphasis@_x_ code:mark@#x# code:mark@##x## code:strong@*T` I `a*b` J `x * y * z` K `_test.go` L `p.__dict__` M `a* code:emphasis@__dict__ code:superscript@^b^"},
		// Prose markup and prose replacements are intentional formatting.
		{"Use *bold*, _italic_, x^2^, and an arrow -> in prose... it's fine.", ""},
	}
	for _, c := range cases {
		if got := summary(Scan(c.src, false, Options{})); got != c.want {
			t.Errorf("%q\n got: %s\nwant: %s", c.src, got, c.want)
		}
	}
}

func TestProseDashesAndMonospacedCells(t *testing.T) {
	src := "build--run, build -- run, and in code `build--run` and `go test --run`.\n-- at line start, escaped \\-- and a\\--b."
	if got := summary(Scan(src, false, Options{ProseDashes: true})); got != "prose:double-hyphen@-- prose:double-hyphen@-- code:double-hyphen@-- prose:double-hyphen@--" {
		t.Fatal(got)
	}
	if got := summary(Scan("x <= y in m cell", true, Options{})); got != "code:arrow@<=" {
		t.Fatal(got)
	}
	traps := Scan("line one\nthen `a->b`", false, Options{})
	if len(traps) != 1 || traps[0].Offset != strings.Index("line one\nthen `a->b`", "->") {
		t.Fatal(traps)
	}
}
