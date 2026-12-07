package indexing

import (
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	doc, err := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"x","nodes":[{"kind":"section","id":"a"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	term, def, draft, excluded := "Byte", "Eight bits.", "drafted", "excluded"
	idx := Build(doc, map[string]Concept{"x": {&term, &def, "a"}}, []Subject{{"Strings", []string{"a", "a"}}}, []Coverage{{Kind: "package", ID: "strings", Section: "a", Status: &draft}, {Kind: "function", ID: "strings.Cut", Section: "a", Status: &draft}, {Kind: "function", ID: "excluded", Status: &excluded}})
	if len(idx.Errors) != 0 || len(idx.Subjects) != 1 || len(idx.Subjects[0].Anchors) != 1 || len(idx.Packages) != 1 || len(idx.APIs) != 1 {
		t.Fatal(idx)
	}
	adoc, e := idx.AsciiDoc()
	if e != nil || !strings.Contains(adoc, "<<a>>") {
		t.Fatal(adoc, e)
	}
	bad := Build(doc, nil, []Subject{{"Bad", []string{"missing"}}}, nil)
	if len(bad.Errors) == 0 {
		t.Fatal("accepted unknown anchor")
	}
	if _, e := bad.AsciiDoc(); e == nil {
		t.Fatal("rendered invalid index")
	}
}
func TestLiteral(t *testing.T) {
	for _, bad := range []string{"a\nb", "a\rb"} {
		if _, e := literal(bad); e == nil {
			t.Fatal("accepted line break", bad)
		}
	}
	// Plus signs are ordinary in technical text (#19) and are encoded.
	for text, want := range map[string]string{"Code point U+0041.": "pass:q[Code point U&#43;0041.]", "C++ interop": "pass:q[C&#43;&#43; interop]", "a+b [c]": "pass:q[a&#43;b &#91;c&#93;]"} {
		if got, e := literal(text); e != nil || got != want {
			t.Fatalf("%q: got %q, %v", text, got, e)
		}
	}
	x, e := literal("<x>[y]")
	if e != nil || strings.Contains(x, "<x>") || !strings.Contains(x, "&#91;") {
		t.Fatal(x, e)
	}
}
