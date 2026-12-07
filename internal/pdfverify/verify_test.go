package pdfverify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A real, deterministic two-page PDF assembled without third-party libraries.
// Deliberately uses a non-embedded Base14 font for the negative font-policy test.
func fixture(t *testing.T) string {
	t.Helper()
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Names << /Dests << /Names [(chapter-one) [3 0 R /XYZ 0 400 null] (chapter two) [4 0 R /Fit]] >> >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 5 0 R >> >> /Contents 6 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 5 0 R >> >> /Contents 7 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	for _, content := range []string{"BT /F1 12 Tf 30 350 Td (Chapter one) Tj ET", "BT /F1 12 Tf 30 350 Td (Chapter two) Tj ET"} {
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	return writePDF(t, objects)
}

func writePDF(t *testing.T, objects []string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, object := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	name := filepath.Join(t.TempDir(), "two pages.pdf")
	if err := os.WriteFile(name, []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestRealPDF(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	name := fixture(t)
	m := Manifest{SchemaVersion: 1, Pages: 2, MinWords: 2, Margin: 20, Destinations: map[string]int{"chapter-one": 1, "chapter two": 2}, Text: []TextExpectation{{1, "Chapter one"}, {2, "Chapter two"}}}
	r, err := Verify(context.Background(), name, m)
	if err != nil || !r.Passed || r.Pages != 2 || r.Fonts != 1 || r.Destinations["chapter two"] != 2 {
		t.Fatal(r, err)
	}
	m.Pages = 3
	m.MinWords = 3
	m.Margin = 40
	m.EmbeddedFonts = true
	m.UnicodeMaps = true
	m.Destinations["chapter-one"] = 2
	m.Destinations["missing"] = 1
	m.Text = []TextExpectation{{1, "Chapter two"}, {3, "Absent page"}}
	r, err = Verify(context.Background(), name, m)
	if err != nil || r.Passed {
		t.Fatal(r, err)
	}
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Rule]++
	}
	for rule, want := range map[string]int{"page-count": 1, "named-destination": 2, "font-embedding": 1, "font-unicode-map": 1, "text-count": 2, "text-bounds": 2, "expected-text": 2} {
		if counts[rule] != want {
			t.Fatalf("%s: expected %d, got %d; findings %v", rule, want, counts[rule], r.Findings)
		}
	}
}

func TestMalformedExtraction(t *testing.T) {
	for _, data := range []string{"", "Page  Destination Name\n1 [ Fit ] \"x\"\n2 [ Fit ] \"x\"", "Page Destination Name\n3 [ Fit ] \"x\""} {
		if _, err := destinations([]byte(data), 2); err == nil {
			t.Fatal("accepted malformed destinations", data)
		}
	}
	m := Manifest{SchemaVersion: 1}
	r := Report{}
	p := page{Width: 300, Height: 400, Words: []word{{Text: "bad"}}}
	if err := r.inspectPage(p, 1, m); err == nil {
		t.Fatal("accepted missing geometry")
	}
	v, w := 10.0, 20.0
	p.Words = []word{{XMin: &v, YMin: &v, XMax: &w, YMax: &w, Text: "broken\uFFFD"}}
	if err := r.inspectPage(p, 1, m); err != nil || len(r.Findings) != 1 || r.Findings[0].Rule != "replacement-character" {
		t.Fatal(r, err)
	}
}

func TestUnnamedRootDestination(t *testing.T) {
	d, err := destinations([]byte("Page Destination Name\n1 [ XYZ 0 596 null ] \"\"\n2 [ Fit ] \"chapter\""), 2)
	if err != nil || d[""] != 1 || d["chapter"] != 2 {
		t.Fatal(d, err)
	}
	if _, err := destinations([]byte("Page Destination Name\n1 [ Fit ] \"\"\n2 [ Fit ] \"\""), 2); err == nil {
		t.Fatal("accepted duplicate unnamed destination")
	}
}

// longNameFixture places a destination named by an over-length PDF name token
// in a catalog /Dests dictionary, matching renderers that name destinations
// after a served preview URL.
func longNameFixture(t *testing.T, long string) string {
	t.Helper()
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Dests 8 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 5 0 R >> >> /Contents 6 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 5 0 R >> >> /Contents 7 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	for _, content := range []string{"BT /F1 12 Tf 30 350 Td (Chapter one) Tj ET", "BT /F1 12 Tf 30 350 Td (Chapter two) Tj ET"} {
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	objects = append(objects, fmt.Sprintf("<< /%s [3 0 R /Fit] /short-anchor [4 0 R /Fit] >>", long))
	return writePDF(t, objects)
}

func TestLongDestinationNames(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	long := "viv-id-http:003a:002f:002flocalhost:003a13000:002fvivliostyle:002f_preview-123456789:002ehtml:0023widgets-introduction-to-long-anchors"
	if len(long) <= 127 {
		t.Fatal("fixture name must exceed the PDF name limit")
	}
	file := longNameFixture(t, long)
	m := Manifest{SchemaVersion: 1, Pages: 2, Margin: 20, Destinations: map[string]int{long: 1, "short-anchor": 2}}
	if _, err := Verify(context.Background(), file, m); err == nil || !strings.Contains(err.Error(), "name token is longer") {
		t.Fatal("default policy must fail closed on the long-name diagnostic:", err)
	}
	m.TolerateLongNames = true
	r, err := Verify(context.Background(), file, m)
	if err != nil || !r.Passed || r.LongNameDiagnostics < 1 || r.Destinations[long] != 1 || r.Destinations["short-anchor"] != 2 {
		t.Fatal(r, err)
	}
	report := filepath.Join(t.TempDir(), "report.json")
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(report, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReport(report); err != nil {
		t.Fatal(err)
	}
	r.Expectations.TolerateLongNames = false
	if b, err = json.Marshal(r); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err == nil {
		t.Fatal("accepted tolerated diagnostics without the opt-in")
	}
	r.Expectations.TolerateLongNames = true
	r.LongNameDiagnostics = -1
	if b, err = json.Marshal(r); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err == nil {
		t.Fatal("accepted negative diagnostic count")
	}
}

func TestLongNameDiagnosticMatching(t *testing.T) {
	const warning = "Warning: name token is longer than what the specification says it can be"
	for stderr, want := range map[string]int{
		"Syntax Error (780): " + warning + "\n":                                 1,
		"Syntax Error: " + warning + "\nSyntax Warning (12): " + warning + "\n": 2,
		"Syntax Error (780): " + warning + "\r\n\n":                             1,
		"": 0,
		"Syntax Error (780): " + warning + "\nSyntax Error (9): Invalid XRef\n": 0,
		"Syntax Error (780): " + warning + " extra\n":                           0,
		"prefix Syntax Error (780): " + warning + "\n":                          0,
		"Syntax Error (78a): " + warning + "\n":                                 0,
	} {
		if got := countLongNameDiagnostics(stderr); got != want {
			t.Errorf("%q: expected %d, got %d", stderr, want, got)
		}
	}
}

func TestTextBoundsExemptions(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	file := fixture(t)
	// "Chapter" starts at x=30, inside a 40 pt margin on both pages.
	m := Manifest{SchemaVersion: 1, Pages: 2, Margin: 40, TextBoundsExemptions: []TextBoundsExemption{{1, "Chapter"}, {2, "absent"}}}
	r, err := Verify(context.Background(), file, m)
	if err != nil || r.Passed || r.TextBoundsExempted != 1 || len(r.Findings) != 1 || r.Findings[0].Rule != "text-bounds" || r.Findings[0].Page != 2 {
		t.Fatal(r, err)
	}
	m.TextBoundsExemptions = append(m.TextBoundsExemptions, TextBoundsExemption{2, "Chapter"})
	r, err = Verify(context.Background(), file, m)
	if err != nil || !r.Passed || r.TextBoundsExempted != 2 {
		t.Fatal(r, err)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err != nil {
		t.Fatal(err)
	}
	r.Expectations.TextBoundsExemptions = nil
	if b, err = json.Marshal(r); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err == nil {
		t.Fatal("accepted exempted words without exemptions")
	}
}

func TestInvalidTextBoundsExemptions(t *testing.T) {
	for _, x := range [][]TextBoundsExemption{
		{{0, "1"}}, {{3, "1"}}, {{1, ""}}, {{1, " 1"}}, {{1, "two words"}}, {{1, "1"}, {1, "1"}},
	} {
		if err := (Manifest{SchemaVersion: 1, Pages: 2, TextBoundsExemptions: x}).Validate(); err == nil {
			t.Errorf("accepted invalid exemption %v", x)
		}
	}
	if err := (Manifest{SchemaVersion: 1, Pages: 2, TextBoundsExemptions: []TextBoundsExemption{{1, "1"}, {2, "1"}}}).Validate(); err != nil {
		t.Error(err)
	}
}

// blankPageFixture has one text page followed by n pages without content
// streams, like intentionally blank versos before recto openers.
func blankPageFixture(t *testing.T, blank int) string {
	t.Helper()
	kids := []string{"3 0 R"}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
	}
	content := "BT /F1 18 Tf 40 100 Td (Chapter one) Tj ET"
	objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content), "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := 0; i < blank; i++ {
		objects = append(objects, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Resources << >> >>")
		kids = append(kids, fmt.Sprintf("%d 0 R", len(objects)))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids))
	return writePDF(t, objects)
}

func TestBlankPages(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	file := blankPageFixture(t, 2)
	r, err := Verify(context.Background(), file, Manifest{SchemaVersion: 1, Pages: 3})
	if err != nil || !r.Passed || r.EmptyPageDiagnostics != 2 || fmt.Sprint(r.WordsPerPage) != "[2 0 0]" {
		t.Fatal(r, err)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err != nil {
		t.Fatal(err)
	}
	// A word-count expectation still flags the blank pages through the normal rule.
	r, err = Verify(context.Background(), file, Manifest{SchemaVersion: 1, Pages: 3, MinWords: 1})
	if err != nil || r.Passed || len(r.Findings) != 2 || r.Findings[0].Rule != "text-count" {
		t.Fatal(r, err)
	}
	// Report decoding rejects more empty-page diagnostics than empty pages.
	r.EmptyPageDiagnostics = 3
	if b, err = json.Marshal(r); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err == nil {
		t.Fatal("accepted unexplained empty-page diagnostics")
	}
	// Edition comparison reads the same extraction.
	c, err := Compare(context.Background(), file, blankPageFixture(t, 2), "edition")
	if err != nil || !c.Passed {
		t.Fatal(c, err)
	}
}

func TestEmptyPageDiagnosticMatching(t *testing.T) {
	both := diagnosticPolicy{longNames: true, emptyPages: true}
	for _, tc := range []struct {
		stderr string
		policy diagnosticPolicy
		ok     bool
		empty  int
	}{
		{"no word list\nno word list\n", diagnosticPolicy{emptyPages: true}, true, 2},
		{"no word list\n", diagnosticPolicy{}, false, 0},
		{"no word list\n", diagnosticPolicy{longNames: true}, false, 0},
		{"no word list\nSyntax Error: Invalid XRef\n", both, false, 0},
		{"no word list here\n", both, false, 0},
		{" no word list\n", both, false, 0},
		{"\n\n", both, false, 0},
		{"no word list\r\nSyntax Error (9): Warning: name token is longer than what the specification says it can be\n", both, true, 1},
	} {
		c, ok := classifyDiagnostics(tc.stderr, tc.policy)
		if ok != tc.ok || c.emptyPages != tc.empty {
			t.Errorf("%q %+v: got %+v %v", tc.stderr, tc.policy, c, ok)
		}
	}
}

// replacementFixture shows one intentional U+FFFD: code 128 maps to the glyph
// name uniFFFD, which Poppler extracts as the replacement character.
func replacementFixture(t *testing.T) string {
	t.Helper()
	content := `BT /F1 12 Tf 30 150 Td (Shown as \200, for invalid input.) Tj ET`
	return writePDF(t, []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding << /Type /Encoding /Differences [128 /uniFFFD] >> >>",
	})
}

func TestReplacementCharacterExemptions(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	file := replacementFixture(t)
	m := Manifest{SchemaVersion: 1, Pages: 1}
	r, err := Verify(context.Background(), file, m)
	if err != nil || r.Passed || len(r.Findings) != 1 || r.Findings[0].Rule != "replacement-character" {
		t.Fatal("unexempted replacement character must fail:", r, err)
	}
	m.ReplacementCharacterExemptions = []TextBoundsExemption{{1, "�,"}}
	r, err = Verify(context.Background(), file, m)
	if err != nil || !r.Passed || r.ReplacementCharactersExempted != 1 {
		t.Fatal(r, err)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err != nil {
		t.Fatal(err)
	}
	r.Expectations.ReplacementCharacterExemptions = nil
	if b, err = json.Marshal(r); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeReport(b); err == nil {
		t.Fatal("accepted exempted replacement characters without exemptions")
	}
	// An exemption for different text, or another page, does not apply.
	m.ReplacementCharacterExemptions = []TextBoundsExemption{{1, "�"}}
	if r, err = Verify(context.Background(), file, m); err != nil || r.Passed {
		t.Fatal("non-matching exemption excused the character:", r, err)
	}
	for _, bad := range [][]TextBoundsExemption{{{1, "plain"}}, {{0, "�"}}, {{2, "�"}}, {{1, "a �"}}, {{1, "�"}, {1, "�"}}} {
		if err := (Manifest{SchemaVersion: 1, Pages: 1, ReplacementCharacterExemptions: bad}).Validate(); err == nil {
			t.Errorf("accepted invalid exemption %q", bad)
		}
	}
}
