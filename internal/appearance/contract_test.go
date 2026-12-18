package appearance

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const layoutCSS = `@page { size: A5; margin: 16mm; @bottom-center { content: counter(page); font: 9pt sans-serif; } }
html, body { font: 11pt/1.45 "DejaVu Sans", sans-serif; }
pre { padding: 8pt; border: 1px solid; content: "{;}"; }
td { border: 1px solid; }
`

const lightCSS = `html, body { color: #17212b; background: #fff; }
a { color: #075c85; }
pre { background: #eef2f5; }
`

const darkCSS = `@page { background: #18212a; color: #eef2f5; }
html, body { color: #eef2f5; background: #18212a; }
a { color: #9bdaf7; }
pre { background: #24313c; }
`

const page = `<!DOCTYPE html><html><head><link rel="stylesheet" href="css/layout.css"><link rel="stylesheet" href="css/theme.css"></head>
<body><p>Text <a href="#x">link</a></p><img src="pulse.svg"><img src="img/diagram-THEME.svg" width="140"></body></html>
`

func svg(stroke string, width int) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="` + strconv.Itoa(width) + `" height="40" viewBox="0 0 180 40"><path stroke="` +
		stroke + `" d="M0 32H180"/></svg>`
}

type files map[string]string

func appearanceDir(t *testing.T, theme string, extra files) *Document {
	t.Helper()
	dir := t.TempDir()
	all := files{
		"book.html":                     strings.ReplaceAll(page, "THEME", theme),
		"css/layout.css":                layoutCSS,
		"css/theme.css":                 map[string]string{"light": lightCSS, "dark": darkCSS}[theme],
		"pulse.svg":                     svg("#658ad0", 180),
		"img/diagram-" + theme + ".svg": svg(map[string]string{"light": "#1f5fbf", "dark": "#f0c050"}[theme], 180),
	}
	for k, v := range extra {
		all[k] = v
	}
	for name, text := range all {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Load(filepath.Join(dir, "book.html"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func refused(t *testing.T, err error, want string) {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("want a refusal containing %q, got %v", want, err)
	}
	if !strings.Contains(r.Reason, want) {
		t.Fatalf("refusal %q does not mention %q", r.Reason, want)
	}
}

func canonicalPalette(t Transform) map[string]string {
	out := map[string]string{}
	for _, p := range t.Palette {
		a, _ := Canonical(p[0])
		b, _ := Canonical(p[1])
		out[a] = b
	}
	return out
}

func TestCanonicalColors(t *testing.T) {
	for in, want := range map[string]string{
		"#fff": "rgb(255, 255, 255)", "#17212B": "rgb(23, 33, 43)", "rgb(1,2, 3)": "rgb(1, 2, 3)",
		"rgb(1 2 3 / 50%)": "rgba(1, 2, 3, 0.5)", "#00000080": "rgba(0, 0, 0, 0.502)",
		"hsl(0, 100%, 50%)": "rgb(255, 0, 0)", "hsl(120deg 100% 25%)": "rgb(0, 128, 0)",
		"transparent": "rgba(0, 0, 0, 0)", "Navy": "rgb(0, 0, 128)", "rgb(100%, 0%, 0%)": "rgb(255, 0, 0)",
	} {
		if got, ok := Canonical(in); !ok || got != want {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"currentColor", "url(x.png)", "rebeccapurple", "rgb(300, 0, 0)", "inherit", "#12345"} {
		if got, ok := Canonical(in); ok {
			t.Errorf("%s: unexpectedly a color %q", in, got)
		}
	}
}

func TestParseCSS(t *testing.T) {
	rules, err := ParseCSS(`/* c */ @charset "utf-8"; @page { size: A5; @bottom-center { content: "{;}"; } } a { color: #fff; background: url("data:image/png;base64,AA") }`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 4 || rules[0].Statement != `@charset "utf-8"` {
		t.Fatalf("%#v", rules)
	}
	if rules[1].Context[1] != "@bottom-center" || rules[1].Decls[0].Value != `"{;}"` {
		t.Fatalf("%#v", rules[1])
	}
	if got := rules[3].Decls[1].Value; got != `url("data:image/png;base64,AA")` {
		t.Fatal(got)
	}
	for _, bad := range []string{"a { color: red", "a { color: red } }", "color: red;", `a { content: "x }`, `a { content: \66 }`, "a { color }"} {
		if _, err := ParseCSS(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestLightAndDarkShareGeometry(t *testing.T) {
	light, dark := appearanceDir(t, "light", nil), appearanceDir(t, "dark", nil)
	tr, err := CheckDocuments(light, dark)
	if err != nil {
		t.Fatal(err)
	}
	p := canonicalPalette(tr)
	for from, to := range map[string]string{"#17212b": "#eef2f5", "#fff": "#18212a", "#075c85": "#9bdaf7", "#eef2f5": "#24313c"} {
		a, _ := Canonical(from)
		b, _ := Canonical(to)
		if p[a] != b {
			t.Errorf("%s maps to %s, want %s", a, p[a], b)
		}
	}
	if len(tr.PageSet) != 2 {
		t.Fatalf("%+v", tr.PageSet)
	}
	for _, s := range tr.PageSet {
		if s.Value == nil {
			t.Fatalf("%+v", s)
		}
	}
	if tr.Images["img/diagram-light.svg"] != "img/diagram-dark.svg" || len(tr.Images) != 1 {
		t.Fatalf("%v", tr.Images)
	}
	if strings.Join(tr.Residue, ",") != "#075c85,#17212b,#fff" {
		t.Fatalf("%v", tr.Residue)
	}
	// Back again: the light page color comes from its root; the background is removed.
	back, err := CheckDocuments(dark, light)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range back.PageSet {
		switch s.Property {
		case "background-color":
			if s.Value != nil {
				t.Fatal("light has no page background")
			}
		case "color":
			if s.Value == nil || *s.Value != "#17212b" {
				t.Fatalf("%+v", s)
			}
		}
	}
	for _, r := range back.Residue {
		if r == "#eef2f5" {
			t.Fatal("the dark text color is the light code background, not residue")
		}
	}
}

func TestCustomPropertyThemes(t *testing.T) {
	theme := func(text, canvas, rule, page string) string {
		css := ":root { --text: " + text + "; --canvas: " + canvas + "; --rule: " + rule + "; --gap: 4pt; }\n" +
			"html, body { color: var(--text); background: var(--canvas); }\npre { border: 1px solid var(--rule); margin: var(--gap); }\n"
		if page != "" {
			css += "@page { background: " + page + "; color: var(--text); }\n"
		}
		return css
	}
	light := appearanceDir(t, "light", files{"css/theme.css": theme("#17212b", "#fff", "#9aa7b3", "")})
	dark := appearanceDir(t, "dark", files{"css/theme.css": theme("#eef2f5", "#18212a", "#4b5a68", "#18212a")})
	tr, err := CheckDocuments(light, dark)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := Canonical("#9aa7b3")
	b, _ := Canonical("#4b5a68")
	if canonicalPalette(tr)[a] != b {
		t.Fatalf("border color not mapped: %v", tr.Palette)
	}
	// A layout variable that differs is a layout change.
	wide := appearanceDir(t, "dark", files{"css/theme.css": strings.Replace(theme("#eef2f5", "#18212a", "#4b5a68", ""), "4pt", "6pt", 1)})
	_, err = CheckDocuments(light, wide)
	refused(t, err, "layout-affecting")
	scoped := appearanceDir(t, "dark", files{"css/theme.css": ".box { --text: red; }\n" + darkCSS})
	_, err = CheckDocuments(light, scoped)
	refused(t, err, "outside the root")
	undefined := appearanceDir(t, "dark", files{"css/theme.css": "a { color: var(--missing); }\n"})
	_, err = CheckDocuments(light, undefined)
	refused(t, err, "undefined custom property")
}

func TestLayoutChangesRefused(t *testing.T) {
	light := appearanceDir(t, "light", nil)
	for extra, want := range map[string]string{
		"@page { size: A4; }":                   "layout-affecting",
		"pre { border-width: 2px; }":            "layout-affecting",
		"h3 { font-family: serif; }":            "layout-affecting",
		`h3::before { content: "Dark "; }`:      "layout-affecting",
		"pre { background: url(dark.png); }":    "different resources",
		"@import url(more.css);":                "not supported",
		"@page :blank { background: #000; }":    "page-context",
		"@page { @top-center { color: red; } }": "page-context",
		"h3 { color: #abcdef; }":                "one appearance only",
		"h4 { border: 1px solid #111 #222; }":   "several colors",
		"h4 { color: currentColor; }":           "one appearance only",
	} {
		dark := appearanceDir(t, "dark", files{"css/theme.css": darkCSS + extra + "\n"})
		_, err := CheckDocuments(light, dark)
		refused(t, err, want)
	}
}

func TestContentChangesRefused(t *testing.T) {
	light := appearanceDir(t, "light", nil)
	dark := appearanceDir(t, "dark", files{"book.html": strings.Replace(strings.ReplaceAll(page, "THEME", "dark"), "Text", "Txet", 1)})
	_, err := CheckDocuments(light, dark)
	refused(t, err, "beyond image sources")
	dark = appearanceDir(t, "dark", files{"book.html": strings.Replace(strings.ReplaceAll(page, "THEME", "dark"), `<img src="pulse.svg">`, `<img src="pulse.svg" alt="x">`, 1)})
	_, err = CheckDocuments(light, dark)
	refused(t, err, "beyond image sources")
	dark = appearanceDir(t, "dark", files{"pulse.svg": svg("#000000", 180)})
	_, err = CheckDocuments(light, dark)
	refused(t, err, "same name")
	srcset := func(theme string) files {
		return files{"book.html": strings.ReplaceAll(page, "THEME", theme) + `<img srcset="a.png 2x">`}
	}
	_, err = CheckDocuments(appearanceDir(t, "light", srcset("light")), appearanceDir(t, "dark", srcset("dark")))
	refused(t, err, "srcset")
}

func TestAmbiguousPaletteRefused(t *testing.T) {
	light := appearanceDir(t, "light", files{"css/theme.css": lightCSS + "code { color: #075c85; }\n"})
	dark := appearanceDir(t, "dark", files{"css/theme.css": darkCSS + "code { color: #ffffff; }\n"})
	_, err := CheckDocuments(light, dark)
	refused(t, err, "maps to both")
	light = appearanceDir(t, "light", files{"css/theme.css": lightCSS + "h3 { color: #075c85; }\n"})
	dark = appearanceDir(t, "dark", files{"css/theme.css": darkCSS + "h3 { color: #075c85; }\n"})
	_, err = CheckDocuments(light, dark)
	refused(t, err, "unchanged paint")
	inline := func(theme string) files {
		return files{"book.html": strings.Replace(strings.ReplaceAll(page, "THEME", theme), "<p>", `<p style="color: #075c85">`, 1)}
	}
	_, err = CheckDocuments(appearanceDir(t, "light", inline("light")), appearanceDir(t, "dark", inline("dark")))
	refused(t, err, "inline style")
}

func pngBytes(t *testing.T, w, h int, c color.Color) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, c)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestThemeImages(t *testing.T) {
	light := appearanceDir(t, "light", nil)
	dark := appearanceDir(t, "dark", files{"img/diagram-dark.svg": svg("#f0c050", 190)})
	_, err := CheckDocuments(light, dark)
	refused(t, err, "intrinsic size")
	withPNG := func(theme string, w int) files {
		return files{
			"book.html":                     strings.ReplaceAll(strings.ReplaceAll(page, "THEME", theme), ".svg\" width", ".png\" width"),
			"img/diagram-" + theme + ".png": pngBytes(t, w, 40, color.RGBA{R: uint8(w), A: 255}),
		}
	}
	tr, err := CheckDocuments(appearanceDir(t, "light", withPNG("light", 180)), appearanceDir(t, "dark", withPNG("dark", 180)))
	if err != nil || tr.Images["img/diagram-light.png"] != "img/diagram-dark.png" {
		t.Fatal(tr.Images, err)
	}
	_, err = CheckDocuments(appearanceDir(t, "light", withPNG("light", 180)), appearanceDir(t, "dark", withPNG("dark", 181)))
	refused(t, err, "intrinsic size")
	gif := func(theme string) files {
		return files{"book.html": strings.ReplaceAll(strings.ReplaceAll(page, "THEME", theme), ".svg\" width", ".gif\" width"),
			"img/diagram-" + theme + ".gif": "GIF89a"}
	}
	_, err = CheckDocuments(appearanceDir(t, "light", gif("light")), appearanceDir(t, "dark", gif("dark")))
	refused(t, err, "unsupported theme image format")
	up := files{"book.html": strings.ReplaceAll(strings.ReplaceAll(page, "THEME", "dark"), "img/diagram-dark.svg", "../diagram-dark.svg")}
	_, err = CheckDocuments(light, appearanceDir(t, "dark", up))
	refused(t, err, "leaves the publication")
}

func TestJPEGEXIFRefused(t *testing.T) {
	jfif := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x08, 'E', 'x', 'i', 'f', 0, 0}
	if !jpegHasEXIF(jfif) {
		t.Fatal("EXIF segment not found")
	}
	if jpegHasEXIF([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x04, 'a', 'b', 0xFF, 0xDA}) {
		t.Fatal("false EXIF")
	}
}

func TestStylesheetAssets(t *testing.T) {
	font := func(theme string, data string) files {
		return files{"css/layout.css": layoutCSS + "@font-face { font-family: X; src: url(\"../fonts/x.woff2\"); }\n", "fonts/x.woff2": data}
	}
	_, err := CheckDocuments(appearanceDir(t, "light", font("light", "AAAA")), appearanceDir(t, "dark", font("dark", "BBBB")))
	refused(t, err, "same name")
	if _, err := CheckDocuments(appearanceDir(t, "light", font("light", "AAAA")), appearanceDir(t, "dark", font("dark", "AAAA"))); err != nil {
		t.Fatal(err)
	}
}
