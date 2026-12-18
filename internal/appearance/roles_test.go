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
	first := nextSentinel(new(int), map[string]bool{})
	c, _ := Canonical(first)
	forbidden[c] = true
	n := 0
	if got := nextSentinel(&n, forbidden); got == first {
		t.Fatal("a forbidden color was allocated")
	}
}
