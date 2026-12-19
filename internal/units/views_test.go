package units

import (
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// Observed destinations of the synthetic acceptance (A5 pages, 595.276 pt,
// B = 595.92): the target's measured top, its edition page (0-based), the
// monolithic control's top and the unit render's own top. The first rows
// are every destination whose unit render snapped one CSS px higher at
// 2,021 and 515 pages and in the anchor-break design.
var observedViews = []struct {
	t          float64
	k          int
	control    string
	unitRender string
}{
	{373.583984375, 2016, "315.41999", "316.16999"}, // _footnotedef_1
	{628.724609375, 2016, "124.16998", "124.91998"}, // _footnotedef_13
	{692.509765625, 2016, "76.16998", "76.91998"},   // _footnotedef_16
	{81.63671875, 2017, "534.42", "535.17"},         // _footnotedef_18
	{102.8984375, 2017, "518.67", "519.42"},         // _footnotedef_19
	{394.845703125, 2016, "299.66999", "300.41999"}, // _footnotedef_2
	{166.68359375, 2017, "470.66999", "471.41999"},  // _footnotedef_22
	{251.73046875, 2017, "406.91999", "407.66999"},  // _footnotedef_26
	{315.515625, 2017, "358.91999", "359.66999"},    // _footnotedef_29
	{336.77734375, 2017, "343.16999", "343.91999"},  // _footnotedef_30
	{400.5625, 2017, "295.16999", "295.91999"},      // _footnotedef_33
	{421.82421875, 2017, "279.41999", "280.16999"},  // _footnotedef_34
	{485.609375, 2017, "231.41999", "232.16999"},    // _footnotedef_37
	{506.87109375, 2017, "215.66999", "216.41999"},  // _footnotedef_38
	{570.65625, 2017, "167.66999", "168.41999"},     // _footnotedef_41
	{591.91796875, 2017, "151.91999", "152.66999"},  // _footnotedef_42
	{655.703125, 2017, "103.91998", "104.66998"},    // _footnotedef_45
	{458.630859375, 2016, "251.66999", "252.41999"}, // _footnotedef_5
	{479.892578125, 2016, "235.91999", "236.66999"}, // _footnotedef_6
	{543.677734375, 2016, "187.91999", "188.66999"}, // _footnotedef_9
	{82.70703125, 1508, "533.67", "534.42"},         // _sector_10
	{82.70703125, 1678, "533.67", "534.42"},         // _sector_11
	{82.70703125, 1848, "533.67", "534.42"},         // _sector_12
	{82.70703125, 1338, "533.67", "534.42"},         // _sector_9
	{564.939453125, 511, "172.16999", "172.91999"},  // _footnotedef_10
	{649.986328125, 511, "108.41998", "109.16998"},  // _footnotedef_14
	{102.8984375, 512, "518.67", "519.42"},          // _footnotedef_19
	{187.9453125, 512, "454.91999", "455.66999"},    // _footnotedef_23
	{591.91796875, 512, "151.91999", "152.66999"},   // _footnotedef_42
	{676.96484375, 512, "88.16998", "88.91998"},     // _footnotedef_46
	{479.892578125, 511, "235.91999", "236.66999"},  // _footnotedef_6
	{272.9921875, 21, "391.16999", "391.91999"},     // tbk-ix-unit-4-138
	{272.9921875, 21, "391.16999", "391.91999"},     // tbk-ix-unit-4-139
	{272.9921875, 21, "391.16999", "391.91999"},     // tbk-ix-unit-4-140
	{272.9921875, 21, "391.16999", "391.91999"},     // tbk-ix-unit-4-141
	{272.9921875, 22, "391.16999", "391.91999"},     // tbk-ix-unit-4-277
	{272.9921875, 22, "391.16999", "391.91999"},     // tbk-ix-unit-4-278
	{272.9921875, 22, "391.16999", "391.91999"},     // tbk-ix-unit-4-279
	{272.9921875, 22, "391.16999", "391.91999"},     // tbk-ix-unit-4-280
	{272.9921875, 22, "391.16999", "391.91999"},     // tbk-ix-unit-4-281
	{129.01171875, 1340, "499.16999", "499.16999"},  // tbk-ix-unit-32-2
	{443.0859375, 21, "263.66999", "263.66999"},     // tbk-ix-unit-4-176
	{628.9921875, 20, "124.91998", "124.91998"},     // tbk-ix-unit-4-75
	{166.68359375, 23, "471.41999", "471.41999"},    // tbk-ix-unit-4-396
	{655.703125, 22, "104.66998", "104.66998"},      // tbk-ix-unit-4-360
	{150.2734375, 1722, "483.41999", "483.41999"},   // _footnoteref_42
	{634.44140625, 512, "120.41998", "120.41998"},   // _footnotedef_44
	{129.01171875, 1042, "499.16999", "499.16999"},  // tbk-ix-unit-25-1
	{102.8984375, 21, "519.42", "519.42"},           // tbk-ix-unit-4-104
	{655.703125, 22, "104.66998", "104.66998"},      // tbk-ix-unit-4-358
	{80.294921875, 430, "535.92", "535.92"},         // unit-40
	{150.2734375, 12, "483.41999", "483.41999"},     // _footnoteref_3
}

func TestViewTopReproducesObservedControls(t *testing.T) {
	base := float32(595.92)
	for _, v := range observedViews {
		got, err := viewTop(v.t, v.k, base, 596)
		if err != nil {
			t.Fatal(err)
		}
		if got != v.control {
			t.Errorf("t=%v page %d: top %s, control %s", v.t, v.k+1, got, v.control)
		}
	}
}

func TestPageOffsetStaircase(t *testing.T) {
	// o(k) in 1/512 px for an A5 page on the viewer's 596 pt paper, as
	// measured by the snap probe (steps on k*795 px).
	for _, c := range []struct {
		first, last int
		units       int64
	}{{0, 5, 0}, {6, 10, 1}, {11, 20, 2}, {21, 41, 4}, {42, 82, 8}, {83, 164, 16}, {165, 329, 32},
		{330, 659, 64}, {660, 1318, 128}, {1319, 2636, 255}} {
		for k := c.first; k <= c.last; k++ {
			if got, ok := pageOffset(k, 596, 100); !ok || got != c.units {
				t.Errorf("page %d: offset %d/512 (%v), want %d/512", k, got, ok, c.units)
			}
		}
	}
	if _, ok := pageOffset(2637, 596, 100); ok {
		t.Error("page index 2637, whose end reaches 2^21 px, has a known offset")
	}
}

func TestViewTopFailsClosed(t *testing.T) {
	base := float32(595.92)
	if _, err := viewTop(100+1.0/1024, 3, base, 596); err == nil {
		t.Fatal("a top off the 1/512 px lattice was accepted")
	}
	if got, err := viewTop(0, 0, base, 596); err != nil || got != driver.FormatReal(base) {
		t.Fatalf("page origin: %s %v", got, err)
	}
}

// Assembly composes the driver's measurement into its inspection script as a
// function: it must stay an immediately invoked arrow function.
func TestTargetTopsScriptIsInvoked(t *testing.T) {
	if !strings.HasPrefix(driver.TargetTopsScript, "(() => {") || !strings.HasSuffix(driver.TargetTopsScript, "})()") {
		t.Fatal("driver.TargetTopsScript is no longer an immediately invoked arrow function")
	}
}

// From the page whose end reaches 2^21 px of origin (on the rounded-up
// pitch), destinations are refused; below it every top is reproduced,
// including tops on a half pixel. Three page heights: A5 (596 pt paper,
// 795 px), 189 x 246 mm (698 pt, 931 px) and 6 x 9 in (648 pt, 864 px).
func TestViewTopMeasuredRange(t *testing.T) {
	for _, c := range []struct {
		paper   float64
		top     float64
		page    int // 0-based
		refused bool
	}{
		{596, 100, 2636, false}, {596, 100, 2637, true}, {596, 100, 2638, true}, {596, 100, 2700, true},
		{596, 100.5, 1318, false},
		{698, 100, 2251, false}, {698, 100, 2252, true}, {698, 100.5, 1126, false},
		{648, 100, 2426, false}, {648, 100, 2427, true}, {648, 100.5, 1213, false},
	} {
		_, err := viewTop(c.top, c.page, float32(c.paper), c.paper)
		switch {
		case !c.refused && err != nil:
			t.Errorf("paper %v top %v page %d refused: %v", c.paper, c.top, c.page+1, err)
		case c.refused && (err == nil || !strings.Contains(err.Error(), "beyond")):
			t.Errorf("paper %v top %v page %d: %v, want a refusal", c.paper, c.top, c.page+1, err)
		}
	}
	// An exact half pixel rounds down or up by parity from 2^20 px.
	// 405.5 px on page index 2016 of a 7.5 x 9.25 in edition printed at 406.
	for _, c := range []struct {
		paper float64
		top   float64
		page  int
		want  int64
	}{
		{666, 405.5, 2016, 406}, {666, 404.5, 2016, 404}, {666, 405.5, 1181, 405}, {666, 404.5, 1181, 405},
		{666, 405.5, 1182, 406}, {666, 405.5, 1180, 405}, {666, 404.5, 1180, 404},
		{596, 60.5, 1319, 60}, {596, 61.5, 1319, 62}, {596, 60.5, 1320, 60}, {596, 61.5, 1320, 62}, {596, 100.5, 1318, 100},
		{648, 60.5, 1214, 60}, {648, 60.5, 1215, 61}, {698, 60.5, 1127, 60}, {698, 61.5, 1128, 62},
		{666, 405.5 - 1.0/512, 2016, 405}, {666, 404.5 + 1.0/512, 2016, 405}, {596, -0.5, 1320, 0}, {596, -1.5, 1320, -2},
	} {
		if got, err := snapStep(c.top, c.page, c.paper); err != nil || got != c.want {
			t.Errorf("paper %v top %v page %d: %d %v, want %d", c.paper, c.top, c.page, got, err, c.want)
		}
	}
}
