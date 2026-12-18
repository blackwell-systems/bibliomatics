package driver

import "math"

// ShownTargetsScript is a JavaScript expression for Options.Inspect that
// measures where every destination target sits on its page, the way the
// destination tops Chrome prints depend on it: for each page container, shown
// on its own in the current media with nothing injected (as the viewer shows
// one page at a time), every element with a viv-id- id as
// [id, page index, top, left], top and left in CSS px relative to the page
// container at full precision. Each page container's style attribute is
// saved first and put back afterwards exactly as it was (removed if it was
// absent), so the attribute text, and with it every value and priority, is
// byte-identical after the measurement.
//
// Measuring under injected print rules instead gives different tops: in
// screen media the viewer's spread container stays a flex box and page
// containers are capped at the viewport height.
//
// Chrome then writes a destination's top as B - 0.75*floor(top + o) pt,
// with B the top of the document destination and o the page's offset (see
// "Destination tops" in docs/architecture/renderer-driver-design.md).
const ShownTargetsScript = `(() => {
  const pages = [...document.querySelectorAll("#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]")];
  const saved = pages.map((p) => p.getAttribute("style"));
  const out = [];
  // Toggle through the attribute text, never the CSSOM: after a CSSOM
  // change, removing the attribute still left an empty one behind in
  // Chrome (TestShownTargetsScriptRestoresStyles).
  const set = (p, i, d) => p.setAttribute("style", (saved[i] ?? "") + "; display: " + d + " !important");
  pages.forEach((p, i) => set(p, i, "none"));
  pages.forEach((p, i) => {
    set(p, i, "block");
    const pr = p.getBoundingClientRect();
    for (const el of p.querySelectorAll('[id^="viv-id-"]')) {
      const r = el.getBoundingClientRect();
      out.push([el.id, i, r.top - pr.top, r.left - pr.left]);
    }
    set(p, i, "none");
  });
  pages.forEach((p, i) => { if (saved[i] === null) p.removeAttribute("style"); else p.setAttribute("style", saved[i]); });
  return out;
})()`

// DestinationOffset is the offset o Chrome adds to a target's top on page
// index page (0-based, in the printed document) before flooring it to a
// whole CSS px, for paper paperHeightPt points tall (the viewer prints on
// @page {size: ...} with the largest page size rounded up to whole points).
// Measured with injected probes (examples/pagination/snap_probe.py) on
// Chrome for Testing 152.0.7977.75 and 159.0.8154.112: with P the paper
// height in CSS px, o = 2^(floor(log2(page*P)) - 21) px once page*P reaches
// 4096 px, independent of the target's height on the page, and below the
// probe's 1/512 px resolution before that, where 0 is returned. A step, not
// a drift: 1/512 px from 4096 px, doubling at every power of two.
//
// Each measured offset lies in [o, o + 1/512) px, so for a top t on the
// viewer's layout grid (a multiple of 1/512 px inside its 8x zoomed pages)
// floor(t + o) is the whole px Chrome prints.
func DestinationOffset(page int, paperHeightPt float64) float64 {
	origin := float64(page) * paperHeightPt * 4 / 3
	if origin < 4096 {
		return 0
	}
	_, exp := math.Frexp(origin) // origin = frac * 2^exp, frac in [0.5, 1)
	return math.Ldexp(1, exp-1-21)
}
