package appearance

import "testing"

func TestFoldASCIIOffsetsAreOriginal(t *testing.T) {
	// Runes whose lower case has another byte length precede the match.
	for _, c := range []struct {
		s, sub      string
		first, last int
	}{
		{"İ</BODY>x</body>", "</body>", 2, 10},
		{"K</Body>", "</body>", 3, 3},
		{"abc", "</body>", -1, -1},
		{"", "", 0, 0},
	} {
		if got := IndexFoldASCII(c.s, c.sub); got != c.first {
			t.Errorf("IndexFoldASCII(%q, %q) = %d, want %d", c.s, c.sub, got, c.first)
		}
		if got := LastIndexFoldASCII(c.s, c.sub); got != c.last {
			t.Errorf("LastIndexFoldASCII(%q, %q) = %d, want %d", c.s, c.sub, got, c.last)
		}
	}
	if !HasPrefixFoldASCII("COLOR-MIX(in srgb", "color-mix(") || HasPrefixFoldASCII("Kolor", "kolor") {
		t.Fatal("prefix folding: ASCII letters fold, the Kelvin sign is not k")
	}
}
