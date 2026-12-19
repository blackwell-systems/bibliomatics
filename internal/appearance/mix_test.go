package appearance

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
)

func TestColorMixEvaluation(t *testing.T) {
	scope := mixScope{"--a": {"rgb(32, 64, 96)"}, "--b": {"#e0c0a0"}, "--two": {"#000", "#fff"}}
	for expr, want := range map[string]string{
		// The value Chrome 152 computed for this mix in the D0 inventory
		// (run 50246882281): color(srgb 0.238431 0.326275 0.414118).
		"color-mix(in srgb, var(--a) 85%, var(--b))":                   "color(srgb 0.238431 0.326275 0.414118)",
		"color-mix(in srgb, 85% var(--a), var(--b))":                   "color(srgb 0.238431 0.326275 0.414118)",
		"color-mix(in srgb, var(--a), var(--b) 15%)":                   "color(srgb 0.238431 0.326275 0.414118)",
		"color-mix(in srgb, #000, #fff)":                               "color(srgb 0.5 0.5 0.5)",
		"color-mix(in srgb, red 50%, transparent)":                     "color(srgb 1 0 0 / 0.5)",
		"color-mix(in srgb, red 30%, blue 30%)":                        "color(srgb 0.5 0 0.5 / 0.6)",
		"color-mix(in srgb, red 60%, blue 60%)":                        "color(srgb 0.5 0 0.5)",
		"color-mix(in srgb-linear, #000, #fff)":                        "color(srgb 0.735357 0.735357 0.735357)",
		"color-mix(in srgb, color-mix(in srgb, #000, #fff) 50%, #fff)": "color(srgb 0.75 0.75 0.75)",
		"color-mix(in srgb, var(--missing, #fff) 50%, #000)":           "color(srgb 0.5 0.5 0.5)",
		"color-mix(in srgb, var(--two) 50%, #000)":                     "color(srgb 0 0 0) | color(srgb 0.5 0.5 0.5)",
	} {
		got, err := scope.evalColor(expr, 0)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if s := joinColors(got); s != want {
			t.Errorf("%s = %s, want %s", expr, s, want)
		}
	}
	for expr, want := range map[string]string{
		"color-mix(in oklch, #000, #fff)":        "only srgb",
		"color-mix(in srgb, var(--nope), #fff)":  "not declared",
		"color-mix(in srgb, currentColor, #fff)": "not a color",
		"color-mix(in srgb, #000 120%, #fff)":    "out of range",
		"color-mix(in srgb, #000)":               "two colors",
	} {
		if _, err := scope.evalColor(expr, 0); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", expr, err, want)
		}
	}
}

func joinColors(cs []mixColor) string {
	var parts []string
	for _, c := range cs {
		parts = append(parts, c.String())
	}
	sort.Strings(parts)
	return strings.Join(parts, " | ")
}

// A mix declared once in a shared base stylesheet over color roles that
// each theme stylesheet defines: the mix is not a role, every theme's
// stylesheets are reproduced, and the static check evaluates the mix with
// the sentinels and with every theme's values.
func TestSharedBaseColorMix(t *testing.T) {
	base := `:root { --rule-line: color-mix(in srgb, var(--text-muted) 38%, var(--canvas));
  --rule-fill: color-mix(in srgb, var(--text-muted) 13%, var(--canvas)); }
td { border-bottom: 0.5pt solid var(--rule-line); }
th { background: var(--rule-fill); }
`
	theme := func(muted, canvas string) string {
		return ":root { --text-muted: " + muted + "; --canvas: " + canvas + "; }\nhtml, body { color: var(--text-muted); background: var(--canvas); }\n"
	}
	themes := map[string]string{"light": theme("#5b6b7a", "#ffffff"), "dark": theme("#a9b6c2", "#18212a"), "flat": theme("#808080", "#808080")}
	page := `<!DOCTYPE html><html><head><link rel="stylesheet" href="base.css"><link rel="stylesheet" href="theme.css"></head>
<body><table><thead><tr><th>h</th></tr></thead><tr><td>a</td></tr></table></body></html>
`
	names := []string{"light", "dark", "flat"}
	var docs []*Document
	for _, n := range names {
		docs = append(docs, roleDir(t, n, map[string]string{"book.html": page, "base.css": base, "theme.css": themes[n]}))
	}
	set, err := CheckRoles(docs, names)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Roles) != 2 || set.Sheets["base.css"] != base {
		t.Fatalf("roles %+v", set.Roles)
	}
	if len(set.Mixes) != 2 {
		t.Fatalf("mixes %+v", set.Mixes)
	}
	line := set.Mixes[0]
	if line.Sheet != "base.css" || line.Property != "--rule-line" || len(line.Values) != 3 {
		t.Fatalf("mix %+v", line)
	}
	// light: 0.38 * #5b6b7a + 0.62 * #ffffff, per channel.
	r := (0.38*0x5b + 0.62*0xff) / 255
	if !strings.HasPrefix(line.Values[0], fmt.Sprintf("color(srgb %s ", trimFloat(r))) || line.Values[2] != "color(srgb 0.501961 0.501961 0.501961)" {
		t.Fatalf("values %q", line.Values)
	}
	if line.Sentinel == "" || line.Sentinel == line.Values[0] {
		t.Fatalf("sentinel value %q", line.Sentinel)
	}
	for i, n := range names {
		got := set.Sheets["theme.css"]
		for _, rep := range set.Replacements(i) {
			got = strings.ReplaceAll(got, rep[0], rep[1])
		}
		if got != themes[n] {
			t.Fatalf("%s not reproduced:\n%s", n, got)
		}
	}
	// A content color indistinguishable from the sentinel mix makes the
	// allocator choose other sentinels, not refuse.
	c, near := sentinelMix(t, line.Sentinel)
	clash := strings.Replace(page, "<td>", fmt.Sprintf(`<td style="color: %s">`, c), 1)
	docs = nil
	for _, n := range names {
		docs = append(docs, roleDir(t, n, map[string]string{"book.html": clash, "base.css": base, "theme.css": themes[n]}))
	}
	again, err := CheckRoles(docs, names)
	if err != nil {
		t.Fatal(err)
	}
	_, moved := sentinelMix(t, again.Mixes[0].Sentinel)
	if math.Abs(moved.r-near.r) < 0.5/255 && math.Abs(moved.g-near.g) < 0.5/255 && math.Abs(moved.b-near.b) < 0.5/255 {
		t.Fatal("the sentinel mix still collides with the content color")
	}
	// Every sentinel keeps more than one step from every theme mix value.
	for _, m := range again.Mixes {
		for _, v := range m.Values {
			_, tc := sentinelMix(t, v)
			for _, role := range again.Roles {
				if sc, ok := literalMixColor(role.Sentinel); ok && nearAny(sc.r*255, sc.g*255, sc.b*255, []mixColor{tc}) {
					t.Fatalf("sentinel %s is within one step of theme mix value %s", role.Sentinel, v)
				}
			}
		}
	}
	// A mix outside sRGB in the shared sheet is refused.
	docs = nil
	for _, n := range names {
		docs = append(docs, roleDir(t, n, map[string]string{"book.html": page,
			"base.css": strings.Replace(base, "in srgb, var(--text-muted) 13%", "in oklab, var(--text-muted) 13%", 1), "theme.css": themes[n]}))
	}
	_, err = CheckRoles(docs, names)
	refused(t, err, "only srgb")
}

func trimFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", math.Round(v*1e6)/1e6), "0"), ".")
}

// sentinelMix rounds a mix value to the nearest 8-bit rgb() color.
func sentinelMix(t *testing.T, value string) (string, mixColor) {
	t.Helper()
	var c mixColor
	if _, err := fmt.Sscanf(value, "color(srgb %g %g %g)", &c.r, &c.g, &c.b); err != nil {
		t.Fatalf("%q: %v", value, err)
	}
	c.a = 1
	q := func(v float64) int { return int(math.Round(v * 255)) }
	return fmt.Sprintf("rgb(%d, %d, %d)", q(c.r), q(c.g), q(c.b)), c
}

// Offsets come from the value itself: runes whose lower case has another
// byte length (U+0130, the Kelvin sign) before a mix must not shift it, and
// the keywords match in any ASCII case.
func TestColorMixExpressionsAfterLengthChangingRunes(t *testing.T) {
	value := `"İK" COLOR-MIX(in srgb, #000, #fff) 1px Color-Mix(in srgb, red, blue)`
	got := mixExpressions(value)
	want := []string{"COLOR-MIX(in srgb, #000, #fff)", "Color-Mix(in srgb, red, blue)"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("mixExpressions = %q, want %q", got, want)
	}
	scope := mixScope{"--a": {"#000"}}
	for _, expr := range []string{"VAR(--a)", "Color-Mix(in srgb, Var(--a), #fff)"} {
		if _, err := scope.evalColor(expr, 0); err != nil {
			t.Errorf("%s: %v", expr, err)
		}
	}
}
