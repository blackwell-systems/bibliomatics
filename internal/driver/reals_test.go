package driver

import (
	"strconv"
	"testing"
)

// Pairs of a number as the browser wrote it and as the reference output
// (CLI 11.6.1) holds it, observed in the D0 spike (run 50247664070).
var observedReals = [][2]string{
	{"150.513733", "150.51374"}, {"238.54498", "238.54499"}, {"419.57623", "419.57624"},
	{"61.263733", "61.263734"}, {"674.80469", "674.8047"}, {"199.26373", "199.26374"},
	{"120.701233", "120.70123"}, {"105.28125", "105.28125"}, {"407.66998", "407.66999"},
	{"928.22266", "928.22268"}, {"166.451233", "166.45124"}, {"282.65625", "282.65626"},
	{"92.388733", "92.38873"}, {"153.607483", "153.60749"}, {"105.513733", "105.51373"},
	{"110.71875", "110.71875"}, {"0.00048828125", ".00048828127"}, {"-0.00048828125", "-.00048828127"},
	{"595.91998", "595.92"}, {"0.6442329287529", ".6442329"}, {"419.5274963378906", "419.5275"},
	{"160.169983", "160.16999"}, {"14", "14"}, {"0.5", ".5"},
}

func TestRealText(t *testing.T) {
	for _, p := range observedReals {
		v, ok := number(pdfReal(p[0]))
		if !ok {
			t.Fatal(p)
		}
		if got := realText(v); got != p[1] {
			t.Errorf("%s: got %s, want %s", p[0], got, p[1])
		}
	}
}

func TestFormatReal(t *testing.T) {
	for _, p := range observedReals {
		v, ok := number(pdfReal(p[0]))
		if !ok {
			t.Fatal(p)
		}
		if got := FormatReal(float32(v)); got != p[1] {
			t.Errorf("%s: got %s, want %s", p[0], got, p[1])
		}
	}
	// Every written real reads back as the same single-precision value,
	// including a destination top 1/512 px below a whole pixel, in points.
	for _, v := range []float32{528.998046875 * 0.75, 529 * 0.75, 0.75 / 4096, -3.0517578125e-05, 793.70078740157 * 0.75} {
		got := FormatReal(v)
		back, err := strconv.ParseFloat(got, 32)
		if err != nil || float32(back) != v {
			t.Errorf("%v: wrote %s, reads back as %v (%v)", v, got, back, err)
		}
	}
}
