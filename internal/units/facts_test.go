package units

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUnitFactsReuseAndRederive(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	pdf := filepath.Join(dir, "a.pdf")
	unitPDF(t, pdf, 2, "a.html", 3, 2, "", false)
	qpdf, err := qpdfVersion()
	if err != nil {
		t.Fatal(err)
	}
	first, reused, err := loadUnitFacts(pdf, qpdf)
	if err != nil || reused {
		t.Fatalf("first read: reused=%v err=%v", reused, err)
	}
	g, err := loadGraph(pdf)
	if err != nil {
		t.Fatal(err)
	}
	dests, err := unitDestinations(g)
	if err != nil {
		t.Fatal(err)
	}
	if first.Pages != len(g.pages) || len(first.Destinations) != len(dests) {
		t.Fatalf("facts %+v differ from the PDF (%d pages, %d destinations)", first, len(g.pages), len(dests))
	}
	for name, d := range dests {
		if first.Destinations[name] != d.page {
			t.Fatalf("destination %s: page %d, PDF %d", name, first.Destinations[name], d.page)
		}
	}
	if _, reused, err := loadUnitFacts(pdf, qpdf); err != nil || !reused {
		t.Fatalf("unchanged PDF: reused=%v err=%v", reused, err)
	}
	// Another qpdf, another schema or a damaged record: derived again.
	if _, reused, err := loadUnitFacts(pdf, qpdf+" other"); err != nil || reused {
		t.Fatalf("other qpdf: reused=%v err=%v", reused, err)
	}
	var rec map[string]any
	b, _ := os.ReadFile(factsPath(pdf))
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	rec["schema_version"] = 99
	b, _ = json.Marshal(rec)
	if err := os.WriteFile(factsPath(pdf), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, reused, err := loadUnitFacts(pdf, qpdf); err != nil || reused {
		t.Fatalf("other schema: reused=%v err=%v", reused, err)
	}
	if err := os.WriteFile(factsPath(pdf), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, reused, err := loadUnitFacts(pdf, qpdf); err != nil || reused {
		t.Fatalf("damaged record: reused=%v err=%v", reused, err)
	}
	// A different PDF at the same path (its digest changes): derived again.
	unitPDF(t, pdf, 2, "a.html", 4, 3, "", false)
	again, reused, err := loadUnitFacts(pdf, qpdf)
	if err != nil || reused || again.Pages != 4 {
		t.Fatalf("changed PDF: %+v reused=%v err=%v", again, reused, err)
	}
}
