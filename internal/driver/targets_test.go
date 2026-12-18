package driver

import (
	"strings"
	"testing"
)

// Offsets measured with the snap probe on A5 printed on 596 pt paper
// (runs 50369736573, 50370673344 and 50370687763), in 1/512 px.
func TestDestinationOffset(t *testing.T) {
	for _, c := range []struct{ page, units int }{
		{0, 0}, {1, 0}, {5, 0}, {6, 1}, {10, 1}, {11, 2}, {20, 2}, {21, 4}, {41, 4}, {42, 8},
		{82, 8}, {83, 16}, {154, 16}, {164, 16}, {165, 32}, {170, 32}, {329, 32}, {330, 64}, {335, 64},
	} {
		if got := DestinationOffset(c.page, 596) * 512; got != float64(c.units) {
			t.Errorf("page %d: %v/512, want %d/512", c.page, got, c.units)
		}
	}
}

func TestShownTargetsScriptUsesThePageContainers(t *testing.T) {
	selector := `#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]`
	if !strings.Contains(ShownTargetsScript, selector) || !strings.Contains(pageSizeScript, selector) {
		t.Fatal("ShownTargetsScript must measure the page containers the CLI reads page sizes from")
	}
}
