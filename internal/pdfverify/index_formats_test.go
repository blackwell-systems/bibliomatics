package pdfverify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestConfiguredIndexRows(t *testing.T) {
	e := IndexEntry{Term: "Widgets", Separator: ":", ReferenceLabel: "p.", AllowWrapped: true}
	for _, text := range []string{
		"Widgets: p. 5, p. 6\nOther: p. 3",
		"Widgets: p. 5,\n  p. 6\nOther: p. 3",
		"Widgets: p. 5, p.\n  6",
		"Widgets: p. 5\n  , p. 6",
	} {
		got, err := parseConfiguredRow(text, e)
		if err != nil || !slices.Equal(got, []int{5, 6}) {
			t.Fatalf("%q: %v %v", text, got, err)
		}
	}
	for _, text := range []string{
		"Widgets: p. 5,\n\np. 6",
		"Widgets: p. 5,\nOther: p. 6",
		"Widgets: p. 5, 6",
		"Widgets: p. 5\np. 6",
		"Widgets: p. 0",
		"Widgets: p. 5\nWidgets: p. 6",
		"Widgets: p. 5, p. 6-9",
		"Widgetsmith: p. 5, p. 6",
	} {
		if _, err := parseConfiguredRow(text, e); err == nil {
			t.Fatalf("accepted %q", text)
		}
	}
	e.AllowWrapped = false
	if _, err := parseConfiguredRow("Widgets: p. 5,\np. 6", e); err == nil {
		t.Fatal("accepted wrap without opt-in")
	}
}

func TestSourceAnchorResolution(t *testing.T) {
	const prefix = "viv-id-http:003a:002f:002flocalhost:003a13000:002f_preview-987:002ehtml:0023"
	p := PrintIndex{FirstNumberedPage: 1, FirstLabel: 1, DestinationMode: "source-anchor"}
	e := IndexEntry{Destinations: []string{"widgets-intro", "widgets-cost"}}
	dests := map[string]int{prefix + "widgets-intro": 2, prefix + "widgets-cost": 3, "other-widgets-intro": 1}
	want, names, err := resolveLabels(p, e, dests, destinationLookup(p, dests))
	if err != nil || !slices.Equal(want, []int{2, 3}) || !slices.Equal(names, []string{prefix + "widgets-intro", prefix + "widgets-cost"}) {
		t.Fatal(want, names, err)
	}
	dests["widgets-intro"] = 2
	if _, _, err := resolveLabels(p, e, dests, destinationLookup(p, dests)); err == nil {
		t.Fatal("ambiguous same-page destinations accepted")
	}
	delete(dests, "widgets-intro")
	delete(dests, prefix+"widgets-intro")
	if _, _, err := resolveLabels(p, e, dests, destinationLookup(p, dests)); err == nil {
		t.Fatal("suffix match accepted")
	}
}

func TestIndexReportPolicies(t *testing.T) {
	p := &PrintIndex{FirstNumberedPage: 1, FirstLabel: 1, RequireAscending: true, DestinationMode: "source-anchor",
		Entries: []IndexEntry{{Page: 3, Term: "Widgets", Destinations: []string{"a", "b"}}}}
	r := Report{SchemaVersion: 1, PDFSHA256: strings.Repeat("0", 64),
		Expectations: Manifest{SchemaVersion: 1, PrintIndex: p},
		Pages:        3, Destinations: map[string]int{"a": 1, "b": 2}, WordsPerPage: []int{1, 1, 1}, Findings: []Finding{}, Passed: true,
		Index: []IndexResult{{Page: 3, Term: "Widgets", Expected: []int{1, 2}, Actual: []int{1, 2}, ResolvedDestinations: []string{"a", "b"}, Passed: true}}}
	check := func(ok bool) {
		t.Helper()
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		_, err = DecodeReport(data)
		if (err == nil) != ok {
			t.Fatalf("expected accepted=%v, got %v", ok, err)
		}
	}
	check(true)
	r.Index[0].ResolvedDestinations = []string{"a", "a"}
	check(false)
	r.Index[0].ResolvedDestinations = []string{"a", "b"}
	r.Destinations["a"], r.Destinations["b"] = 2, 1
	r.Index[0].Expected, r.Index[0].Actual = []int{2, 1}, []int{2, 1}
	check(false)
	p.RequireAscending = false
	check(true)
}

func TestRealConfiguredIndex(t *testing.T) {
	for _, tool := range []string{"pdfinfo", "pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	const prefix = "viv-id-http:003a:002f:002flocalhost:003a13000:002f_preview-987:002ehtml:0023"
	makePDF := func(first, second int) string {
		objects := []string{
			"<< /Type /Catalog /Pages 2 0 R /Names << /Dests << /Names [(" + prefix + "cost) [4 0 R /Fit] (" + prefix + "intro) [3 0 R /Fit]] >> >> >>",
			"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 7 0 R >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 8 0 R >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 9 0 R >>",
			"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		}
		for _, content := range []string{
			"BT /F1 12 Tf 30 350 Td (Widgets intro) Tj ET",
			"BT /F1 12 Tf 30 350 Td (Widgets cost) Tj ET",
			fmt.Sprintf("BT /F1 12 Tf 20 350 Td (Widgets: p. %d,) Tj 0 -14 Td (p. %d) Tj ET BT /F1 12 Tf 170 350 Td (Other: p. 6) Tj ET", first, second),
		} {
			objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
		}
		return writePDF(t, objects)
	}
	p := &PrintIndex{FirstNumberedPage: 1, FirstLabel: 5, DestinationMode: "source-anchor", RequireAscending: true,
		Columns: []IndexColumn{{X: 0, Width: 150}, {X: 150, Width: 150}},
		Entries: []IndexEntry{
			{Page: 3, Term: "Widgets", Separator: ":", ReferenceLabel: "p.", AllowWrapped: true, Destinations: []string{"intro", "cost"}},
			{Page: 3, Column: 1, Term: "Other", Separator: ":", ReferenceLabel: "p.", Destinations: []string{"cost"}},
		}}
	m := Manifest{SchemaVersion: 1, Pages: 3, PrintIndex: p}
	r, err := Verify(context.Background(), makePDF(5, 6), m)
	if err != nil || !r.Passed || !slices.Equal(r.Index[0].ResolvedDestinations, []string{prefix + "intro", prefix + "cost"}) {
		t.Fatal(r, err)
	}
	p.Entries[0].Destinations = []string{"cost", "intro"}
	r, err = Verify(context.Background(), makePDF(6, 5), m)
	if err != nil || r.Passed || len(r.Findings) != 1 || r.Findings[0].Rule != "print-index-order" {
		t.Fatal(r, err)
	}
	p.RequireAscending = false
	r, err = Verify(context.Background(), makePDF(6, 5), m)
	if err != nil || !r.Passed {
		t.Fatal(r, err)
	}
}
