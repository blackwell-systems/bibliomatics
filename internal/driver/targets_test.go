package driver

import (
	"strings"
	"testing"
)

// Offsets measured with the snap probe on A5 printed on 596 pt paper
// (runs 50369736573, 50370673344, 50370687763, 50424102598 and 50424105587),
// in 1/512 px; steps fall on page * 795 px (794.67 rounded up).
func TestDestinationOffset(t *testing.T) {
	for _, c := range []struct{ page, units int }{
		{0, 0}, {1, 0}, {5, 0}, {6, 1}, {10, 1}, {11, 2}, {20, 2}, {21, 4}, {41, 4}, {42, 8},
		{82, 8}, {83, 16}, {154, 16}, {164, 16}, {165, 32}, {170, 32}, {329, 32}, {330, 64}, {335, 64},
		{659, 64}, {660, 128}, {1318, 128}, {1319, 255}, {1320, 255}, {2000, 255}, {2636, 255},
	} {
		got, ok := DestinationOffset(c.page, 596, 100)
		if !ok || got*512 != float64(c.units) {
			t.Errorf("page %d: %v/512 (%v), want %d/512", c.page, got*512, ok, c.units)
		}
	}
	// The page whose end reaches 2^21 px (2637) and every later page.
	for _, page := range []int{2637, 2638, 2683, 5000} {
		if _, ok := DestinationOffset(page, 596, 100); ok {
			t.Errorf("page %d: offset reported known at or beyond 2^21 px", page)
		}
	}
	// Other page heights: 189 x 246 mm (698 pt, 930.67 px, rounded to 931)
	// and 6 x 9 in (648 pt, 864 px, a whole px).
	for _, c := range []struct {
		paper float64
		page  int
		units int
		ok    bool
	}{
		// Pages whose end crosses 2^19 and 2^20 px keep the lower step.
		{698, 563, 64, true}, {698, 564, 128, true}, {698, 1126, 128, true}, {698, 1127, 255, true},
		{698, 2251, 255, true}, {698, 2252, 0, false}, {698, 2253, 0, false},
		{648, 606, 64, true}, {648, 607, 128, true}, {648, 1213, 128, true}, {648, 1214, 255, true},
		{648, 2426, 255, true}, {648, 2427, 0, false}, {648, 2428, 0, false},
	} {
		got, ok := DestinationOffset(c.page, c.paper, 100)
		if ok != c.ok || (ok && got*512 != float64(c.units)) {
			t.Errorf("paper %v page %d: %v/512 (%v), want %d/512 (%v)", c.paper, c.page, got*512, ok, c.units, c.ok)
		}
	}
}

func TestTargetTopsScriptUsesThePageContainers(t *testing.T) {
	// The page sizes are measured on the containers pageSelector selects.
	if !strings.Contains(TargetTopsScript, pageSelector) {
		t.Fatal("TargetTopsScript must measure the page containers the page sizes are read from")
	}
}
