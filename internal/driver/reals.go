package driver

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// realText writes a PDF real number (ISO 32000-1 7.3.3) in the form observed
// in the reference renderer's PDFs: the value is held in single precision,
// and the digits are the shortest decimal prefix of the value's upper
// rounding boundary that still lies inside the rounding interval (the
// interval of reals that round to the same single-precision value). This is
// not always the closest shortest decimal (for 2^-11 it is .00048828127),
// and the difference is visible to text extraction (acceptance run
// 50249973787), so the driver matches it. A zero before the decimal point is
// dropped. The result was matched against all 462 reals of a 515-page
// reference output (run 50247664070) and is computed here exactly with
// integer arithmetic.
func realText(v float64) string {
	f := float32(v)
	if f == 0 {
		return "0"
	}
	if math.IsInf(float64(f), 0) || math.IsNaN(float64(f)) {
		return "0"
	}
	bits := math.Float32bits(f)
	negative := bits>>31 == 1
	exp := int((bits >> 23) & 0xff)
	mant := int64(bits & 0x7fffff)
	var sig int64
	var e int
	if exp == 0 {
		sig, e = mant, -149
	} else {
		sig, e = mant|0x800000, exp-150
	}
	// With everything scaled by 2^(2-e) (or used as is for e >= 2):
	// value = 4*sig, upper = 4*sig+2, lower = 4*sig-2 (or -1 at a power of two).
	value := big.NewInt(4 * sig)
	upper := new(big.Int).Add(value, big.NewInt(2))
	lower := new(big.Int).Sub(value, big.NewInt(2))
	if mant == 0 && exp > 1 {
		lower = new(big.Int).Sub(value, big.NewInt(1))
	}
	delta := new(big.Int).Sub(upper, lower)
	// denom = 2^(2-e) if 2-e > 0, else the values are multiplied by 2^(e-2).
	denom := big.NewInt(1)
	if s := 2 - e; s > 0 {
		denom.Lsh(denom, uint(s))
	} else {
		for _, x := range []*big.Int{upper, delta} {
			x.Lsh(x, uint(-s))
		}
	}
	// Find the fewest decimal places k with upper - trunc(upper, k) < delta.
	// No k below about -log10(interval) can work, so start just under it.
	width, _ := new(big.Float).Quo(new(big.Float).SetInt(delta), new(big.Float).SetInt(denom)).Float64()
	start := int(math.Floor(-math.Log10(width))) - 2
	for k := start; k <= start+12; k++ {
		if k >= 0 {
			pow := pow10(k)
			num := new(big.Int).Mul(upper, pow)
			q := new(big.Int).Quo(num, denom) // trunc(upper * 10^k)
			rest := new(big.Int).Sub(num, new(big.Int).Mul(q, denom))
			if rest.Cmp(new(big.Int).Mul(delta, pow)) < 0 {
				return decimal(negative, q, k)
			}
			continue
		}
		pow := pow10(-k)
		den := new(big.Int).Mul(denom, pow)
		q := new(big.Int).Quo(upper, den)
		rest := new(big.Int).Sub(upper, new(big.Int).Mul(q, den))
		if rest.Cmp(delta) < 0 {
			return decimal(negative, new(big.Int).Mul(q, pow), 0)
		}
	}
	return strconv.FormatFloat(float64(f), 'g', -1, 32)
}

// decimal writes n / 10^k without trailing zeros, dropping a leading zero.
func decimal(negative bool, n *big.Int, k int) string {
	s := n.String()
	if k > 0 {
		for len(s) <= k {
			s = "0" + s
		}
		s = s[:len(s)-k] + "." + s[len(s)-k:]
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		s = strings.TrimPrefix(s, "0")
		if s == "" || s == "." {
			s = "0"
		}
	}
	if negative && s != "0" {
		s = "-" + s
	}
	return s
}

// powers holds 10^0 to 10^99, built once; read concurrently.
var powers = func() []*big.Int {
	out := make([]*big.Int, 100)
	p := big.NewInt(1)
	for i := range out {
		out[i] = new(big.Int).Set(p)
		p.Mul(p, big.NewInt(10))
	}
	return out
}()

func pow10(k int) *big.Int {
	if k < len(powers) {
		return powers[k]
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil)
}

// FormatReal writes a single-precision PDF real exactly as the driver's
// post-processing writes it (for example a recomputed destination top), so a
// caller can match the PDFs' text.
func FormatReal(v float32) string {
	return realText(float64(v))
}
