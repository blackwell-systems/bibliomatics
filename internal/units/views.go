package units

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// Exact destination views.
//
// The renderer writes a named destination's view top as
//
//	top = B - 0.75*floor(t + o(k))  (PDF points)
//
// where t is the target's top below its page container's top in CSS px, k
// the page's 0-based index in the printed document, B the top of the
// render's own document destination (the empty name, t = 0 on page 0), and
// o(k) a per-page offset that is a power of two:
//
//	o(k) = 2^(floor(log2(k*P)) - 21) px  when k*P >= 4096, else below 1/512 px
//
// with P the paper height in CSS px: the viewer prints on @page {size: ...}
// with the largest page size rounded up to whole points
// (driver.DestinationOffset). The law was measured directly in Chrome (the
// driver's snap probe; the CLI and the driver agree on every page) and
// reproduced every destination of the synthetic acceptance, unit renders
// and monolithic controls, at four page geometries. A unit
// render prints the edition's page K as its own page k < K, so its offset
// can be smaller and its top one CSS px higher; assembly rewrites every
// destination's top to the edition's value from the target's measured top
// (pageMap.Targets) and the edition page index.
//
// Measured tops are whole multiples of 1/512 px and every o(k) at or above
// 1/512 px is a power-of-two multiple of it, so the floor is exact in
// integer arithmetic; an offset below 1/512 px never moves the floor of a
// lattice value. Assembly fails instead of guessing when a top is off the
// lattice, a destination has no measured target or one on another page,
// units disagree on B, or the law does not reproduce a unit render's own
// top for the destination at its own page index (a check on every build
// that the measurement and the law still hold for the renderer in use).
const viewLattice = 512 // measured tops are whole multiples of 1/512 px

// The law's measured range. A snap probe on a 2,684-page A5 edition found
// the offset just under the law's 1/2 px (in [255, 256)/512 px) on pages
// 2,600 to 2,637 (origins between 2^20 and 2^21 px) and no offset at all
// from page 2,638, whose origin is still 821 px below 2^21. Until that
// region is mapped, assembly refuses a destination on a page whose origin
// is within two pages of 2^21 px or beyond, and, from 2^20 px, one whose
// measured top lies exactly on a half pixel: the only top for which an
// offset just under 1/2 px and exactly 1/2 px floor differently.
const (
	maxLawOrigin    = 1 << 21 // on k*ceil(P): no destination at or beyond
	halfPixelOrigin = 1 << 20 // from here, no destination on a half pixel
)

// TargetPosition is where a destination's target element lies in a unit
// render: its page (0-based) and its top below the page container's top,
// in CSS px.
type TargetPosition struct {
	Page int
	Top  float64
}

// ViewReport records the destination view rewrite of an assembly.
type ViewReport struct {
	Rule string `json:"rule"`
	// Base is B as written; Paper the edition's paper height in points.
	Base  string  `json:"base"`
	Paper float64 `json:"paper"`
	// Checked counts destinations whose unit render top the law reproduced
	// and whose edition top it computed; Adjusted, those whose top changed.
	Checked  int `json:"checked"`
	Adjusted int `json:"adjusted"`
}

const viewRule = "top = B - 0.75*floor(t + o(k)), o(k) = 2^(floor(log2(k*P)) - 21) px for k*P >= 4096, P the paper height"

// parseTargets reads a page map's target rows ([id, page, top, ...]) into
// destination name -> position.
func parseTargets(raw json.RawMessage) (map[string]TargetPosition, error) {
	var rows [][]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("target positions: %w", err)
	}
	out := make(map[string]TargetPosition, len(rows))
	for _, row := range rows {
		if len(row) < 3 {
			return nil, fmt.Errorf("target positions: short row")
		}
		id, ok1 := row[0].(string)
		page, ok2 := row[1].(float64)
		top, ok3 := row[2].(float64)
		if !ok1 || !ok2 || !ok3 || page != math.Trunc(page) || page < 0 {
			return nil, fmt.Errorf("target positions: malformed row %v", row)
		}
		if prev, dup := out[id]; dup && (prev.Page != int(page) || prev.Top != top) {
			return nil, fmt.Errorf("target positions: %s measured twice", id)
		}
		out[id] = TargetPosition{Page: int(page), Top: top}
	}
	return out, nil
}

// pageOffset is o(k) in 1/512 px units (0 below 1/512 px), for paper
// paperPt points tall.
func pageOffset(k int, paperPt float64) int64 {
	return int64(driver.DestinationOffset(k, paperPt) * viewLattice)
}

// snapStep is floor(t + o(k)) for a target at top t (CSS px) on page k.
func snapStep(t float64, k int, paperPt float64) (int64, error) {
	if t*viewLattice != math.Trunc(t*viewLattice) || math.Abs(t) > 1<<30 {
		return 0, fmt.Errorf("measured top %v is not a multiple of 1/%d px", t, viewLattice)
	}
	v := int64(t*viewLattice) + pageOffset(k, paperPt)
	m := v / viewLattice
	if v%viewLattice != 0 && v < 0 {
		m--
	}
	return m, nil
}

// viewTop is the /XYZ top text for a target at top t on page k, with base B.
func viewTop(t float64, k int, base float32, paperPt float64) (string, error) {
	// Chrome places the offset's steps on the page origin measured with the
	// pitch rounded up to a whole px (k*ceil(P)), not k*P; this interim guard
	// computes the limits on k*ceil(P) and refuses the pages where the two
	// give different steps, where the law (on k*P) is wrong.
	pitch := math.Ceil(paperPt*4/3 - 1e-9)
	origin := float64(k) * pitch
	if origin >= maxLawOrigin {
		return "", fmt.Errorf("page %d starts %.0f px into the printed document, at or beyond the 2^21 px "+
			"the destination offset law is measured to; units cannot reproduce its destination views", k+1, origin)
	}
	if stepOf(float64(k)*paperPt*4/3) != stepOf(origin) {
		return "", fmt.Errorf("page %d starts within a page of a destination offset step (%.0f px into the printed document), "+
			"where the law's step is not where Chrome puts it; units cannot reproduce its destination views", k+1, origin)
	}
	m, err := snapStep(t, k, paperPt)
	if err != nil {
		return "", err
	}
	if v := int64(t * viewLattice); origin >= halfPixelOrigin && (v%viewLattice+viewLattice)%viewLattice == viewLattice/2 {
		return "", fmt.Errorf("the target's top %v px on page %d (which starts %.0f px into the printed document, at or beyond 2^20 px) "+
			"lies exactly on a half pixel, where the measured offset may floor differently from the law; units cannot decide its view", t, k+1, origin)
	}
	return driver.FormatReal(base - float32(0.75*float64(m))), nil
}

// paperHeight is the height the viewer prints a document on: its tallest
// page's media box height rounded up to a whole point.
func paperHeight(g *graph) (float64, error) {
	tallest := 0.0
	for i := range g.pages {
		h, err := pageHeight(g, i)
		if err != nil {
			return 0, err
		}
		tallest = max(tallest, h)
	}
	return math.Ceil(tallest - 1e-4), nil
}

// documentBase reads B from a unit's document destination (the empty name):
// an /XYZ view on the render's first page at the left edge.
func documentBase(dests map[string]destination) (json.Number, float32, error) {
	d, ok := dests[""]
	if !ok {
		return "", 0, fmt.Errorf("no document destination")
	}
	if d.page != 0 || len(d.view) != 4 || d.view[0] != "/XYZ" {
		return "", 0, fmt.Errorf("unexpected document destination %v on page %d", d.view, d.page+1)
	}
	left, _ := d.view[1].(json.Number)
	top, _ := d.view[2].(json.Number)
	if string(left) != "0" {
		return "", 0, fmt.Errorf("document destination not at the left edge: %v", d.view)
	}
	f, err := strconv.ParseFloat(string(top), 32)
	if err != nil {
		return "", 0, fmt.Errorf("document destination top %q: %w", top, err)
	}
	return top, float32(f), nil
}

// pageHeight is the media box height of a graph's page, in points.
func pageHeight(g *graph, page int) (float64, error) {
	box := g.getList(g.getDict(g.pages[page])["/MediaBox"])
	if len(box) != 4 {
		return 0, fmt.Errorf("page %d has no media box of its own", page+1)
	}
	var v [4]float64
	for i, x := range box {
		n, ok := x.(json.Number)
		if !ok {
			return 0, fmt.Errorf("page %d media box is malformed", page+1)
		}
		f, err := n.Float64()
		if err != nil {
			return 0, err
		}
		v[i] = f
	}
	return v[3] - v[1], nil
}

// monolithicView checks that the law reproduces a unit destination's own
// top at its page in the unit render (printed on unitPaper), and returns its
// view with the top the edition (printed on report.Paper) gives it on
// edition page (0-based), counting the check and any change in report.
func monolithicView(u AssemblyUnit, name string, d destination, page int, base float32, unitPaper float64, report *ViewReport) ([]any, error) {
	at, ok := u.Targets[name]
	if !ok {
		return nil, fmt.Errorf("no measured target")
	}
	if at.Page != d.page {
		return nil, fmt.Errorf("target measured on page %d, destination on page %d", at.Page+1, d.page+1)
	}
	if len(d.view) != 4 || d.view[0] != "/XYZ" {
		return nil, fmt.Errorf("unsupported view %v", d.view)
	}
	own, err := viewTop(at.Top, d.page, base, unitPaper)
	if err != nil {
		return nil, err
	}
	old, _ := d.view[2].(json.Number)
	if string(old) != own {
		return nil, fmt.Errorf("the destination law gives top %s at the unit render's page %d, the render wrote %s (t = %v)",
			own, d.page+1, old, at.Top)
	}
	top, err := viewTop(at.Top, page, base, report.Paper)
	if err != nil {
		return nil, err
	}
	report.Checked++
	view := append([]any(nil), d.view...)
	if top != own {
		report.Adjusted++
		view[2] = json.Number(top)
	}
	return view, nil
}

// stepOf is the destination offset's step for a page origin: the exponent
// floor(log2(origin)), or 0 below 4096 px.
func stepOf(origin float64) int {
	if origin < 4096 {
		return 0
	}
	_, exp := math.Frexp(origin)
	return exp - 1
}
