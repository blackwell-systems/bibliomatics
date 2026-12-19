package units

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// assembledFixture assembles two synthetic units (4 pages) for check tests.
func assembledFixture(t *testing.T) string {
	t.Helper()
	requireQPDF(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")
	unitPDF(t, a, 2, "a.html", 3, 2, "http://localhost:2/vivliostyle/b.html#b0", true)
	unitPDF(t, b, 3, "b.html", 2, 2, "", false)
	out := filepath.Join(dir, "out.pdf")
	if _, err := Assemble([]AssemblyUnit{{PDF: a, Document: "a.html", Pages: 2}, {PDF: b, Document: "b.html", Pages: 2}},
		out, "http://localhost:9/vivliostyle/book.html", dir, true); err != nil {
		t.Fatal(err)
	}
	return out
}

// withoutStructParents writes a copy of pdf whose page (0-based) has no
// /StructParents, so its marked content no longer resolves.
func withoutStructParents(t *testing.T, pdf string, page int) string {
	t.Helper()
	g, err := loadGraph(pdf)
	if err != nil {
		t.Fatal(err)
	}
	ref := g.pages[page]
	p := clone(g.getDict(ref)).(dict)
	delete(p, "/StructParents")
	update := filepath.Join(filepath.Dir(pdf), "update.json")
	b, _ := json.Marshal(dict{"qpdf": []any{g.header, dict{"obj:" + ref: dict{"value": p}}}})
	if err := os.WriteFile(update, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out := strings.TrimSuffix(pdf, ".pdf") + "-broken.pdf"
	if b, err := exec.Command("qpdf", pdf, "--update-from-json="+update, out).CombinedOutput(); err != nil {
		t.Fatalf("qpdf: %v %s", err, b)
	}
	return out
}

func TestScopedStructureCheck(t *testing.T) {
	out := assembledFixture(t)
	full, err := CheckTags(out)
	if err != nil || !full.Passed || full.MarkedContent == 0 {
		t.Fatalf("full: %+v %v", full, err)
	}
	all, err := checkTags(out, map[int]bool{0: true, 1: true, 2: true, 3: true})
	if err != nil || !reflect.DeepEqual(full, all) {
		t.Fatalf("scope of every page differs from the full check:\n%+v\n%+v", full, all)
	}
	none, err := checkTags(out, map[int]bool{})
	if err != nil || !none.Passed || none.MarkedContent != 0 || none.Elements != full.Elements || !reflect.DeepEqual(none.Roles, full.Roles) {
		t.Fatalf("empty scope: %+v %v", none, err)
	}
	// A fault on page 3: found by the full check and by a scope holding the
	// page, not by one that leaves it out.
	broken := withoutStructParents(t, out, 2)
	if r, _ := CheckTags(broken); r.Passed || !strings.Contains(strings.Join(r.Findings, " "), "page 3") {
		t.Fatalf("full check missed the fault: %+v", r)
	}
	if r, _ := checkTags(broken, map[int]bool{2: true}); r.Passed {
		t.Fatalf("a scope holding page 3 missed the fault: %+v", r)
	}
	if r, _ := checkTags(broken, map[int]bool{0: true, 1: true}); !r.Passed {
		t.Fatalf("a scope without page 3 reported %v", r.Findings)
	}
}

func TestChangedSelection(t *testing.T) {
	prev := build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2))
	prev.FolioSheet.Chunks, prev.FolioSheet.ChunkPages = []string{"k0"}, 128
	allowed := []int{1, 2, 3}
	sheet := &UnitRecord{Name: "folios", PDFSHA256: "s1", Chunks: []string{"k0"}, ChunkPages: 128}
	// Unit b re-rendered at the same length: its pages, for every check.
	cur := build("s1", unit("a", "a1", 4, 1), unit("b", "b2", 4), unit("c", "c1", 2))
	sel, reason := changedSelection(cur, prev, sheet, "", 10, allowed)
	if sel == nil {
		t.Fatal(reason)
	}
	if got := ranges(sel.pages, 10); fmt.Sprint(got) != "[{5 8 }]" {
		t.Fatalf("pages %v", got)
	}
	if got := ranges(sel.text, 10); fmt.Sprint(got) != "[{5 8 }]" || sel.allowed != 2 {
		t.Fatalf("text pages %v allowed %d", got, sel.allowed)
	}
	// Unit b grows: later pages move (folios and marked content checked),
	// but unit c's text is unchanged.
	cur = build("s1", unit("a", "a1", 4, 1), unit("b", "b2", 6), unit("c", "c1", 2))
	sel, _ = changedSelection(cur, prev, sheet, "", 12, allowed)
	if got := ranges(sel.pages, 12); fmt.Sprint(got) != "[{5 12 }]" {
		t.Fatalf("pages %v", got)
	}
	if got := ranges(sel.text, 12); fmt.Sprint(got) != "[{5 10 }]" || sel.allowed != 2 {
		t.Fatalf("text pages %v allowed %d", got, sel.allowed)
	}
	// Per appearance: the appearance's prints decide.
	cur = build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2))
	cur.Units[2].Prints["dark"] = "dark-c2"
	darkSheet := &UnitRecord{Name: "folios", PDFSHA256: "dark-s1"}
	if sel, _ = changedSelection(cur, prev, darkSheet, "dark", 10, allowed); fmt.Sprint(ranges(sel.text, 10)) != "[{9 10 }]" {
		t.Fatalf("dark text pages %v", ranges(sel.text, 10))
	}
	// No previous passing build: check everything.
	failed := *prev
	failed.Passed = false
	if sel, reason = changedSelection(cur, &failed, sheet, "", 10, allowed); sel != nil || reason == "" {
		t.Fatal("selected pages against a failed build")
	}
	if sel, _ = changedSelection(cur, nil, sheet, "", 10, allowed); sel != nil {
		t.Fatal("selected pages without a previous build")
	}
}

// The folio check on selected pages: a page outside the selection is not
// read, one inside is.
func TestScopedFolioCheck(t *testing.T) {
	out := assembledFixture(t)
	if err := checkPrintedFoliosIn(out, out, 4, nil, map[int]bool{}); err != nil {
		t.Fatalf("empty selection: %v", err)
	}
	// The fixture pages print no folio: checked as stamped they fail.
	if err := checkPrintedFoliosIn(out, out, 4, []int{1, 2, 3, 4}, map[int]bool{2: true}); err == nil {
		t.Fatal("a selected page without its folio passed")
	}
}

func TestScopedChecksCap(t *testing.T) {
	for _, tc := range []struct {
		text, pages, total int
		want               scopedChecks
		full               []string
	}{
		{181, 1031, 2023, scopedChecks{placeholders: true}, []string{"folios", "structure"}},
		{4, 4, 2023, scopedChecks{true, true, true}, nil},
		{500, 500, 2000, scopedChecks{true, true, true}, nil}, // exactly at the limit stays scoped
		{501, 501, 2000, scopedChecks{}, []string{"placeholders", "folios", "structure"}},
		{0, 0, 0, scopedChecks{true, true, true}, nil},
	} {
		sc := scopedChecks{true, true, true}
		got := sc.cap(tc.text, tc.pages, tc.total)
		var names []string
		for _, f := range got {
			names = append(names, f.Check)
			if !strings.Contains(f.Reason, "pages is above 25%") {
				t.Errorf("reason %q", f.Reason)
			}
		}
		if sc != tc.want || strings.Join(names, ",") != strings.Join(tc.full, ",") {
			t.Errorf("%+v: got %+v %v", tc, sc, names)
		}
	}
}
