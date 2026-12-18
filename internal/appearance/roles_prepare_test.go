package appearance

import (
	"strings"
	"testing"
)

const preparePage = `<!DOCTYPE html><html><head><link rel="stylesheet" href="theme.css"></head><body><p class="x">a</p></body></html>
`

func prepareDocs(t *testing.T, html string, themes ...string) []*Document {
	t.Helper()
	var docs []*Document
	for i, css := range themes {
		docs = append(docs, roleDir(t, []string{"roles-light", "roles-dark", "roles-collide"}[i],
			map[string]string{"book.html": html, "theme.css": css}))
	}
	return docs
}

func TestRolesIgnoreInsignificantWhitespace(t *testing.T) {
	light := ":root { --ink: #102030; }\nhtml, body { color: var(--ink); background: #ffffff; }\np.x > a { color: #204060 !important; }\n"
	dark := ":root{--ink:#e0e0e0}html,body{color:var(--ink);background:#101010}p.x>a{color:#a0c0e0!important}"
	set, err := CheckRoles(prepareDocs(t, preparePage, light, dark), []string{"light", "dark"})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Roles) != 3 || set.Roles[2].Values[1] != "#a0c0e0" {
		t.Fatalf("%+v", set.Roles)
	}
	// Whitespace that CSS reads is still structure.
	_, err = CheckRoles(prepareDocs(t, preparePage, light, strings.Replace(dark, "p.x>a", "p.x a", 1)), []string{"light", "dark"})
	refused(t, err, `light has "p.x>a{" where dark has "p.x a{"`)
}

func TestRolesIgnoreInertCustomProperties(t *testing.T) {
	light := ":root { --ink: #102030; --scheme-hint: light; }\nhtml { color: var(--ink); }\n"
	dark := ":root { --ink: #e0e0e0; --scheme-hint: dark; --dark-note: #123456; }\nhtml { color: var(--ink); }\n"
	set, err := CheckRoles(prepareDocs(t, preparePage, light, dark), []string{"light", "dark"})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Ignored) != 2 || set.Ignored[0].Property != "--dark-note" || set.Ignored[0].Values[0] != "" ||
		set.Ignored[0].Values[1] != "#123456" || set.Ignored[1].Property != "--scheme-hint" ||
		strings.Join(set.Ignored[1].Values, ",") != "light,dark" {
		t.Fatalf("%+v", set.Ignored)
	}
	if len(set.Roles) != 1 || strings.Contains(set.Sheets["theme.css"], "scheme-hint") {
		t.Fatalf("roles %+v, sheet %q", set.Roles, set.Sheets["theme.css"])
	}
	// Any consumer, in a stylesheet or the HTML, makes the property count.
	consumed := "p { outline-color: var(--dark-note, #000); }\n"
	_, err = CheckRoles(prepareDocs(t, preparePage, light+consumed, dark+consumed), []string{"light", "dark"})
	refused(t, err, "beyond paint roles")
	inline := strings.Replace(preparePage, `class="x"`, `class="x" style="color: var(--scheme-hint)"`, 1)
	_, err = CheckRoles(prepareDocs(t, inline, light, dark), []string{"light", "dark"})
	refused(t, err, "beyond paint roles")
}

func TestRolesMaterializePageBackground(t *testing.T) {
	light := "@page { size: A5; }\nhtml { color: #102030; }\n"
	dark := "@page { size: A5; }\n@page { background-color: #18212a; }\nhtml { color: #e0e0e0; }\n"
	collide := "@page{size:A5}@page{background-color:#eef3f8}html{color:#1d2b3a}"
	names := []string{"light", "dark", "frost"}
	set, err := CheckRoles(prepareDocs(t, preparePage, light, dark, collide), names)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Materialized) != 1 || strings.Join(set.Materialized[0].AddedTo, ",") != "light" {
		t.Fatalf("%+v", set.Materialized)
	}
	var page *Role
	for i := range set.Roles {
		if set.Roles[i].Property == "background-color" {
			page = &set.Roles[i]
		}
	}
	if page == nil || strings.Join(page.Values, ",") != "transparent,#18212a,#eef3f8" ||
		!strings.Contains(set.Sheets["theme.css"], "@page { background-color: "+page.Sentinel) {
		t.Fatalf("roles %+v\n%s", set.Roles, set.Sheets["theme.css"])
	}
	// Absent where another @page rule paints the page: refused.
	_, err = CheckRoles(prepareDocs(t, preparePage, light+"@page :first { background: #ffffff; }\n",
		dark+"@page :first { background: #ffffff; }\n"), names[:2])
	refused(t, err, "declare the same @page background-color rule in every appearance")
	// Not a color literal: refused, naming what to add.
	_, err = CheckRoles(prepareDocs(t, preparePage, ":root { --page: #fff; }\n"+light+"p { color: var(--page); }\n",
		":root { --page: #000; }\n"+strings.Replace(dark, "#18212a", "var(--page)", 1)+"p { color: var(--page); }\n"), names[:2])
	refused(t, err, "in every appearance (transparent where there is none)")
	// Other paint rules present in one appearance only are refused with the
	// statement that has no counterpart.
	_, err = CheckRoles(prepareDocs(t, preparePage, light, dark+".x { background-color: #000000; }\n"), names[:2])
	refused(t, err, `light has nothing where dark has ".x{"`)
}

func TestCommentsDoNotBreakDeclarations(t *testing.T) {
	text := `:root{ --a: #fff; /* Note: a comment */ --p: light; --q: #000; }
/* before { a: b; } */ html { /* x: y; } */ color: /* inside: ; { } */ var(--a) /* after; */; --r /* name: */ : 1 }
@page { /* margin: {} */ @top-left { /* c: d */ color: #123; } }`
	spans, err := declarationSpans(text)
	if err != nil {
		t.Fatal(err)
	}
	var props []string
	for _, d := range spans {
		props = append(props, d.property)
		if d.property == "--p" && text[d.nameStart:d.nameStart+3] != "--p" {
			t.Fatalf("--p starts at %q", text[d.nameStart:])
		}
	}
	if got := strings.Join(props, ","); got != "--a,--p,--q,color,--r,color" {
		t.Fatalf("properties %s", got)
	}
	counts := map[string]int{}
	if err := customReferences(text+"/* var(--p) */", counts); err != nil {
		t.Fatal(err)
	}
	if counts["--p"] != 0 || counts["--a"] != 1 {
		t.Fatalf("references %v", counts)
	}
}

// An unconsumed custom property after a comment holding a colon is inert;
// its differing keyword value does not refuse the roles check.
func TestInertPropertyAfterComment(t *testing.T) {
	light := ":root{ --a: #ffffff; /* Note: a comment */ --p: light; --q: #000000; }\nhtml { color: var(--a); background: var(--q); }\n"
	dark := ":root{ --a: #101010; /* Note: a comment */ --p: dark; --q: #eeeeee; }\nhtml { color: var(--a); background: var(--q); }\n"
	set, err := CheckRoles(prepareDocs(t, preparePage, light, dark), []string{"light", "dark"})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Ignored) != 1 || set.Ignored[0].Property != "--p" || strings.Join(set.Ignored[0].Values, ",") != "light,dark" ||
		len(set.Roles) != 2 {
		t.Fatalf("ignored %+v roles %+v", set.Ignored, set.Roles)
	}
	// A page background rule with comments is still recognized.
	pageDark := dark + "@page { /* page: dark */ background-color: /* x; */ #18212a; }\n"
	set, err = CheckRoles(prepareDocs(t, preparePage, light, pageDark), []string{"light", "dark"})
	if err != nil || len(set.Materialized) != 1 {
		t.Fatalf("%v %+v", err, set)
	}
}
