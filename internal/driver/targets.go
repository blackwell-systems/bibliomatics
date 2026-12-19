package driver

import "math"

// TargetTopsScript is a JavaScript expression for Options.Inspect that
// measures where every destination target sits on its page, in the layout
// CSS px that Chrome's printed destination tops are computed from: every
// element with a viv-id- id as [id, page index, top, left], relative to its
// page container, at full precision.
//
// It measures under the viewer's own print rules for page containers (its
// @media print block: the spread container unscaled, each page container
// zoomed by --viv-outputPixelRatio and scaled back by the inverse matrix),
// added as a style element for the measurement and removed again, so nothing
// else in the document changes. In screen media the viewer scales the
// spread to fit the window (--viv-outputScale), and a plain
// getBoundingClientRect then returns scaled tops; under these rules the tops
// lie on the viewer's layout grid of 1/512 px. The page containers' own
// placement under the rules (side by side, as the spread stays a flex box in
// screen media) does not matter: tops are relative to each container.
//
// Chrome then writes a destination's top as B - 0.75*floor(top + o) pt,
// with B the top of the document destination and o = DestinationOffset (see
// "Destination tops" in docs/architecture/renderer-driver-design.md).
const TargetTopsScript = `(() => {
  const style = document.createElement("style");
  style.textContent = "[data-vivliostyle-outer-zoom-box],[data-vivliostyle-spread-container]{width:100%!important;height:100%!important}" +
    "[data-vivliostyle-spread-container]{--viv-outputScale:1!important;--viv-devicePixelRatio:1!important;zoom:normal!important;transform:none!important}" +
    "[data-vivliostyle-spread-container] [data-vivliostyle-page-container]{zoom:var(--viv-outputPixelRatio,1);" +
    "transform:matrix(calc(1 / var(--viv-outputPixelRatio,1)),0,5e-324,calc(1 / var(--viv-outputPixelRatio,1)),0,0);" +
    "transform-origin:left top;display:block!important}";
  document.head.appendChild(style);
  const out = [];
  try {
    const pages = [...document.querySelectorAll("#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]")];
    pages.forEach((p, i) => {
      const pr = p.getBoundingClientRect();
      for (const el of p.querySelectorAll('[id^="viv-id-"]')) {
        const r = el.getBoundingClientRect();
        out.push([el.id, i, r.top - pr.top, r.left - pr.left]);
      }
    });
  } finally {
    style.remove();
  }
  return out;
})()`

// DestinationOffset is the offset o Chrome adds to a target's top on page
// index page (0-based, in the printed document) before flooring it to a
// whole CSS px, for paper paperHeightPt points tall (the viewer prints on
// @page {size: ...} with the largest page size rounded up to whole points),
// and whether the offset is known there. Measured with injected probes
// (examples/pagination/snap_probe.py) on Chrome for Testing 152.0.7977.75
// and 159.0.8154.112, at four page heights: the steps fall on the page
// origin x = page * ceil(P), with P the paper height in CSS px rounded up
// to a whole px, and
//
//	o = 0                         for x < 4096 px (below 1/512 px)
//	o = 2^(floor(log2(x)) - 21)   for 4096 <= x < 2^20 px
//	o = 255/512 or 256/512 px     for 2^20 <= x < 2^21 px
//
// The last step rounds the top to the nearest whole px. An exact half rounds
// up (256/512) when floor(top) + page*(ceil(P)+1) is odd and down otherwise:
// so at 888 px the direction alternates with the page, and at 795 px it does
// not. This matched 74 probed intervals at 795, 864, 888 and 931 px, 36 of
// them predicted before measuring; why the pitch enters that way is not known.
// Below 2^20 px o does not depend on the target's height on the page. From 2^21 px the snap is
// not a per-page constant, and on the page whose end reaches 2^21 px it
// can differ (one px less on a 6 x 9 in page), so ok is false for a page
// with (page+1) * ceil(P) > 2^21 px.
//
// Each measured offset lies in [o, o + 1/512) px, so for a top t on the
// viewer's layout grid (a multiple of 1/512 px inside its 8x zoomed pages)
// floor(t + o) is the whole px Chrome prints. TargetTopsScript measures t.
func DestinationOffset(page int, paperHeightPt, top float64) (o float64, ok bool) {
	pitch := math.Ceil(paperHeightPt*4/3 - 1e-9)
	origin := float64(page) * pitch
	switch {
	case origin+pitch > 1<<21:
		return 0, false
	case origin < 4096:
		return 0, true
	case origin < 1<<20:
		_, exp := math.Frexp(origin) // origin = frac * 2^exp, frac in [0.5, 1)
		return math.Ldexp(1, exp-1-21), true
	}
	if (int64(math.Floor(top))+int64(page)*(int64(pitch)+1))&1 != 0 {
		return 256.0 / 512, true
	}
	return 255.0 / 512, true
}
