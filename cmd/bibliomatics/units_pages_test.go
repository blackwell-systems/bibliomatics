package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/units"
	"github.com/blackwell-systems/bibliomatics/internal/visual"
)

// units pages writes a selection that visual --pages reads back.
func TestUnitsPagesCommand(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, m units.Manifest) string {
		b, _ := json.Marshal(m)
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sheet := &units.UnitRecord{Name: "folios", PDFSHA256: "s"}
	prev := write("prev.json", units.Manifest{Passed: true, Pages: 4, FolioSheet: sheet, Units: []units.UnitRecord{
		{Name: "a", Start: 1, Pages: 2, PDFSHA256: "a1"}, {Name: "b", Start: 3, Pages: 2, PDFSHA256: "b1"}}})
	cur := write("cur.json", units.Manifest{Passed: true, Pages: 4, FolioSheet: sheet, Units: []units.UnitRecord{
		{Name: "a", Start: 1, Pages: 2, PDFSHA256: "a1"}, {Name: "b", Start: 3, Pages: 2, PDFSHA256: "b2"}}})
	sel := filepath.Join(dir, "pages.json")
	var out, errOut bytes.Buffer
	if code := unitsCommand([]string{"pages", "--manifest", cur, "--previous", prev, "--out", sel}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var set units.PageSet
	if err := json.Unmarshal(out.Bytes(), &set); err != nil || set.ManifestSHA256 == "" || set.PreviousManifestSHA256 == "" {
		t.Fatalf("%s %v", out.String(), err)
	}
	pages, err := visual.ReadPages(sel)
	if err != nil || !slices.Equal(pages, []int{3, 4}) {
		t.Fatalf("visual reads %v %v", pages, err)
	}
	if code := unitsCommand([]string{"pages"}, &out, &errOut); code != 2 {
		t.Fatalf("missing --manifest: exit %d", code)
	}
}
