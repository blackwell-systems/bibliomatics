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
// o(k) a per-page offset, driver.DestinationOffset: a step function of the
// page origin k*ceil(P) (P the paper height in CSS px, rounded up to a
// whole px; the viewer prints on @page {size: ...} with the largest page
// size rounded up to whole points), 2^(floor(log2(x)) - 21) px below 2^20
// px and just under 1/2 px (255/512) up to 2^21 px. The law was measured
// directly in Chrome (the snap probe; the CLI and the driver agree on every
// page) and reproduced every destination of the synthetic acceptance below
// 2^21 px, unit renders and monolithic controls, at four page geometries,
// except tops exactly on a half pixel from 2^20 px: Chrome rounded 405.5 px up
// on 7.5 x 9.25 in pages and the probed tops down, so assembly refuses those.
// From 2^21 px the snap is not a per-page constant, and assembly refuses a
// destination there. A unit render prints the edition's page K as its own
// page k < K, so its offset can be smaller and its top one CSS px higher;
// assembly rewrites every destination's top to the edition's value from the
// target's measured top (pageMap.Targets) and the edition page index.
//
// Measured tops are whole multiples of 1/512 px and every o(k) is a whole
// multiple of it or below it, and the measured offsets lie in [o, o+1/512),
// so the floor is exact in integer arithmetic. Assembly fails instead of
// guessing when a top is off the lattice, a page lies beyond the measured
// range, a destination has no measured target or one on another page,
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
	// Base is B as written; Paper the edition's paper height in points.
	Base  string  `json:"base"`
	Paper float64 `json:"paper"`
	// Checked counts destinations whose unit render top the law reproduced
	// and whose edition top it computed; Adjusted, those whose top changed.
	Checked  int `json:"checked"`
	Adjusted int `json:"adjusted"`
}

const viewRule = "top = B - 0.75*floor(t + o(k)), o(k) = driver.DestinationOffset on k*ceil(P_px), refused from 2^21 px and on half pixels from 2^20 px"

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

// pageOffset is o(k) in 1/512 px units, for paper paperPt points tall;
// false beyond the law's measured range.
func pageOffset(k int, paperPt float64) (int64, bool) {
	o, ok := driver.DestinationOffset(k, paperPt)
	return int64(o * viewLattice), ok
}

// snapStep is floor(t + o(k)) for a target at top t (CSS px) on page k.
func snapStep(t float64, k int, paperPt float64) (int64, error) {
	if t*viewLattice != math.Trunc(t*viewLattice) || math.Abs(t) > 1<<30 {
		return 0, fmt.Errorf("measured top %v is not a multiple of 1/%d px", t, viewLattice)
	}
	o, ok := pageOffset(k, paperPt)
	if !ok {
		origin := float64(k) * math.Ceil(paperPt*4/3-1e-9)
		return 0, fmt.Errorf("page %d (starting %.0f px into the printed document) reaches 2^21 px or lies beyond, "+
			"where the destination offset is not a per-page constant; units cannot reproduce its destination views", k+1, origin)
	}
	if u := int64(t * viewLattice); o == viewLattice/2-1 && (u%viewLattice+viewLattice)%viewLattice == viewLattice/2 {
		return 0, fmt.Errorf("top %v px on page %d lies exactly on a half pixel, 2^20 px or more into the printed document, "+
			"where Chrome rounds some of these tops up and others down; units cannot decide its destination view", t, k+1)
	}
	v := int64(t*viewLattice) + o
	m := v / viewLattice
	if v%viewLattice != 0 && v < 0 {
		m--
	}
	return m, nil
}

// viewTop is the /XYZ top text for a target at top t on page k, with base B.
func viewTop(t float64, k int, base float32, paperPt float64) (string, error) {
	m, err := snapStep(t, k, paperPt)
	if err != nil {
		return "", err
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
