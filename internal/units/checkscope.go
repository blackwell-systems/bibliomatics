package units

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Draft check scope (#54 incremental assembly, phase 2). With
// render.check_scope "changed", a build that has a previous passing build
// checks the folio positions and the pages' marked content only on the
// pages whose raster can differ from that build (TargetedPages), and the
// placeholders only on the pages of units whose print changed; the PDF
// check, the whole structure tree and parent tree, every page's
// annotations and, with appearances, the sentinel scan still run in full.
// The manifest records the scope, and units verify (so review and release)
// refuses a manifest whose checks were scoped. "both" runs the full and the
// scoped checks and requires them to agree (an acceptance mode).

// CheckScopeRecord is the check scope of one output.
type CheckScopeRecord struct {
	Appearance string `json:"appearance,omitempty"`
	// Scope is "full" or "changed"; Reason says why a scoped build checked
	// every page (no previous passing build, for example).
	Scope  string `json:"scope"`
	Reason string `json:"reason,omitempty"`
	// Pages are the pages whose folios and marked content were checked;
	// TextPages, those whose text was checked for placeholders.
	Pages     []PageRange `json:"pages,omitempty"`
	TextPages []PageRange `json:"text_pages,omitempty"`
	// Agreed reports, with render.check_scope "both", whether the scoped
	// checks gave the full checks' outcome.
	Agreed *bool `json:"agreed,omitempty"`
	// FullChecks are the checks a "changed" build ran on every page because
	// their selection was too large for a scoped check to be faster.
	FullChecks []FullCheck `json:"full_checks,omitempty"`
}

// FullCheck is one check run on every page instead of its selection.
type FullCheck struct {
	Check  string `json:"check"`
	Reason string `json:"reason"`
}

// scopedLimit is, per check, the largest fraction of the output's pages a
// "changed" build checks scoped; above it the full check runs. The scoped
// structure check reads the file twice (a stream-less graph, then the
// selected content streams), so it pays only for small selections; the
// folio and placeholder checks read only the selected pages.
var scopedLimit = map[string]float64{"placeholders": 0.25, "folios": 0.25, "structure": 0.25}

// scopedChecks says, per check, whether it runs (scoped or full, as used).
type scopedChecks struct{ placeholders, folios, structure bool }

// cap turns off each scoped check whose selection (text pages for
// placeholders, pages for folios and structure) exceeds its limit, and
// returns the checks that run full instead, with the reason.
func (c *scopedChecks) cap(textPages, pages, total int) []FullCheck {
	var out []FullCheck
	for _, x := range []struct {
		name     string
		on       *bool
		selected int
	}{{"placeholders", &c.placeholders, textPages}, {"folios", &c.folios, pages}, {"structure", &c.structure, pages}} {
		if total > 0 && float64(x.selected) > scopedLimit[x.name]*float64(total) {
			*x.on = false
			out = append(out, FullCheck{Check: x.name, Reason: fmt.Sprintf("selection of %d of %d pages is above %.0f%%", x.selected, total, 100*scopedLimit[x.name])})
		}
	}
	return out
}

// checkSelection is what a scoped build checks: pages (1-based) for folios
// and marked content, text pages for placeholders, and the placeholders
// those pages' units may print.
type checkSelection struct {
	pages, text map[int]bool
	allowed     int
}

// changedSelection selects the pages to check for an output against the
// previous passing build: nil (check every page) with the reason when there
// is none or it cannot be compared.
func changedSelection(cur, prev *Manifest, sheet *UnitRecord, name string, total int, unitAllowed []int) (*checkSelection, string) {
	if prev == nil || !prev.Passed {
		return nil, "no previous passing build"
	}
	c := *cur
	c.Pages, c.FolioSheet = total, sheet
	if name != "" {
		c.Appearances = []AppearanceRecord{{Name: name, Pages: total, FolioSheetSHA256: sheet.PDFSHA256,
			FolioSheetChunks: sheet.Chunks, FolioChunkPages: sheet.ChunkPages}}
	}
	set, err := TargetedPages(&c, prev, name)
	if err != nil {
		return nil, err.Error()
	}
	sel := &checkSelection{pages: map[int]bool{}, text: map[int]bool{}}
	for _, p := range set.Pages {
		sel.pages[p] = true
	}
	before := map[string]UnitRecord{}
	for _, u := range prev.Units {
		before[u.Name] = u
	}
	printOf := func(u UnitRecord) string {
		if name != "" {
			return u.Prints[name]
		}
		return u.PDFSHA256
	}
	for i, u := range cur.Units {
		if p, ok := before[u.Name]; ok && printOf(p) == printOf(u) && printOf(u) != "" {
			continue // the unit's text is unchanged: its placeholders too
		}
		for k := 0; k < u.Pages; k++ {
			sel.text[u.Start+k] = true
		}
		if i < len(unitAllowed) {
			sel.allowed += unitAllowed[i]
		}
	}
	return sel, ""
}

// ranges groups pages into ascending runs.
func ranges(pages map[int]bool, total int) []PageRange {
	var out []PageRange
	for p := 1; p <= total; p++ {
		if !pages[p] {
			continue
		}
		if k := len(out) - 1; k >= 0 && out[k].Last == p-1 {
			out[k].Last = p
		} else {
			out = append(out, PageRange{First: p, Last: p})
		}
	}
	return out
}

// unresolvedReferencesIn is unresolvedReferences over the selected page
// ranges, with the placeholders their units' text holds allowed.
func unresolvedReferencesIn(pdf string, rs []PageRange, allowed int) (string, error) {
	n := 0
	for _, r := range rs {
		out, err := exec.Command("pdftotext", "-q", "-f", strconv.Itoa(r.First), "-l", strconv.Itoa(r.Last), pdf, "-").Output()
		if err != nil {
			return "", fmt.Errorf("pdftotext %s: %w", pdf, err)
		}
		n += strings.Count(string(out), "??")
	}
	if n > allowed {
		return fmt.Sprintf("%d unresolved page references (\"??\") on the changed pages, where their units' text has %d", n, allowed), nil
	}
	return "", nil
}

// zeroBased turns 1-based pages into the 0-based set checkTags takes.
func zeroBased(pages map[int]bool) map[int]bool {
	out := make(map[int]bool, len(pages))
	for p := range pages {
		out[p-1] = true
	}
	return out
}
