package appearance

import (
	"strings"
	"testing"
)

func TestScanTagsReadsRealAttributesOnly(t *testing.T) {
	html := `<!DOCTYPE html><html><head><title>a <img src="t.png"> b</title>
<style>p::after { content: '<img src="s.png">'; }</style>
<script>let x = '<object data="o.bin">';</script></head>
<body><!-- <img src="c.png" srcset="c2.png 2x"> -->
<p>Listing:</p><pre><code>fmt.Printf("payload data=%v\n", v)
data="ok\n"
img src="text.png" poster="p.png"
x < y && y > z</code></pre>
<img alt='a > b' src='single.png'><IMG SRC=bare.png width=10/>
<svg width="1" height="1" viewBox="0 0 1 1"><![CDATA[ <image xlink:href="cd.png"/> ]]><path fill="#123456"/></svg>
<p style="color: #654321" data-role="note">x</p>
</body></html>`
	got := srcValues(html)
	if strings.Join(got, ",") != "single.png,bare.png" {
		t.Fatalf("src values %q", got)
	}
	if found := refusedAttributes(html); found != "" {
		t.Fatalf("text taken for an attribute: %s", found)
	}
	for _, markup := range []string{`<object data="o.bin"></object>`, `<img srcset="a.png 2x">`, `<video poster="p.png"></video>`,
		`<svg><image xlink:href="i.png"/></svg>`} {
		if refusedAttributes(html+markup) == "" {
			t.Fatalf("%s not refused", markup)
		}
	}
	colors := unchangedHTMLColors(html)
	for _, c := range []string{"#123456", "#654321"} {
		k, _ := Canonical(c)
		if !colors[k] {
			t.Fatalf("missing %s in %v", c, colors)
		}
	}
	if len(colors) != 2 {
		t.Fatalf("colors %v", colors)
	}
	tags := scanTags(html)
	var p htmlTag
	for _, tag := range tags {
		if _, ok := tag.attr("data-role"); ok {
			p = tag
		}
	}
	if a, _ := p.attr("style"); html[a.ValueStart:a.ValueEnd] != "color: #654321" {
		t.Fatalf("style span %+v", a)
	}
}

// A code listing that shows HTML-like attributes in text is not a refused
// attribute or an image source, so the appearance is still derived.
func TestListingTextIsNotMarkup(t *testing.T) {
	listing := func(theme string) files {
		return files{"book.html": strings.Replace(strings.ReplaceAll(page, "THEME", theme), "</body>",
			"<pre><code>fmt.Printf(\"payload data=%v\\n\", v)\ndata=\"ok\\n\"\n&lt;img src=\"nowhere.png\"&gt;</code></pre></body>", 1)}
	}
	tr, err := CheckDocuments(appearanceDir(t, "light", listing("light")), appearanceDir(t, "dark", listing("dark")))
	if err != nil {
		t.Fatal(err)
	}
	if tr.ImageCount != 1 || tr.Images["img/diagram-light.svg"] != "img/diagram-dark.svg" {
		t.Fatalf("images %v, count %d", tr.Images, tr.ImageCount)
	}
}

func TestDotSlashThemeImages(t *testing.T) {
	dot := func(theme string) files {
		return files{"book.html": strings.ReplaceAll(strings.ReplaceAll(page, "THEME", theme), `src="img/`, `src="./img/`)}
	}
	light, dark := appearanceDir(t, "light", dot("light")), appearanceDir(t, "dark", dot("dark"))
	tr, err := CheckDocuments(light, dark)
	if err != nil {
		t.Fatal(err)
	}
	if tr.ImageCount != 1 || len(tr.Images) != 1 || tr.Images["img/diagram-light.svg"] != "img/diagram-dark.svg" {
		t.Fatalf("images %v, count %d", tr.Images, tr.ImageCount)
	}
	for ref, want := range map[string]string{
		"./../diagram-dark.svg":      "leaves the publication",
		"./img/../../x.svg":          "leaves the publication",
		"/img/diagram-dark.svg":      "not a relative path",
		"https://example.org/d.svg":  "not a relative path",
		"./img/diagram-dark.svg?x=1": "not a relative path",
	} {
		bad := files{"book.html": strings.ReplaceAll(strings.ReplaceAll(page, "THEME", "dark"), `img/diagram-dark.svg`, ref)}
		_, err := CheckDocuments(light, appearanceDir(t, "dark", bad))
		refused(t, err, want)
	}
	// One theme image may not also appear unchanged, under any spelling.
	twice := func(theme string) files {
		return files{"book.html": strings.Replace(strings.ReplaceAll(page, "THEME", theme), "</body>",
			`<img src="./img/diagram-light.svg" width="140"></body>`, 1), "img/diagram-light.svg": svg("#1f5fbf", 180)}
	}
	_, err = CheckDocuments(appearanceDir(t, "light", twice("light")), appearanceDir(t, "dark", twice("dark")))
	refused(t, err, "unchanged in another")
}

func TestRawTextEndTags(t *testing.T) {
	// Non-ASCII text whose lower case has another byte length must not
	// shift the end tag offset (U+212A KELVIN SIGN lowercases to "k").
	html := "<svg><title>\u212a\u212a\u212a</TITLE><image src=\"a.png\"/></svg>" +
		"<style>p { content: '<img src=\"no.png\">' }</STYLE><img src=\"b.png\">" +
		"<script>x</script"
	if got := strings.Join(srcValues(html), ","); got != "a.png,b.png" {
		t.Fatalf("src values %q", got)
	}
	if indexEndTag("<p>no end", 0, "title") != -1 {
		t.Fatal("found an end tag that is not there")
	}
}

func TestSrcValuesExported(t *testing.T) {
	html := `<p>&lt;img src="unshipped.png"&gt;</p><script>'<img src="s.png">'</script><img src="a.png"><img src='./b.png'>`
	if got := strings.Join(SrcValues(html), ","); got != "a.png,./b.png" {
		t.Fatalf("%q", got)
	}
}
