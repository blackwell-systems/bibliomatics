package units

import (
	"slices"
	"testing"
)

// build is a synthetic passing manifest: units of the given kept page
// counts and prints, one after another (a recto break's blank verso is a
// kept page of the unit before), with one folio sheet and an appearance
// "dark".
func build(sheet string, units ...UnitRecord) *Manifest {
	m := &Manifest{Passed: true, FolioSheet: &UnitRecord{Name: "folios", PDFSHA256: sheet}}
	page := 1
	for _, u := range units {
		u.Start = page
		if u.Prints == nil {
			u.Prints = map[string]string{"dark": "dark-" + u.PDFSHA256}
		}
		m.Units = append(m.Units, u)
		page += u.Pages
	}
	m.Pages = page - 1
	m.Appearances = []AppearanceRecord{{Name: "dark", Pages: m.Pages, FolioSheetSHA256: "dark-" + sheet}}
	return m
}

func unit(name, sha string, pages int, unnumbered ...int) UnitRecord {
	return UnitRecord{Name: name, PDFSHA256: sha, Pages: pages, Unnumbered: unnumbered}
}

func TestTargetedPages(t *testing.T) {
	base := build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2))
	// a: 1-4, b: 5-8, c: 9-10 (10 pages).
	for _, c := range []struct {
		name       string
		cur        *Manifest
		prev       *Manifest
		appearance string
		pages      []int
		reasons    []string
	}{
		{"unchanged rebuild", build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2)), base, "", []int{}, nil},
		{"no previous build", base, nil, "", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []string{ReasonNoPrevious}},
		{"one unit re-rendered", build("s1", unit("a", "a1", 4, 1), unit("b", "b2", 4), unit("c", "c1", 2)), base, "",
			[]int{5, 6, 7, 8}, []string{ReasonUnitPrint}},
		{"a unit grows by two pages: every later page", build("s1", unit("a", "a1", 4, 1), unit("b", "b2", 6), unit("c", "c1", 2)), base, "",
			// a 1-4, b 5-10, c 11-12.
			[]int{5, 6, 7, 8, 9, 10, 11, 12}, []string{ReasonUnitPrint, ReasonMoved, ReasonBeyond}},
		{"a page no unit holds is targeted", func() *Manifest {
			m := build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2))
			m.Units[2].Start, m.Pages = 10, 11 // page 9 held by no unit
			m.Appearances[0].Pages = 11
			return m
		}(), base, "", []int{9, 10, 11}, []string{ReasonUncovered, ReasonMoved, ReasonBeyond}},
		{"the folio sheet changed", build("s2", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2)), base, "",
			[]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []string{ReasonFolioSheet}},
		{"a folio suppressed", build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4, 2), unit("c", "c1", 2)), base, "",
			[]int{6}, []string{ReasonFolioStamp}},
		{"a shorter build", build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4)), base, "", []int{}, nil},
		{"appearance print changed", func() *Manifest {
			m := build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2))
			m.Units[2].Prints["dark"] = "dark-c2"
			return m
		}(), base, "dark", []int{9, 10}, []string{ReasonUnitPrint}},
		{"primary unchanged when only the appearance changed", func() *Manifest {
			m := build("s1", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c1", 2))
			m.Units[2].Prints["dark"] = "dark-c2"
			return m
		}(), base, "", []int{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := TargetedPages(c.cur, c.prev, c.appearance)
			if err != nil {
				t.Fatal(err)
			}
			if s.Scope != "targeted" || !slices.Equal(s.Pages, c.pages) {
				t.Fatalf("pages %v, want %v (%+v)", s.Pages, c.pages, s.Ranges)
			}
			var reasons []string
			covered := 0
			for _, r := range s.Ranges {
				if len(reasons) == 0 || reasons[len(reasons)-1] != r.Reason {
					reasons = append(reasons, r.Reason)
				}
				covered += r.Last - r.First + 1
			}
			if !slices.Equal(reasons, c.reasons) || covered != len(s.Pages) {
				t.Fatalf("ranges %+v, want reasons %v", s.Ranges, c.reasons)
			}
		})
	}
	// Refusals: a failed previous build, a missing appearance, overlapping units.
	failed := build("s1", unit("a", "a1", 3))
	failed.Passed = false
	if _, err := TargetedPages(base, failed, ""); err == nil {
		t.Fatal("targeted against a failed build")
	}
	if _, err := TargetedPages(base, nil, "sepia"); err == nil {
		t.Fatal("accepted an unknown appearance")
	}
	bad := build("s1", unit("a", "a1", 3), unit("b", "b1", 4))
	bad.Units[1].Start = 2
	if _, err := TargetedPages(bad, nil, ""); err == nil {
		t.Fatal("accepted overlapping units")
	}
}

// chunks gives a build's folio sheet (and its appearance's) chunk records
// of size pages each.
func chunks(m *Manifest, size int, shas ...string) *Manifest {
	m.FolioSheet.Chunks, m.FolioSheet.ChunkPages = shas, size
	dark := make([]string, len(shas))
	for i, s := range shas {
		dark[i] = "dark-" + s
	}
	m.Appearances[0].FolioSheetChunks, m.Appearances[0].FolioChunkPages = dark, size
	return m
}

func TestTargetedPagesFolioChunks(t *testing.T) {
	// Twelve pages: a 1-4 (page 1 unnumbered), b 5-8, c 9-12; sheet chunks
	// of 4 pages.
	units := func(c string) []UnitRecord {
		return []UnitRecord{unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", c, 4)}
	}
	base := chunks(build("s1", units("c1")...), 4, "k0", "k1", "k2")
	for _, c := range []struct {
		name       string
		cur        *Manifest
		appearance string
		pages      []int
		reasons    []string
	}{
		{"one chunk changed: only its pages", chunks(build("s2", units("c1")...), 4, "k0", "k1x", "k2"), "", []int{5, 6, 7, 8}, []string{ReasonFolioSheet}},
		{"same per appearance", chunks(build("s2", units("c1")...), 4, "k0", "k1x", "k2"), "dark", []int{5, 6, 7, 8}, []string{ReasonFolioSheet}},
		{"a changed chunk over an unnumbered page leaves it", chunks(build("s2", units("c1")...), 4, "k0x", "k1", "k2"), "", []int{2, 3, 4}, []string{ReasonFolioSheet}},
		{"a new chunk for new pages", chunks(build("s2", unit("a", "a1", 4, 1), unit("b", "b1", 4), unit("c", "c2", 6)), 4, "k0", "k1", "k2", "k3"), "",
			[]int{9, 10, 11, 12, 13, 14}, []string{ReasonUnitPrint, ReasonBeyond}},
		{"a changed chunk size: every page", chunks(build("s2", units("c1")...), 8, "m0", "m1"), "", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, []string{ReasonFolioSheet}},
		{"chunks unrecorded in one build: every page", build("s2", units("c1")...), "", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, []string{ReasonFolioSheet}},
		{"a missing chunk: its pages and those after", chunks(build("s2", units("c1")...), 4, "k0", "k1"), "", []int{9, 10, 11, 12}, []string{ReasonFolioSheet}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := TargetedPages(c.cur, base, c.appearance)
			if err != nil {
				t.Fatal(err)
			}
			var reasons []string
			for _, r := range s.Ranges {
				if len(reasons) == 0 || reasons[len(reasons)-1] != r.Reason {
					reasons = append(reasons, r.Reason)
				}
			}
			if !slices.Equal(s.Pages, c.pages) || !slices.Equal(reasons, c.reasons) {
				t.Fatalf("pages %v reasons %v, want %v %v", s.Pages, reasons, c.pages, c.reasons)
			}
		})
	}
}
