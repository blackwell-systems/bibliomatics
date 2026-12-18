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
	pitches := pagePitches(595.276)
	for _, v := range observedViews {
		got, err := viewTop(v.t, v.k, base, pitches)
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
	// measured by the snap probe.
	for _, c := range []struct {
		first, last int
		units       int64
	}{{0, 5, 0}, {6, 10, 1}, {11, 20, 2}, {21, 41, 4}, {42, 82, 8}, {83, 154, 16}} {
		for k := c.first; k <= c.last; k++ {
			for _, p := range pagePitches(595.276) {
				if got := pageOffset(k, p); got != c.units {
					t.Errorf("page %d pitch %v: offset %d/512, want %d/512", k, p, got, c.units)
				}
			}
		}
	}
	if got := pageOffset(2015, 794.6666666666666); got != 256 { // 2^(20-21) px
		t.Errorf("page 2015: offset %d/512", got)
	}
}

func TestViewTopFailsClosed(t *testing.T) {
	base := float32(595.92)
	if _, err := viewTop(100+1.0/1024, 3, base, pagePitches(595.276)); err == nil {
		t.Fatal("a top off the 1/512 px lattice was accepted")
	}
	// Page 165 (0-based) is past 2^17 px on the paper pitch, not on the
	// container pitch: a target just under a pixel edge snaps differently.
	if _, err := viewTop(10-20.0/512, 165, base, pagePitches(595.276)); err == nil || !strings.Contains(err.Error(), "different tops") {
		t.Fatalf("ambiguous pitch accepted: %v", err)
	}
	if got, err := viewTop(0, 0, base, pagePitches(595.276)); err != nil || got != driver.FormatReal(base) {
		t.Fatalf("page origin: %s %v", got, err)
	}
}

func TestPagePitches(t *testing.T) {
	for _, c := range []struct{ height, paper, container float64 }{
		{595.276, 596 * 4.0 / 3, 793.701}, {648, 864, 864}, {680.315, 681 * 4.0 / 3, 907.087},
	} {
		p := pagePitches(c.height)
		if p[0] != c.paper || p[1] != c.container {
			t.Errorf("height %v: pitches %v", c.height, p)
		}
	}
}
