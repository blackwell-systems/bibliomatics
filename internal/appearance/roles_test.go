package appearance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rolesLayout = `@page { size: A5; margin: 16mm; @bottom-center { content: counter(page); } }
html, body { font: 11pt/1.4 serif; }
td { padding: 2pt; }
`

// roleTheme is one synthetic theme in the five refusal patterns of the
// value-based contract: scoped custom properties, a text-stroke color,
// color-mix(), color-scheme with a numeric diagram property, and colors that
// coincide in one theme and differ in another.
func roleTheme(text, canvas, stroke, boxBg, boxRule, ink, weight, scheme string) string {
	return `:root { --text: ` + text + `; --canvas: ` + canvas + `; --heading-stroke: ` + stroke +
		`; --diagram-weight: ` + weight + `; --diagram-ink: ` + ink + `; color-scheme: ` + scheme + `; }
html, body { color: var(--text); background: var(--canvas); }
/* Admonition boxes scope their own palette. */
.admonitionblock { --box-bg: ` + boxBg + `; --box-rule: ` + boxRule + `; background: var(--box-bg); border-left: 2pt solid var(--box-rule); }
h1 { -webkit-text-stroke: 0.4px var(--heading-stroke); }
tr:nth-child(even) td { background: color-mix(in srgb, var(--canvas) 85%, var(--text)); }
.diagram path { stroke: var(--diagram-ink); stroke-width: var(--diagram-weight); }
pre { box-shadow: 0 1px 2px #33445566; content: "#abcdef"; }
`
}

var roleThemes = map[string]string{
	"roles-light":   roleTheme("#17212b", "#ffffff", "#0b3d5c", "#eef3f8", "#9aa7b3", "#1f5fbf", "1.5", "light"),
	"roles-dark":    roleTheme("#eef2f5", "#18212a", "#9bdaf7", "#24313c", "#4b5a68", "#f0c050", "1.5", "dark"),
	"roles-collide": roleTheme("#202020", "#fafafa", "#202020", "#fafafa", "#202020", "#202020", "2", "light"),
}

const rolesPage = `<!DOCTYPE html><html><head><link rel="stylesheet" href="layout.css"><link rel="stylesheet" href="theme.css"></head>
<body><h1>T</h1><div class="admonitionblock"><p>Note</p></div><table><tr><td>a</td></tr><tr><td>b</td></tr></table>
<svg class="diagram" width="10" height="10" viewBox="0 0 10 10"><path d="M0 0H10"/></svg></body></html>
`

func roleDir(t *testing.T, theme string, files map[string]string) *Document {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{"book.html": rolesPage, "layout.css": rolesLayout, "theme.css": roleThemes[theme]}
	for k, v := range files {
		all[k] = v
	}
	for name, text := range all {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Load(filepath.Join(dir, "book.html"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRolesReproduceEveryTheme(t *testing.T) {
	names := []string{"roles-light", "roles-dark", "roles-collide"}
	var docs []*Document
	for _, n := range names {
		docs = append(docs, roleDir(t, n, nil))
	}
	set, err := CheckRoles(docs, names)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[RoleKind]int{}
	for _, r := range set.Roles {
		kinds[r.Kind]++
	}
	// Colors: 6 root and scoped custom properties plus the shadow color;
	// one number (the diagram weight) and one keyword (color-scheme).
	if kinds[RoleColor] != 7 || kinds[RoleNumber] != 1 || kinds[RoleKeyword] != 1 {
		t.Fatalf("roles %v: %+v", kinds, set.Roles)
	}
	sentinel := set.Sheets["theme.css"]
	if strings.Contains(sentinel, "#17212b") || !strings.Contains(sentinel, `"#abcdef"`) {
		t.Fatalf("sentinel sheet:\n%s", sentinel)
	}
	if set.Sheets["layout.css"] != rolesLayout {
		t.Fatal("a sheet without roles changed")
	}
	seen := map[string]bool{}
	for _, s := range set.Sentinels() {
		if seen[s] {
			t.Fatalf("sentinel %s used twice", s)
		}
		seen[s] = true
	}
	// Replacing every sentinel gives back each theme's stylesheet exactly,
	// although roles-collide merges values the others keep apart.
	for i, n := range names {
		got := sentinel
		for _, r := range set.Replacements(i) {
			got = strings.ReplaceAll(got, r[0], r[1])
		}
		if got != roleThemes[n] {
			t.Fatalf("%s not reproduced:\n%s", n, got)
		}
	}
}

func TestRoleContractRefusals(t *testing.T) {
	light := roleDir(t, "roles-light", nil)
	base := roleThemes["roles-dark"]
	for change, want := range map[string]string{
		base + "h2 { color: #123456; }\n":                                                                                   "beyond paint roles",
		strings.Replace(base, "0.4px", "0.6px", 1):                                                                          "beyond paint roles",
		strings.Replace(base, "#eef2f5", "light-dark(#fff, #000)", 1):                                                       "not supported",
		strings.Replace(base, "#eef2f5", "oklch(0.7 0.1 200)", 1):                                                           "not supported",
		strings.Replace(base, "#eef2f5", "rgb(var(--x), 1, 1)", 1):                                                          "var() inside",
		strings.Replace(base, "1.5;", "2px;", 1):                                                                            "changes unit",
		strings.Replace(base, "--diagram-weight: 1.5", "--diagram-weight: 3", 1) + "p { margin: var(--diagram-weight); }\n": "beyond paint roles",
	} {
		dark := roleDir(t, "roles-dark", map[string]string{"theme.css": change})
		_, err := CheckRoles([]*Document{light, dark}, []string{"roles-light", "roles-dark"})
		refused(t, err, want)
	}
	form := roleDir(t, "roles-dark", map[string]string{"book.html": strings.Replace(rolesPage, "<h1>", "<input><h1>", 1)})
	lightForm := roleDir(t, "roles-light", map[string]string{"book.html": strings.Replace(rolesPage, "<h1>", "<input><h1>", 1)})
	_, err := CheckRoles([]*Document{lightForm, form}, []string{"roles-light", "roles-dark"})
	refused(t, err, "form controls")
}

func TestSentinelsAvoidContentColors(t *testing.T) {
	forbidden := map[string]bool{}
	first := nextSentinel(new(int), map[string]bool{}, nil)
	c, _ := Canonical(first)
	forbidden[c] = true
	n := 0
	if got := nextSentinel(&n, forbidden, nil); got == first {
		t.Fatal("a forbidden color was allocated")
	}
	// A color one step away in every channel (the first sequence color is
	// rgb(17, 29, 43)) is skipped; two steps away in one channel is not.
	near := []mixColor{{18.0 / 255, 28.0 / 255, 44.0 / 255, 1}}
	if got := nextSentinel(new(int), map[string]bool{}, near); got == "rgb(17, 29, 43)" {
		t.Fatal("a sentinel within one step of a theme color was allocated")
	}
	far := []mixColor{{19.0 / 255, 29.0 / 255, 43.0 / 255, 1}}
	if got := nextSentinel(new(int), map[string]bool{}, far); got != "rgb(17, 29, 43)" {
		t.Fatalf("a color two steps away blocked allocation: %s", got)
	}
}

// Patterns of real theme stylesheets: a color custom property defined by
// color-mix() of other color roles, @page and margin-box paint through var()
// and as literals, theme images written with a leading "./" and a listing
// whose text looks like attributes.
func TestRolesRealThemePatterns(t *testing.T) {
	theme := func(muted, canvas, link, folio string) string {
		return `:root { --text-muted: ` + muted + `; --canvas: ` + canvas + `; --hyperlink: ` + link + `;
  --rule-line: color-mix(in srgb, var(--text-muted) 30%, var(--canvas)); }
@page { background: var(--canvas);
  @top-left { content: "T"; color: var(--text-muted); }
  @bottom-center { color: ` + folio + `; }
  @bottom-right { content: "R"; color: var(--hyperlink); } }
@page :left { @bottom-left { content: counter(page); color: var(--hyperlink); border-top: 0.5pt solid ` + folio + `; } }
html, body { color: var(--text-muted); background: var(--canvas); }
td { border-bottom: 0.5pt solid var(--rule-line); }
`
	}
	themes := map[string]string{
		"light": theme("#5b6b7a", "#ffffff", "#075c85", "#33414f"),
		"dark":  theme("#a9b6c2", "#18212a", "#9bdaf7", "#c8d3dc"),
		"frost": theme("#1d2b3a", "#eef3f8", "#1d2b3a", "#1d2b3a"),
	}
	html := func(name string) string {
		return `<!DOCTYPE html><html><head><link rel="stylesheet" href="./theme.css"></head><body>
<table><tr><td>a</td></tr></table><img src="./img/pulse-` + name + `.svg" width="140">
<pre><code>fmt.Printf("payload data=%v\n", state)
probe := ` + "`" + `data="ok\n"` + "`" + `
// &lt;img src="unshipped.png" srcset="unshipped.png 2x"&gt;</code></pre></body></html>
`
	}
	names := []string{"light", "dark", "frost"}
	var docs []*Document
	for _, n := range names {
		docs = append(docs, roleDir(t, n, map[string]string{"book.html": html(n), "theme.css": themes[n],
			"img/pulse-" + n + ".svg": svg("#1f5fbf", 180)}))
	}
	set, err := CheckRoles(docs, names)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Roles) != 5 {
		t.Fatalf("roles %+v", set.Roles)
	}
	sentinel := set.Sheets["./theme.css"]
	for i, n := range names {
		got := sentinel
		for _, r := range set.Replacements(i) {
			got = strings.ReplaceAll(got, r[0], r[1])
		}
		if got != themes[n] {
			t.Fatalf("%s not reproduced:\n%s", n, got)
		}
		if i > 0 && set.Images[n]["img/pulse-light.svg"] != "img/pulse-"+n+".svg" {
			t.Fatalf("%s images %v", n, set.Images[n])
		}
	}
}
