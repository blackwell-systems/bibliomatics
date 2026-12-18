package visual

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

// writePDF writes a PDF whose pages have the given MediaBox sizes and
// content streams.
func writePDF(t *testing.T, name string, pages [][3]string) string {
	t.Helper()
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", ""}
	var kids []string
	for i, p := range pages {
		page, content := 3+2*i, 4+2*i
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Contents %d 0 R >>", p[0], p[1], content),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(p[2]), p[2]))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func requirePoppler(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"pdftoppm", "pdfinfo"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
}

// The ranges method gives byte-identical reports to the legacy method,
// including pages with real differences: a one-color change and an
// antialiasing-level change (the same square moved by a fraction of a
// pixel), different page sizes and different page counts.
func TestRangesMatchLegacy(t *testing.T) {
	requirePoppler(t)
	square := func(x string, gray string) string {
		return fmt.Sprintf("%s %s 0.6 rg %s 20 40 40 re f 0 0 1 RG 2 w 5 5 m 90 70 l S", gray, gray, x)
	}
	ref := writePDF(t, "reference.pdf", [][3]string{
		{"100", "80", square("10", "0.2")},
		{"100", "80", square("10", "0.2")},
		{"100", "80", square("10.0", "0.2")},
		{"100", "80", square("10", "0.2")},
		{"100", "80", square("30", "0.5")},
	})
	cand := writePDF(t, "candidate.pdf", [][3]string{
		{"100", "80", square("10", "0.2")},   // identical
		{"100", "80", square("10", "0.25")},  // one color changed
		{"100", "80", square("10.3", "0.2")}, // moved by about 0.4 pixels at 96 dpi: antialiasing
		{"110", "80", square("10", "0.2")},   // another page size
		{"100", "80", square("30", "0.5")},
		{"100", "80", square("10", "0.2")}, // an extra page
	})
	for _, o := range []Options{{96, 0, 0}, {96, 12, 0}, {96, 0, 0.05}, {72, 3, 0.01}} {
		for _, size := range []int{1, 2, 32} {
			legacy, err := pdfsLegacy(context.Background(), ref, cand, o)
			if err != nil {
				t.Fatal(err)
			}
			ranges, err := pdfsByRange(context.Background(), ref, cand, o, size)
			if err != nil {
				t.Fatal(err)
			}
			a, _ := json.Marshal(legacy)
			b, _ := json.Marshal(ranges)
			if string(a) != string(b) {
				t.Fatalf("options %+v, range %d:\nlegacy %s\nranges %s", o, size, a, b)
			}
			if o == (Options{96, 0, 0}) && size == 32 {
				changed := func(i int) int {
					if legacy.Pages[i].ChangedPixels == nil {
						return -1
					}
					return *legacy.Pages[i].ChangedPixels
				}
				if changed(0) != 0 || changed(1) <= 0 || changed(2) <= 0 || changed(3) != -1 || legacy.Passed ||
					legacy.CandidatePages != 6 || len(legacy.Pages) != 5 {
					t.Fatalf("the fixture lacks its differences: %s", a)
				}
			}
		}
	}
	// Identical PDFs pass both ways.
	same, err := pdfsByRange(context.Background(), ref, ref, Options{96, 0, 0}, 2)
	if err != nil || !same.Passed {
		t.Fatalf("%+v %v", same, err)
	}
	if _, err := PDFsWith(context.Background(), ref, ref, Options{96, 0, 0}, "other"); err == nil {
		t.Fatal("an unknown method was accepted")
	}
}
