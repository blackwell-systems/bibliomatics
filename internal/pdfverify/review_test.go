package pdfverify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func requireReviewTools(t *testing.T) {
	t.Helper()
	for _, name := range []string{"pdfinfo", "pdftotext", "qpdf"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler or qpdf unavailable")
		}
	}
}

// reviewPDF writes a three-page synthetic entry: a section page with a
// line-end hyphen and links, a second section page, and an index page.
// Defects are seeded only when asked, so the same builder makes controls.
func reviewPDF(t *testing.T, name string, changedLine, defects bool) string {
	t.Helper()
	pageTwo := "Beta section"
	if changedLine {
		pageTwo = "Beta section, revised"
	}
	pageOne := "BT /F1 12 Tf 30 350 Td (Alpha section) Tj 0 -15 Td (The Read-) Tj 0 -15 Td (only mode applies.) Tj"
	missing, betaLabel := "sec-alpha", "2"
	if defects {
		pageOne += " 0 -15 Td (See sec-hidden here.) Tj"
		missing, betaLabel = "sec-missing", "1"
	}
	pageOne += " ET"
	contents := []string{pageOne, "BT /F1 12 Tf 30 350 Td (" + pageTwo + ") Tj ET", "BT /F1 12 Tf 30 350 Td (Alpha 1) Tj 0 -15 Td (Beta " + betaLabel + ") Tj ET"}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Names << /Dests << /Names [(sec-alpha) [3 0 R /Fit] (sec-beta) [4 0 R /Fit]] >> >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 7 0 R /Annots 10 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 8 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 9 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	for _, c := range contents {
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(c), c))
	}
	objects = append(objects,
		"[11 0 R 12 0 R 13 0 R]",
		"<< /Type /Annot /Subtype /Link /Rect [30 350 120 362] /Dest (sec-beta) >>",
		"<< /Type /Annot /Subtype /Link /Rect [30 335 120 347] /Dest ("+missing+") >>",
		"<< /Type /Annot /Subtype /Link /Rect [30 320 120 332] /A << /S /URI /URI (https://example.com/spec) >> >>",
	)
	src := writePDF(t, objects)
	dst := filepath.Join(t.TempDir(), name+".pdf")
	if err := os.Rename(src, dst); err != nil {
		t.Fatal(err)
	}
	return dst
}

func reviewManifest(light, dark string) ReviewManifest {
	return ReviewManifest{
		SchemaVersion: 1,
		Themes:        []ReviewTheme{{"light", light}, {"dark", dark}},
		Links:         true,
		RawIDPattern:  `\bsec-[a-z0-9-]+\b`,
		ExpectedText:  []string{"Read-only", "Alpha section"},
		PrintIndex: &PrintIndex{FirstNumberedPage: 1, FirstLabel: 1, Entries: []IndexEntry{
			{Page: 3, Term: "Alpha", Destinations: []string{"sec-alpha"}},
			{Page: 3, Term: "Beta", Destinations: []string{"sec-beta"}},
		}},
	}
}

// Each seeded defect is reported exactly once (#33): the changed line only
// in the dark theme, and a missing link destination, leaked raw ID and wrong
// index page shared by both themes.
func TestReviewReportsEachDefectOnce(t *testing.T) {
	requireReviewTools(t)
	light := reviewPDF(t, "light", false, true)
	dark := reviewPDF(t, "dark", true, true)
	before, _ := os.ReadFile(dark)
	r, err := Review(context.Background(), reviewManifest(light, dark))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, f := range r.Findings {
		got = append(got, fmt.Sprintf("%s p%d %s: %s", f.Check, f.Page, strings.Join(f.Themes, ","), f.Message))
	}
	want := []string{
		"parity p2 dark: normalized extracted text differs (compared with light)",
		"raw-ids p1 light,dark: anchor-shaped ID in extracted text: sec-hidden",
		`links p1 light,dark: unresolved link: missing or unsupported named destination "u:sec-missing"`,
		"print-index p3 light,dark: Beta: expected [2], got [1]",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s", strings.Join(got, "\n"))
	}
	if r.Passed || r.Checks["expected-text"].Findings != 0 || r.Checks["links"].Counts["internal"] != 1 || r.ExternalHosts["example.com"] != 1 {
		t.Fatalf("%+v", r)
	}
	if after, _ := os.ReadFile(dark); string(after) != string(before) {
		t.Fatal("review modified an input")
	}
}

func TestReviewCleanControl(t *testing.T) {
	requireReviewTools(t)
	r, err := Review(context.Background(), reviewManifest(reviewPDF(t, "light", false, false), reviewPDF(t, "dark", false, false)))
	if err != nil || !r.Passed || len(r.Findings) != 0 {
		t.Fatalf("%v %+v", err, r.Findings)
	}
	for _, name := range []string{"parity", "links", "raw-ids", "expected-text", "print-index"} {
		if r.Checks[name].State != "checked" {
			t.Fatalf("%s: %+v", name, r.Checks[name])
		}
	}
	// Unconfigured checks say so rather than passing silently.
	m := ReviewManifest{SchemaVersion: 1, Themes: []ReviewTheme{{"light", reviewPDF(t, "only", false, false)}}}
	r, err = Review(context.Background(), m)
	if err != nil || !r.Passed || r.Checks["links"].State != "not-configured" || r.Checks["raw-ids"].State != "not-configured" || r.Checks["parity"].State != "checked" {
		t.Fatalf("%v %+v", err, r.Checks)
	}
}

func TestTermPatternToleratesLineBreaks(t *testing.T) {
	for _, c := range []struct {
		term, text string
		match      bool
	}{
		{"Read-only", "The Read-\nonly mode", true},
		{"Read-only", "The Read-only mode", true},
		{"verification", "veri-\nfication", true},
		{"io.Reader.Read", "io.Reader.\nRead", true},
		{"path/filepath", "path/\nfilepath", true},
		{"Alpha section", "Alpha\nsection", true},
		{"Read-only", "Read only", false},
		{"verification", "veri\nfication", false},
		{"Gamma", "Alpha section", false},
	} {
		if termPattern(c.term).MatchString(c.text) != c.match {
			t.Fatalf("%q in %q: want %v", c.term, c.text, c.match)
		}
	}
	if got := joinedText([]string{"See sec-", "hidden here"}); got != "See sec-hidden here" {
		t.Fatal(got)
	}
}

func TestReviewManifestValidation(t *testing.T) {
	ok := ReviewManifest{SchemaVersion: 1, Themes: []ReviewTheme{{"light", "a.pdf"}}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, m := range []ReviewManifest{
		{SchemaVersion: 2, Themes: ok.Themes},
		{SchemaVersion: 1},
		{SchemaVersion: 1, Themes: []ReviewTheme{{"light", "a.pdf"}, {"light", "b.pdf"}}},
		{SchemaVersion: 1, Themes: []ReviewTheme{{" light", "a.pdf"}}},
		{SchemaVersion: 1, Themes: []ReviewTheme{{"light", ""}}},
		{SchemaVersion: 1, Themes: ok.Themes, RawIDPattern: "("},
		{SchemaVersion: 1, Themes: ok.Themes, RawIDAllow: []string{"sec-x"}},
		{SchemaVersion: 1, Themes: ok.Themes, ExpectedText: []string{" "}},
	} {
		if err := m.Validate(); err == nil {
			t.Fatalf("accepted %+v", m)
		}
	}
}

// Renderers that embed a per-render file name in destination names compare
// by source anchor instead (#33).
func TestAnchorDestinations(t *testing.T) {
	const a = "viv-id-http:003a:002f:002flocalhost:003a13000:002f_111:002ehtml:0023"
	const b = "viv-id-http:003a:002f:002flocalhost:003a13000:002f_222:002ehtml:0023"
	light, _ := anchorDestinations(map[string]int{a + "sec-one": 1, a + "sec-two": 2, "plain": 3})
	dark, _ := anchorDestinations(map[string]int{b + "sec-one": 1, b + "sec-two": 2, "plain": 3})
	if len(light) != 3 || light["sec-one"] != 1 || light["plain"] != 3 || fmt.Sprint(light) != fmt.Sprint(dark) {
		t.Fatal(light, dark)
	}
	if _, conflicts := anchorDestinations(map[string]int{a + "sec-one": 1, b + "sec-one": 2}); !slices.Equal(conflicts, []string{"sec-one"}) {
		t.Fatal(conflicts)
	}
	bad := ReviewManifest{SchemaVersion: 1, Themes: []ReviewTheme{{"light", "a.pdf"}}, DestinationMode: "names"}
	if bad.Validate() == nil {
		t.Fatal("accepted unknown destination_mode")
	}
}
