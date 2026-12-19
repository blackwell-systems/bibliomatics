package units

import (
	"reflect"
	"strings"
	"testing"
)

func TestCSSReferences(t *testing.T) {
	css := `@charset "utf-8";
@import "base.css" screen;
@import url('print.css') print;
/* url(commented.png) and @import "commented.css"; */
@font-face { font-family: Body; src: local("Body"), url("fonts/body.woff2") format("woff2"), url(fonts/body.woff) format("woff"); }
.hero { background: URL( 'img/hero.png' ) no-repeat, linear-gradient(#fff, #000); }
.logo { background-image: image-set("img/logo.png" 1x, url(img/logo@2x.png) 2x); }
.old { background-image: -webkit-image-set("img/old.png" 1x); }
.mask { clip-path: url(#clip); filter: url(filters.svg#blur); }
.inline { background: url(data:image/png;base64,AAAA); }
p::before { content: "url(not-a-resource.png)"; }
.notaset { content: "plain.png"; }
.myurl { --x: myurl(x.png); }
`
	refs, imports, err := cssReferences(css)
	if err != nil {
		t.Fatal(err)
	}
	wantRefs := []string{"fonts/body.woff2", "fonts/body.woff", "img/hero.png", "img/logo.png", "img/logo@2x.png", "img/old.png",
		"#clip", "filters.svg#blur", "data:image/png;base64,AAAA"}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Fatalf("refs\n got %q\nwant %q", refs, wantRefs)
	}
	if want := []string{"base.css", "print.css"}; !reflect.DeepEqual(imports, want) {
		t.Fatalf("imports %q, want %q", imports, want)
	}
	for _, bad := range []string{`a { background: url("x\".png"); }`, `a { background: url(x\(.png); }`,
		`@import "a\62 .css";`, `a { background: url("x.png" }`, `/* open`} {
		if _, _, err := cssReferences(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func (f *earlyFixture) key() (string, *keyInputs) {
	f.t.Helper()
	c, rc := f.config()
	src, err := loadEditionSource(c)
	if err != nil {
		f.t.Fatal(err)
	}
	k, err := readKeyInputs(c, rc, src)
	if err != nil {
		f.t.Fatal(err)
	}
	ek, err := computeEditionKey(c, rc, src, k)
	if err != nil {
		f.t.Fatal(err)
	}
	return ek.key, k
}

func TestSheetResourcesKeyTheEdition(t *testing.T) {
	sheet := "@page { size: A5; }\n@import \"parts/extra.css\";\n" +
		"@font-face { font-family: Body; src: url(fonts/body.woff2) format(\"woff2\"); }\n" +
		"html { color: #111111; font-family: Body; }\n.hero { background-image: url(img/hero.png); }\n"
	setup := func(t *testing.T) *earlyFixture {
		f := newEarlyFixture(t, false)
		f.write("style.css", sheet)
		f.write("fonts/body.woff2", "font 1")
		f.write("img/hero.png", "image 1")
		f.write("parts/extra.css", "h1 { background: url(../img/rule.png); }\n")
		f.write("img/rule.png", "rule 1")
		return f
	}
	f := setup(t)
	key, k := f.key()
	if want := []string{"fonts/body.woff2", "img/hero.png", "img/rule.png", "parts/extra.css"}; !reflect.DeepEqual(k.sheetRes.optional, want) {
		t.Fatalf("optional inputs %q, want %q", k.sheetRes.optional, want)
	}
	if again, _ := f.key(); again != key {
		t.Fatal("the key of an unchanged edition differs")
	}
	for _, ch := range []struct{ name, rel, text string }{
		{"font only", "fonts/body.woff2", "font 2"},
		{"background image only", "img/hero.png", "image 2"},
		{"imported sheet", "parts/extra.css", "h1 { background: url(../img/rule.png); color: #222222; }\n"},
		{"resource of an imported sheet", "img/rule.png", "rule 2"},
	} {
		f := setup(t)
		f.write(ch.rel, ch.text)
		if got, _ := f.key(); got == key {
			t.Errorf("%s: the edition key did not change", ch.name)
		}
	}
	// A missing resource is an absent input: it builds, and its later
	// appearance changes the key.
	f = setup(t)
	f.write("style.css", sheet+".extra { background: url(img/later.png); }\n")
	before, k := f.key()
	if !strings.Contains(strings.Join(k.sheetRes.optional, " "), "img/later.png") {
		t.Fatalf("absent resource not an input: %q", k.sheetRes.optional)
	}
	f.write("img/later.png", "now here")
	if after, _ := f.key(); after == before {
		t.Error("a resource that appeared did not change the key")
	}
}

func TestUnresolvedSheetReferencesAreRecorded(t *testing.T) {
	f := newEarlyFixture(t, false)
	f.write("style.css", "@font-face { font-family: R; src: url(https://fonts.example.invalid/r.woff2); }\n"+
		".a { background: url(/abs.png); }\n.b { background: url(../../outside.png); }\n")
	key, k := f.key()
	want := []string{"style.css: ../../outside.png", "style.css: /abs.png", "style.css: https://fonts.example.invalid/r.woff2"}
	if !reflect.DeepEqual(k.sheetRes.unresolved, want) {
		t.Fatalf("unresolved %q, want %q", k.sheetRes.unresolved, want)
	}
	if !strings.Contains(k.identity, "unresolved=") {
		t.Fatalf("identity %q does not record them", k.identity)
	}
	f.write("style.css", "@font-face { font-family: R; src: url(https://fonts.example.invalid/r2.woff2); }\n"+
		".a { background: url(/abs.png); }\n.b { background: url(../../outside.png); }\n")
	if again, _ := f.key(); again == key {
		t.Error("a changed remote reference did not change the key")
	}
	// An edition without sheet resources keeps the identity it had.
	g := newEarlyFixture(t, false)
	if _, k := g.key(); strings.Contains(k.identity, "unresolved") || len(k.sheetRes.optional) != 0 {
		t.Fatalf("plain edition: identity %q, optional %q", k.identity, k.sheetRes.optional)
	}
}

func TestHTMLSourcesResolveLikeSheetReferences(t *testing.T) {
	f := newEarlyFixture(t, false)
	f.write("book.html", strings.Replace(earlyPage, `<img src="%s" alt="figure">`,
		`<img src="fig.svg?v=2#view" alt="a"><img src="img/my%20pic.svg" alt="b"><img src="https://example.invalid/r.png" alt="c">`+
			`<img src="/abs.png" alt="d"><img src="#self" alt="e"><img src="data:image/png;base64,AAAA" alt="f">`, 1))
	f.write("img/my pic.svg", earlySVG("#333333"))
	key, k := f.key()
	if want := []string{"fig.svg", "img/my pic.svg", "style.css"}; !reflect.DeepEqual(k.common, want) {
		t.Fatalf("shared inputs %q, want %q", k.common, want)
	}
	if want := []string{"book.html: /abs.png", "book.html: https://example.invalid/r.png"}; !reflect.DeepEqual(k.sheetRes.unresolved, want) {
		t.Fatalf("unresolved %q, want %q", k.sheetRes.unresolved, want)
	}
	if !strings.Contains(k.identity, "example.invalid") {
		t.Fatalf("identity %q does not record the remote source", k.identity)
	}
	// A source with a query is the file without it: changing that file
	// changes the key.
	f.write("fig.svg", earlySVG("#242424"))
	if again, _ := f.key(); again == key {
		t.Error("changing a source given with a query did not change the key")
	}
}
