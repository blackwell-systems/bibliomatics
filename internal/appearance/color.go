package appearance

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var named = map[string][3]int{
	"white": {255, 255, 255}, "black": {0, 0, 0}, "red": {255, 0, 0}, "green": {0, 128, 0},
	"blue": {0, 0, 255}, "gray": {128, 128, 128}, "grey": {128, 128, 128}, "silver": {192, 192, 192},
	"maroon": {128, 0, 0}, "navy": {0, 0, 128}, "teal": {0, 128, 128}, "purple": {128, 0, 128},
	"olive": {128, 128, 0}, "orange": {255, 165, 0}, "yellow": {255, 255, 0}, "aqua": {0, 255, 255},
	"fuchsia": {255, 0, 255}, "lime": {0, 255, 0},
}

var (
	hexColor  = regexp.MustCompile(`^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
	funcColor = regexp.MustCompile(`^(rgba?|hsla?)\(\s*([^)]*)\)$`)
	separator = regexp.MustCompile(`[\s,/]+`)
)

// Canonical returns a canonical form of a CSS color literal for equality
// ("rgb(r, g, b)" or "rgba(r, g, b, a)"), and false if the value is not a
// color literal this contract understands. Accepts hex (3, 4, 6 or 8
// digits), rgb()/rgba() and hsl()/hsla() in comma or space syntax,
// transparent and a small set of named colors. currentColor, system colors
// and other keywords are not literals.
func Canonical(value string) (string, bool) {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "transparent" {
		return "rgba(0, 0, 0, 0)", true
	}
	if c, ok := named[v]; ok {
		return rgba(c, 1), true
	}
	if m := hexColor.FindStringSubmatch(v); m != nil {
		h := m[1]
		if len(h) <= 4 {
			var b strings.Builder
			for _, r := range h {
				b.WriteRune(r)
				b.WriteRune(r)
			}
			h = b.String()
		}
		var c [3]int
		for i := range c {
			n, _ := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
			c[i] = int(n)
		}
		alpha := 1.0
		if len(h) == 8 {
			n, _ := strconv.ParseUint(h[6:8], 16, 8)
			alpha = float64(n) / 255
		}
		return rgba(c, alpha), true
	}
	m := funcColor.FindStringSubmatch(v)
	if m == nil {
		return "", false
	}
	var parts []string
	for _, p := range separator.Split(m[2], -1) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) != 3 && len(parts) != 4 {
		return "", false
	}
	alpha := 1.0
	if len(parts) == 4 {
		a, ok := number(parts[3], 100)
		if !ok {
			return "", false
		}
		alpha = a
	}
	var c [3]int
	if strings.HasPrefix(m[1], "rgb") {
		for i := 0; i < 3; i++ {
			n, ok := number(parts[i], 100.0/255)
			if !ok {
				return "", false
			}
			c[i] = int(math.Round(n))
		}
	} else {
		hue, err := strconv.ParseFloat(strings.TrimSuffix(parts[0], "deg"), 64)
		if err != nil {
			return "", false
		}
		s, ok1 := percent(parts[1])
		l, ok2 := percent(parts[2])
		if !ok1 || !ok2 {
			return "", false
		}
		c = hsl(math.Mod(math.Mod(hue, 360)+360, 360)/360, s, l)
	}
	for _, n := range c {
		if n < 0 || n > 255 {
			return "", false
		}
	}
	if alpha < 0 || alpha > 1 {
		return "", false
	}
	return rgba(c, alpha), true
}

// number parses a plain number, or a percentage divided by scale.
func number(s string, percentScale float64) (float64, bool) {
	if strings.HasSuffix(s, "%") {
		f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		return f / percentScale, err == nil
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func percent(s string) (float64, bool) {
	if !strings.HasSuffix(s, "%") {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	return f / 100, err == nil
}

func hsl(h, s, l float64) [3]int {
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	channel := func(t float64) int {
		t = math.Mod(t+1, 1)
		var v float64
		switch {
		case t < 1.0/6:
			v = p + (q-p)*6*t
		case t < 0.5:
			v = q
		case t < 2.0/3:
			v = p + (q-p)*(2.0/3-t)*6
		default:
			v = p
		}
		return int(math.Round(v * 255))
	}
	return [3]int{channel(h + 1.0/3), channel(h), channel(h - 1.0/3)}
}

func rgba(c [3]int, alpha float64) string {
	if alpha >= 1 {
		return fmt.Sprintf("rgb(%d, %d, %d)", c[0], c[1], c[2])
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", c[0], c[1], c[2],
		strconv.FormatFloat(math.Round(alpha*1000)/1000, 'f', -1, 64))
}
