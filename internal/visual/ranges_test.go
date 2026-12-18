package visual

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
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

type memoryDigests struct {
	pages  map[int]PageDigest
	stores int
}

func (m *memoryDigests) Digests() (map[int]PageDigest, error) {
	out := map[int]PageDigest{}
	for k, v := range m.pages {
		out[k] = v
	}
	return out, nil
}

func (m *memoryDigests) Store(d map[int]PageDigest) error {
	m.stores++
	m.pages = d
	return nil
}

// With the reference's page digests, pages the candidate reproduces need no
// reference raster, and every report equals the uncached one: identical,
// with a one-color change, with an antialiasing change, other sizes and an
// extra page, and with a wrong stored digest.
func TestReferenceDigestsKeepReports(t *testing.T) {
	requirePoppler(t)
	square := func(x, gray string) string {
		return fmt.Sprintf("%s %s 0.6 rg %s 20 40 40 re f 0 0 1 RG 2 w 5 5 m 90 70 l S", gray, gray, x)
	}
	pages := func(edit map[int][3]string, extra bool) [][3]string {
		out := [][3]string{}
		for i := 0; i < 5; i++ {
			p := [3]string{"100", "80", square(strconv.Itoa(10+i), "0.2")}
			if e, ok := edit[i]; ok {
				p = e
			}
			out = append(out, p)
		}
		if extra {
			out = append(out, [3]string{"100", "80", square("10", "0.2")})
		}
		return out
	}
	ref := writePDF(t, "reference.pdf", pages(nil, false))
	same := writePDF(t, "same.pdf", pages(nil, false))
	changed := writePDF(t, "changed.pdf", pages(map[int][3]string{
		1: {"100", "80", square("11", "0.25")}, 2: {"100", "80", square("12.3", "0.2")}, 3: {"110", "80", square("13", "0.2")}}, true))
	var refCalls int
	rasterizeRangeFn = func(ctx context.Context, pdf, dir string, dpi, first, last int) ([]string, error) {
		if pdf == ref {
			refCalls++
		}
		return rasterizeRange(ctx, pdf, dir, dpi, first, last)
	}
	defer func() { rasterizeRangeFn = rasterizeRange }()
	digests := &memoryDigests{pages: map[int]PageDigest{}}
	for _, o := range []Options{{96, 0, 0}, {96, 12, 0.01}} {
		for _, cand := range []string{same, changed} {
			for round := 0; round < 2; round++ {
				want, err := pdfsByRange(context.Background(), ref, cand, o, 2)
				if err != nil {
					t.Fatal(err)
				}
				refCalls = 0
				knownBefore := len(digests.pages)
				got, err := pdfsByRangeWith(context.Background(), ref, cand, o, 2, digests)
				if err != nil {
					t.Fatal(err)
				}
				a, _ := json.Marshal(want)
				b, _ := json.Marshal(got)
				if string(a) != string(b) {
					t.Fatalf("options %+v, %s, round %d:\nuncached %s\ncached   %s", o, cand, round, a, b)
				}
				if cand == same && knownBefore == 5 && refCalls != 0 {
					t.Fatalf("the reference was rasterized %d times for an identical candidate with known digests", refCalls)
				}
			}
		}
	}
	if len(digests.pages) != 5 {
		t.Fatalf("learned %d page digests", len(digests.pages))
	}
	// A wrong stored digest is treated as unknown: the report is unchanged
	// and the digest is corrected.
	right := digests.pages[3]
	digests.pages[3] = PageDigest{Width: right.Width, Height: right.Height, SHA256: strings.Repeat("0", 64)}
	want, _ := pdfsByRange(context.Background(), ref, same, Options{96, 0, 0}, 2)
	got, err := pdfsByRangeWith(context.Background(), ref, same, Options{96, 0, 0}, 2, digests)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(got)
	if string(a) != string(b) || digests.pages[3] != right {
		t.Fatalf("a wrong digest changed the report or stayed:\n%s\n%s", a, b)
	}
}

// Parallel ranges give the sequential report, with and without reference
// digests, and admit a second range only under the allowed pressure.
func TestParallelRangesMatchSequential(t *testing.T) {
	requirePoppler(t)
	square := func(x, gray string) string {
		return fmt.Sprintf("%s %s 0.6 rg %s 20 40 40 re f 0 0 1 RG 2 w 5 5 m 90 70 l S", gray, gray, x)
	}
	var refPages, candPages [][3]string
	for i := 0; i < 9; i++ {
		refPages = append(refPages, [3]string{"100", "80", square(strconv.Itoa(5+i), "0.2")})
		c := refPages[i]
		switch i {
		case 2:
			c = [3]string{"100", "80", square("7", "0.3")}
		case 5:
			c = [3]string{"100", "80", square("10.4", "0.2")}
		case 7:
			c = [3]string{"120", "80", square("12", "0.2")}
		}
		candPages = append(candPages, c)
	}
	ref, cand := writePDF(t, "ref.pdf", refPages), writePDF(t, "cand.pdf", candPages)
	o := Options{96, 0, 0}
	want, err := pdfsByRange(context.Background(), ref, cand, o, 2)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.Marshal(want)
	var mu sync.Mutex
	inFlight, most := 0, 0
	rasterizeRangeFn = func(ctx context.Context, pdf, dir string, dpi, first, last int) ([]string, error) {
		if pdf == cand {
			mu.Lock()
			inFlight++
			most = max(most, inFlight)
			mu.Unlock()
			defer func() { mu.Lock(); inFlight--; mu.Unlock() }()
			time.Sleep(30 * time.Millisecond)
		}
		return rasterizeRange(ctx, pdf, dir, dpi, first, last)
	}
	defer func() { rasterizeRangeFn = rasterizeRange }()
	level := func(l cache.PressureLevel, err error) cache.PressureSource {
		return cache.FuncPressure(func() (cache.PressureLevel, error) { return l, err })
	}
	for _, c := range []struct {
		name     string
		par      Parallel
		refs     bool
		wantMost int
	}{
		{"three workers", Parallel{Workers: 3, Pressure: level(cache.PressureNormal, nil)}, false, 3},
		{"three workers with digests", Parallel{Workers: 3, Pressure: level(cache.PressureNormal, nil)}, true, 3},
		{"warning, admits at normal", Parallel{Workers: 3, Pressure: level(cache.PressureWarning, nil)}, false, 1},
		{"warning, admits at warning", Parallel{Workers: 3, AdmitAt: cache.PressureWarning, Pressure: level(cache.PressureWarning, nil)}, false, 3},
		{"critical", Parallel{Workers: 3, AdmitAt: cache.PressureWarning, Pressure: level(cache.PressureCritical, nil)}, false, 1},
		{"no signal", Parallel{Workers: 3, Pressure: level(0, cache.ErrPressureUnavailable)}, false, 1},
	} {
		var refs ReferenceDigests
		if c.refs {
			refs = &memoryDigests{pages: map[int]PageDigest{}}
		}
		for round := 0; round < 2; round++ {
			most = 0
			got, err := pdfsByRangeRun(context.Background(), ref, cand, o, 2, refs, c.par)
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			gotJSON, _ := json.Marshal(got)
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("%s: parallel report differs:\n%s\n%s", c.name, gotJSON, wantJSON)
			}
			if round == 0 && most != c.wantMost {
				t.Fatalf("%s: %d ranges at once, want %d", c.name, most, c.wantMost)
			}
		}
	}
	// A failing range fails the comparison.
	rasterizeRangeFn = func(ctx context.Context, pdf, dir string, dpi, first, last int) ([]string, error) {
		if pdf == cand && first == 5 {
			return nil, fmt.Errorf("synthetic rasterizer failure")
		}
		return rasterizeRange(ctx, pdf, dir, dpi, first, last)
	}
	if _, err := pdfsByRangeRun(context.Background(), ref, cand, o, 2, nil, Parallel{Workers: 2, Pressure: level(cache.PressureNormal, nil)}); err == nil ||
		!strings.Contains(err.Error(), "synthetic rasterizer failure") {
		t.Fatalf("a failing range: %v", err)
	}
}

// A targeted report (#54 item 6) compares only the selected pages, and each
// of its entries equals the full report's entry for that page: identical
// and changed pages, another page size, an extra page, selections crossing
// range boundaries, duplicates and pages beyond the PDFs, at 1 and 2
// workers and with and without the reference's page digests.
func TestTargetedPagesMatchFull(t *testing.T) {
	requirePoppler(t)
	square := func(x, gray string) string {
		return fmt.Sprintf("%s %s 0.6 rg %s 20 40 40 re f 0 0 1 RG 2 w 5 5 m 90 70 l S", gray, gray, x)
	}
	var refPages, candPages [][3]string
	for i := 0; i < 9; i++ {
		refPages = append(refPages, [3]string{"100", "80", square(strconv.Itoa(5+i), "0.2")})
		c := refPages[i]
		switch i {
		case 2:
			c = [3]string{"100", "80", square("7", "0.3")}
		case 5:
			c = [3]string{"100", "80", square("10.4", "0.2")}
		case 7:
			c = [3]string{"120", "80", square("12", "0.2")}
		}
		candPages = append(candPages, c)
	}
	candPages = append(candPages, [3]string{"100", "80", square("1", "0.2")}) // an extra page
	ref, cand := writePDF(t, "ref.pdf", refPages), writePDF(t, "cand.pdf", candPages)
	o := Options{96, 0, 0}
	full, err := pdfsByRange(context.Background(), ref, cand, o, 2)
	if err != nil {
		t.Fatal(err)
	}
	if full.Scope != ScopeFull || full.CheckedPages != nil || len(full.Pages) != 9 {
		t.Fatalf("full report: %+v", full)
	}
	entry := func(r Report, page int) string {
		for _, p := range r.Pages {
			if p.Page == page {
				b, _ := json.Marshal(p)
				return string(b)
			}
		}
		return ""
	}
	level := cache.FuncPressure(func() (cache.PressureLevel, error) { return cache.PressureNormal, nil })
	for _, sel := range [][]int{{3}, {1, 2, 3}, {9, 2, 2, 3, 4, 8}, {6, 7, 8, 9, 10, 11}, {}, {1, 2, 3, 4, 5, 6, 7, 8, 9}} {
		for _, workers := range []int{1, 2} {
			for _, digests := range []bool{false, true} {
				var refs ReferenceDigests
				if digests {
					refs = &memoryDigests{}
				}
				for pass := 0; pass < 2; pass++ { // with digests: learning, then using them
					got, err := pdfsByRangeRun(context.Background(), ref, cand, o, 2, refs,
						Parallel{Workers: workers, Pressure: level, Pages: sel})
					if err != nil {
						t.Fatal(err)
					}
					var want []int
					for _, p := range slices.Compact(slices.Sorted(slices.Values(sel))) {
						if p >= 1 && p <= 9 {
							want = append(want, p)
						}
					}
					if got.Scope != ScopeTargeted || !slices.Equal(got.CheckedPages, append([]int{}, want...)) ||
						got.UncheckedPages != 9-len(want) || len(got.Pages) != len(want) || got.Passed {
						t.Fatalf("selection %v: %+v", sel, got)
					}
					for i, p := range want {
						if got.Pages[i].Page != p || entry(got, p) != entry(full, p) {
							t.Fatalf("selection %v, workers %d, digests %v: page %d is %s, full %s",
								sel, workers, digests, p, entry(got, p), entry(full, p))
						}
					}
					if !digests {
						break
					}
				}
			}
		}
	}
	// Identical PDFs: a targeted report passes.
	same, err := pdfsByRangeRun(context.Background(), ref, ref, o, 2, nil, Parallel{Pages: []int{2, 5}})
	if err != nil || !same.Passed || same.Scope != ScopeTargeted || len(same.Pages) != 2 {
		t.Fatalf("%+v %v", same, err)
	}
}
