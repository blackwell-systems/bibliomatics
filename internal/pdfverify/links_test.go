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

func linkedFixture(t *testing.T, bad bool) string {
	t.Helper()
	dest := "(chapter-one)"
	row := "Alpha, 5, 6, 6"
	if bad {
		dest = "(absent)"
		row = "Alpha, 5, 7, 6"
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Names << /Dests << /Names [(chapter-one) [3 0 R /Fit] (chapter-two) [4 0 R /Fit]] >> >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 7 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 8 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 9 0 R /Annots 10 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	for _, content := range []string{"BT /F1 12 Tf 30 350 Td (Chapter one) Tj ET", "BT /F1 12 Tf 30 350 Td (Chapter two) Tj ET", "BT /F1 12 Tf 30 350 Td (" + row + ") Tj ET BT /F1 12 Tf 170 350 Td (Beta, 6) Tj ET"} {
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	objects = append(objects,
		"[11 0 R 12 0 R 13 0 R]",
		"<< /Type /Annot /Subtype /Link /Rect [30 345 60 365] /Dest "+dest+" >>",
		"<< /Type /Annot /Subtype /Link /Rect [65 345 85 365] /A << /S /GoTo /D [4 0 R /Fit] >> >>",
		"<< /Type /Annot /Subtype /Link /Rect [90 345 110 365] /A << /S /URI /URI (https://example.invalid) >> >>",
	)
	return writePDF(t, objects)
}

func TestRealLinksAndIndex(t *testing.T) {
	for _, tool := range []string{"pdfinfo", "pdftotext", "pdffonts", "qpdf"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("PDF verification tools unavailable")
		}
	}
	m := Manifest{SchemaVersion: 1, Pages: 3, InternalLinks: true, MinInternalLinks: 2,
		PrintIndex: &PrintIndex{FirstNumberedPage: 1, FirstLabel: 5,
			Columns: []IndexColumn{{X: 0, Width: 150}, {X: 150, Width: 150}}, Entries: []IndexEntry{{Page: 3, Term: "Alpha", Destinations: []string{"chapter-one", "chapter-two", "chapter-two"}}, {Page: 3, Column: 1, Term: "Beta", Destinations: []string{"chapter-two"}}}}}
	r, err := Verify(context.Background(), linkedFixture(t, false), m)
	if err != nil || !r.Passed || r.Links == nil || r.Links.Internal != 2 || r.Links.External != 1 || r.Links.Invalid != 0 || len(r.Index) != 2 || !r.Index[0].Passed || !r.Index[1].Passed {
		t.Fatal(r, err)
	}
	path := filepath.Join(t.TempDir(), "report.json")
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReport(path); err != nil {
		t.Fatal(err)
	}
	r, err = Verify(context.Background(), linkedFixture(t, true), m)
	if err != nil || r.Passed || r.Links.Invalid != 1 || r.Index[0].Passed {
		t.Fatal(r, err)
	}
	rules := map[string]bool{}
	for _, f := range r.Findings {
		rules[f.Rule] = true
	}
	for _, rule := range []string{"internal-link", "internal-link-count", "print-index"} {
		if !rules[rule] {
			t.Fatal("missing finding", rule, r)
		}
	}
}

func TestIndexRows(t *testing.T) {
	for _, s := range []string{"Alpha 5–7", "Alpha 5, 6 Beta 7", "Alpha 5\nAlpha 6", "Alpha 0", "Alpha 5, x", "Other Alpha 5", "Alpha, 5, 6 Beta 7", "Alpha,, 5", "Alpha, 5\nAlpha 6"} {
		if _, err := parseIndexRow(s, "Alpha"); err == nil {
			t.Fatal("accepted ambiguous or malformed row", s)
		}
	}
	for _, row := range []string{"Alpha   5,  6", "Alpha, 5, 6", "Alpha,5,6"} {
		if actual, err := parseIndexRow("Other 1\n  "+row+"\n", "Alpha"); err != nil || len(actual) != 2 || actual[0] != 5 || actual[1] != 6 {
			t.Fatal(actual, err)
		}
	}
}

func TestObjectGraph(t *testing.T) {
	objects := map[string]pdfObject{"obj:1 0 R": {Value: "2 0 R"}, "obj:2 0 R": {Value: "1 0 R"}}
	if _, err := dereference("1 0 R", objects); err == nil {
		t.Fatal("accepted cycle")
	}
	for _, data := range []string{
		`{"version":1,"pages":[],"qpdf":[]}`,
		`{"version":2,"pages":[{"object":"1 0 R"}],"qpdf":[{},{"obj:1 0 R":{"value":{"/Annots":4}}}]}`,
	} {
		r := Report{Pages: 1}
		if err := r.inspectLinks([]byte(data), 0); err == nil {
			t.Fatal("accepted malformed qpdf JSON")
		}
	}
	r := Report{Pages: 1, Destinations: map[string]int{}}
	if err := r.inspectLinks([]byte(`{"version":2,"pages":[{"object":"1 0 R"}],"qpdf":[{},{"obj:1 0 R":{"value":{"/Annots":[{"/Subtype":"/Link","/Dest":["9 0 R","/Fit"]}]}}}]}`), 0); err != nil || r.Links.Invalid != 1 || !strings.Contains(r.Findings[0].Message, "invalid explicit destination") {
		t.Fatal(r, err)
	}
}
