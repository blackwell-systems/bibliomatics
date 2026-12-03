package visual

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestCompare(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	b := image.NewNRGBA(a.Bounds())
	a.SetNRGBA(0, 0, color.NRGBA{R: 10, A: 255})
	b.SetNRGBA(0, 0, color.NRGBA{R: 20, A: 255})
	p := Compare(a, b, 0)
	if !p.SameDimensions || p.ChangedFraction != 0.5 || *p.ChangedPixels != 1 {
		t.Fatal(p)
	}
	if p = Compare(a, b, 10); p.ChangedFraction != 0 {
		t.Fatal(p)
	}
	if p = Compare(a, image.NewNRGBA(image.Rect(0, 0, 1, 1)), 0); p.SameDimensions || p.ChangedFraction != 1 {
		t.Fatal(p)
	}
}
func TestTolerances(t *testing.T) {
	for _, o := range []Options{{35, 0, 0}, {96, 256, 0}, {96, 0, math.NaN()}, {96, 0, 1.1}} {
		if o.Validate() == nil {
			t.Fatal(o)
		}
	}
	if e := (Options{96, 0, 0}).Validate(); e != nil {
		t.Fatal(e)
	}
}
