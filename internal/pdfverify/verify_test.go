package pdfverify

import (
	"context"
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
