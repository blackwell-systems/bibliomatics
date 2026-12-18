package pdfverify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// outlinedPDF is a two-page PDF with an outline (One, with a child One a,
// and Two, which targets a named destination), a language and viewer
// preferences; edit changes object bodies by index (1-based).
func outlinedPDF(t *testing.T, edit map[int]string) string {
	t.Helper()
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Outlines 8 0 R /Lang (en) /ViewerPreferences << /DisplayDocTitle true >> /Names << /Dests << /Names [(chapter-one) [3 0 R /XYZ 0 400 null]] >> >> >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 5 0 R >> >> /Contents 6 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 5 0 R >> >> /Contents 7 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	for _, content := range []string{"BT /F1 12 Tf 30 350 Td (Chapter one) Tj ET", "BT /F1 12 Tf 30 350 Td (Chapter two) Tj ET"} {
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	objects = append(objects,
		"<< /Type /Outlines /First 9 0 R /Last 10 0 R /Count 3 >>",
		"<< /Title (One) /Parent 8 0 R /Next 10 0 R /Dest [3 0 R /XYZ 0 400 null] /First 11 0 R /Last 11 0 R /Count 1 >>",
		"<< /Title (Two) /Parent 8 0 R /Prev 9 0 R /Dest (chapter-one) >>",
		"<< /Title (One a) /Parent 9 0 R /Dest [4 0 R /Fit] >>",
	)
	for i, body := range edit {
		objects[i-1] = body
	}
	return writePDF(t, objects)
}

func TestEditionComparesOutlineAndCatalog(t *testing.T) {
	for _, tool := range []string{"pdfinfo", "pdftotext", "qpdf"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip(tool + " unavailable")
		}
	}
	ctx := context.Background()
	ref := outlinedPDF(t, nil)
	if r, err := Compare(ctx, ref, outlinedPDF(t, nil), "edition"); err != nil || !r.Passed {
		t.Fatalf("equal outlines: %+v %v", r.Findings, err)
	}
	catalog := "<< /Type /Catalog /Pages 2 0 R /Outlines 8 0 R /Lang (en) /ViewerPreferences << /DisplayDocTitle true >> /Names << /Dests << /Names [(chapter-one) [3 0 R /XYZ 0 400 null]] >> >> >>"
	for name, c := range map[string]struct {
		edit map[int]string
		rule string
		text string
	}{
		"missing outline": {map[int]string{1: strings.Replace(catalog, "/Outlines 8 0 R ", "", 1)}, "outline", "has 2 entries against 0"},
		"changed title":   {map[int]string{10: "<< /Title (Too) /Parent 8 0 R /Prev 9 0 R /Dest (chapter-one) >>"}, "outline", `title "Two" against "Too"`},
		"changed nesting": {map[int]string{
			9:  "<< /Title (One) /Parent 8 0 R /Next 10 0 R /Dest [3 0 R /XYZ 0 400 null] >>",
			10: "<< /Title (Two) /Parent 8 0 R /Prev 9 0 R /Dest (chapter-one) /First 11 0 R /Last 11 0 R /Count 1 >>",
			11: "<< /Title (One a) /Parent 10 0 R /Dest [4 0 R /Fit] >>"}, "outline", "under 1 has 1 entries against 0"},
		"changed page target":  {map[int]string{11: "<< /Title (One a) /Parent 9 0 R /Dest [3 0 R /Fit] >>"}, "outline", "target page 2"},
		"changed named target": {map[int]string{10: "<< /Title (Two) /Parent 8 0 R /Prev 9 0 R /Dest (chapter-two) >>"}, "outline", `target page 1 ["/XYZ",0,400,null] against`},
		"missing language":     {map[int]string{1: strings.Replace(catalog, "/Lang (en) ", "", 1)}, "catalog", "/Lang"},
		"other viewer preferences": {map[int]string{1: strings.Replace(catalog, "/DisplayDocTitle true", "/DisplayDocTitle false", 1)},
			"catalog", "/ViewerPreferences"},
		"page labels": {map[int]string{1: strings.Replace(catalog, "/Lang (en)", "/Lang (en) /PageLabels << /Nums [0 << /S /D >>] >>", 1)},
			"catalog", "/PageLabels"},
	} {
		r, err := Compare(ctx, ref, outlinedPDF(t, c.edit), "edition")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found := false
		for _, f := range r.Findings {
			if f.Rule == c.rule && strings.Contains(f.Message, c.text) {
				found = true
			}
		}
		if r.Passed || !found {
			t.Fatalf("%s: want a %s finding with %q, got %+v", name, c.rule, c.text, r.Findings)
		}
	}
	// Bytes mode reads no outline evidence and is unchanged.
	if r, err := Compare(ctx, ref, outlinedPDF(t, nil), "bytes"); err != nil || r.Reference.Reading != nil {
		t.Fatalf("%+v %v", r, err)
	}
}
