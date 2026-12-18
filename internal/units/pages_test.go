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
