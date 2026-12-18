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
// with P the page pitch in CSS px. The law was measured directly in the
// pinned Chrome (the driver's snap probe; the CLI and the driver agree on
// every page) and reproduced every destination of the synthetic acceptance,
// unit renders and monolithic controls, at four page geometries. A unit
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
// the two pitch readings (paper and page container) give different tops,
// units disagree on B, or the law does not reproduce a unit render's own
// top for the destination at its own page index (a check on every build
// that the measurement and the law still hold for the renderer in use).
const viewLattice = 512 // measured tops are whole multiples of 1/512 px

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
	// Base is B as written; Pitches the page pitches (CSS px) the rewrite
	// required to agree.
	Base    string    `json:"base"`
	Pitches []float64 `json:"pitches"`
	// Checked counts destinations whose unit render top the law reproduced
	// and whose edition top it computed; Adjusted, those whose top changed.
	Checked  int `json:"checked"`
	Adjusted int `json:"adjusted"`
}

const viewRule = "top = B - 0.75*floor(t + o(k)), o(k) = 2^(floor(log2(k*P)) - 21) px for k*P >= 4096"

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

// pageOffset is o(k) in 1/512 px units, rounded down: 0 below 1/512 px.
func pageOffset(k int, pitch float64) int64 {
	x := float64(k) * pitch
	if x < 4096 {
		return 0
	}
	_, exp := math.Frexp(x) // x = f * 2^exp, f in [0.5, 1): floor(log2 x) = exp-1
	return int64(1) << uint(exp-1-21+9)
}

// snapStep is floor(t + o(k)) for a target at top t (CSS px) on page k.
func snapStep(t float64, k int, pitch float64) (int64, error) {
	if t*viewLattice != math.Trunc(t*viewLattice) || math.Abs(t) > 1<<30 {
		return 0, fmt.Errorf("measured top %v is not a multiple of 1/%d px", t, viewLattice)
	}
	v := int64(t*viewLattice) + pageOffset(k, pitch)
	m := v / viewLattice
	if v%viewLattice != 0 && v < 0 {
		m--
	}
	return m, nil
}

// viewTop is the /XYZ top text for a target at top t on page k, with base B,
// required to be the same for every pitch reading.
func viewTop(t float64, k int, base float32, pitches []float64) (string, error) {
	var top string
	for i, p := range pitches {
		m, err := snapStep(t, k, p)
		if err != nil {
			return "", err
		}
		s := driver.FormatReal(base - float32(0.75*float64(m)))
		if i > 0 && s != top {
			return "", fmt.Errorf("page pitches %v give different tops on page %d (%s, %s)", pitches, k+1, top, s)
		}
		top = s
	}
	return top, nil
}

// pagePitches are the two readings of the page pitch from a page's media
// box height (points): the viewer's paper (its @page height rounded up to a
// whole point) and its page container (the height in CSS px to 0.001 px).
func pagePitches(height float64) []float64 {
	return []float64{math.Ceil(height-1e-4) * 4 / 3, math.Round(height*4/3*1000) / 1000}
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
// top at its page in the unit render, and returns its view with the top the
// edition gives it on edition page (0-based), counting the check and any
// change in report.
func monolithicView(g *graph, u AssemblyUnit, name string, d destination, page int, base float32, report *ViewReport) ([]any, error) {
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
	height, err := pageHeight(g, d.page)
	if err != nil {
		return nil, err
	}
	pitches := pagePitches(height)
	report.Pitches = pitches
	own, err := viewTop(at.Top, d.page, base, pitches)
	if err != nil {
		return nil, err
	}
	old, _ := d.view[2].(json.Number)
	if string(old) != own {
		return nil, fmt.Errorf("the destination law gives top %s at the unit render's page %d, the render wrote %s (t = %v)",
			own, d.page+1, old, at.Top)
	}
	top, err := viewTop(at.Top, page, base, pitches)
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
