package appearance

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Static evaluation of color-mix() for the role contract. A mix is not a
// role: it is written once (often in a shared base stylesheet) and refers
// to color roles through var(). The browser evaluates every mix itself
// after the transform has replaced the sentinel arguments, so the static
// check only proves that each mix is built from colors the contract knows,
// in a color space it can evaluate, and that the mix of sentinels cannot be
// mistaken for a sentinel or a fixed content color.

// Mix is one color-mix() expression and its value in every appearance.
type Mix struct {
	Sheet      string `json:"sheet"`
	Property   string `json:"property"`
	Expression string `json:"expression"`
	// Sentinel is the value with every role at its sentinel; Values holds one
	// value per appearance. Several values (joined with " | ") mean a
	// referenced custom property is declared at several sites.
	Sentinel string   `json:"sentinel"`
	Values   []string `json:"values"`
}

// mixColor is an sRGB color with straight (not premultiplied) alpha, every
// component in [0, 1].
type mixColor struct{ r, g, b, a float64 }

func (c mixColor) String() string {
	f := func(v float64) string { return strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64) }
	if c.a >= 1 {
		return "color(srgb " + f(c.r) + " " + f(c.g) + " " + f(c.b) + ")"
	}
	return "color(srgb " + f(c.r) + " " + f(c.g) + " " + f(c.b) + " / " + f(c.a) + ")"
}

var canonicalParts = regexp.MustCompile(`^rgba?\((\d+), (\d+), (\d+)(?:, ([0-9.]+))?\)$`)

// literalMixColor evaluates a color literal Canonical understands.
func literalMixColor(text string) (mixColor, bool) {
	k, ok := Canonical(text)
	if !ok {
		return mixColor{}, false
	}
	m := canonicalParts.FindStringSubmatch(k)
	if m == nil {
		return mixColor{}, false
	}
	n := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	c := mixColor{n(m[1]) / 255, n(m[2]) / 255, n(m[3]) / 255, 1}
	if m[4] != "" {
		c.a = n(m[4])
	}
	return c, true
}

// mixScope resolves var() references for one appearance: every declared
// value of each custom property, in any sheet.
type mixScope map[string][]string

const maxMixVariants = 64

// evalColor evaluates a color expression: a literal, var() (every declared
// value of the property, or the fallback when it is never declared) or a
// nested color-mix(). It returns every value the expression can take.
func (s mixScope) evalColor(expr string, depth int) ([]mixColor, error) {
	expr = strings.TrimSpace(expr)
	if depth > 16 {
		return nil, fmt.Errorf("custom property references nest too deeply in %q", expr)
	}
	lower := strings.ToLower(expr)
	switch {
	case strings.HasPrefix(lower, "var(") && strings.HasSuffix(expr, ")"):
		inner := expr[4 : len(expr)-1]
		name, fallback, hasFallback := strings.Cut(inner, ",")
		name = strings.TrimSpace(name)
		values, ok := s[name]
		if !ok {
			if !hasFallback {
				return nil, fmt.Errorf("%s is not declared", name)
			}
			values = []string{fallback}
		}
		var out []mixColor
		for _, v := range values {
			cs, err := s.evalColor(v, depth+1)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			out = append(out, cs...)
		}
		return dedupeColors(out), nil
	case strings.HasPrefix(lower, "color-mix(") && strings.HasSuffix(expr, ")"):
		return s.evalMix(expr[len("color-mix("):len(expr)-1], depth)
	}
	c, ok := literalMixColor(expr)
	if !ok {
		return nil, fmt.Errorf("%q is not a color the contract can evaluate", expr)
	}
	return []mixColor{c}, nil
}

// splitTop splits s at top-level commas.
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

var mixPercent = regexp.MustCompile(`(?:^|\s)(-?(?:\d+\.?\d*|\.\d+))%\s*$|^\s*(-?(?:\d+\.?\d*|\.\d+))%(?:\s|$)`)

// mixArgument separates a color-mix() argument into its color and optional
// percentage (written before or after the color).
func mixArgument(arg string) (string, float64, bool, error) {
	arg = strings.TrimSpace(arg)
	m := mixPercent.FindStringSubmatchIndex(arg)
	if m == nil {
		return arg, 0, false, nil
	}
	var num string
	if m[2] >= 0 {
		num = arg[m[2]:m[3]]
	} else {
		num = arg[m[4]:m[5]]
	}
	p, err := strconv.ParseFloat(num, 64)
	if err != nil || p < 0 || p > 100 {
		return "", 0, false, fmt.Errorf("percentage %q out of range", num)
	}
	color := strings.TrimSpace(arg[:m[0]] + arg[m[1]:])
	return color, p / 100, true, nil
}

// evalMix evaluates the inside of color-mix(...) in sRGB or linear sRGB
// with premultiplied alpha, as CSS Color 5 defines it.
func (s mixScope) evalMix(inner string, depth int) ([]mixColor, error) {
	parts := splitTop(inner)
	if len(parts) != 3 {
		return nil, fmt.Errorf("color-mix(%s) needs a color space and two colors", inner)
	}
	space := strings.Join(strings.Fields(strings.ToLower(parts[0])), " ")
	linear := false
	switch space {
	case "in srgb":
	case "in srgb-linear":
		linear = true
	default:
		return nil, fmt.Errorf("color-mix %q: only srgb and srgb-linear are evaluated", space)
	}
	c1, p1, has1, err := mixArgument(parts[1])
	if err != nil {
		return nil, err
	}
	c2, p2, has2, err := mixArgument(parts[2])
	if err != nil {
		return nil, err
	}
	switch {
	case !has1 && !has2:
		p1, p2 = 0.5, 0.5
	case !has1:
		p1 = 1 - p2
	case !has2:
		p2 = 1 - p1
	}
	sum := p1 + p2
	if sum <= 0 {
		return nil, fmt.Errorf("color-mix percentages sum to zero")
	}
	alphaScale := 1.0
	if sum < 1 {
		alphaScale = sum
	}
	p1, p2 = p1/sum, p2/sum
	as, err := s.evalColor(c1, depth+1)
	if err != nil {
		return nil, err
	}
	bs, err := s.evalColor(c2, depth+1)
	if err != nil {
		return nil, err
	}
	if len(as)*len(bs) > maxMixVariants {
		return nil, fmt.Errorf("color-mix has more than %d possible values", maxMixVariants)
	}
	toSpace := func(v float64) float64 {
		if !linear {
			return v
		}
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	fromSpace := func(v float64) float64 {
		if !linear {
			return v
		}
		if v <= 0.0031308 {
			return v * 12.92
		}
		return 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	var out []mixColor
	for _, a := range as {
		for _, b := range bs {
			alpha := a.a*p1 + b.a*p2
			c := mixColor{a: alpha * alphaScale}
			if alpha > 0 {
				ch := func(x, y float64) float64 {
					return fromSpace((toSpace(x)*a.a*p1 + toSpace(y)*b.a*p2) / alpha)
				}
				c.r, c.g, c.b = ch(a.r, b.r), ch(a.g, b.g), ch(a.b, b.b)
			}
			out = append(out, c)
		}
	}
	return dedupeColors(out), nil
}

func dedupeColors(cs []mixColor) []mixColor {
	seen := map[string]bool{}
	var out []mixColor
	for _, c := range cs {
		if k := c.String(); !seen[k] {
			seen[k] = true
			out = append(out, c)
		}
	}
	return out
}

// mixExpressions finds the outermost color-mix() expressions in a value.
func mixExpressions(value string) []string {
	var out []string
	lower := strings.ToLower(value)
	for i := 0; i < len(value); {
		j := strings.Index(lower[i:], "color-mix(")
		if j < 0 {
			break
		}
		start := i + j
		depth := 0
		end := -1
		for k := start + len("color-mix"); k < len(value); k++ {
			if value[k] == '(' {
				depth++
			} else if value[k] == ')' {
				if depth--; depth == 0 {
					end = k + 1
					break
				}
			}
		}
		if end < 0 {
			out = append(out, value[start:])
			break
		}
		out = append(out, value[start:end])
		i = end
	}
	return out
}

// scopeOf collects every custom property declaration of a set of sheets.
func scopeOf(texts []string) (mixScope, error) {
	s := mixScope{}
	for _, text := range texts {
		spans, err := declarationSpans(text)
		if err != nil {
			return nil, refuse("%v", err)
		}
		for _, d := range spans {
			if strings.HasPrefix(d.property, "--") {
				v := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(stripCSSComments(text[d.start:d.end])), "!important"))
				s[d.property] = append(s[d.property], v)
			}
		}
	}
	return s, nil
}

// checkMixes evaluates every color-mix() of the sentinel sheets with the
// sentinels and with each appearance's sheets, and refuses a mix the
// contract cannot evaluate or whose sentinel value comes within half an
// 8-bit step of a sentinel or a forbidden (content) color.
func checkMixes(sentinelSheets []Sheet, appearanceSheets [][]Sheet, sentinels []string, forbidden map[string]bool) ([]Mix, error) {
	texts := func(sheets []Sheet) []string {
		var out []string
		for _, s := range sheets {
			out = append(out, s.Text)
		}
		return out
	}
	sentinelScope, err := scopeOf(texts(sentinelSheets))
	if err != nil {
		return nil, err
	}
	var scopes []mixScope
	for _, sheets := range appearanceSheets {
		sc, err := scopeOf(texts(sheets))
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, sc)
	}
	var avoid []mixColor
	for k := range forbidden {
		if c, ok := literalMixColor(k); ok {
			avoid = append(avoid, c)
		}
	}
	var sentinelColors []mixColor
	for _, s := range sentinels {
		if c, ok := literalMixColor(s); ok {
			avoid = append(avoid, c)
			sentinelColors = append(sentinelColors, c)
		}
	}
	join := func(cs []mixColor) string {
		var parts []string
		for _, c := range cs {
			parts = append(parts, c.String())
		}
		sort.Strings(parts)
		return strings.Join(parts, " | ")
	}
	var out []Mix
	for si, sheet := range sentinelSheets {
		spans, err := declarationSpans(sheet.Text)
		if err != nil {
			return nil, refuse("%v", err)
		}
		// The sheets share their skeleton, so the declarations of every
		// appearance's version of this sheet line up with the sentinel's.
		var appearanceSpans [][]declSpan
		for _, sheets := range appearanceSheets {
			as, err := declarationSpans(sheets[si].Text)
			if err != nil {
				return nil, refuse("%v", err)
			}
			if len(as) != len(spans) {
				return nil, refuse("%s: declarations differ between appearances", sheet.Href)
			}
			appearanceSpans = append(appearanceSpans, as)
		}
		for di, d := range spans {
			exprs := mixExpressions(stripCSSComments(sheet.Text[d.start:d.end]))
			for mi, expr := range exprs {
				m := Mix{Sheet: sheet.Href, Property: d.property, Expression: strings.Join(strings.Fields(expr), " ")}
				got, err := sentinelScope.evalColor(expr, 0)
				if err != nil {
					return nil, refuse("%s: %s: %v", sheet.Href, d.property, err)
				}
				for _, c := range got {
					for _, f := range avoid {
						if math.Abs(c.r-f.r) < 0.5/255 && math.Abs(c.g-f.g) < 0.5/255 && math.Abs(c.b-f.b) < 0.5/255 &&
							math.Abs(c.a-f.a) < 0.5/255 {
							return nil, &mixCollision{refuse("%s: %s: the sentinel value of %s is indistinguishable from a sentinel or content color",
								sheet.Href, d.property, m.Expression).(*Refusal)}
						}
					}
				}
				m.Sentinel = join(got)
				for ai, sc := range scopes {
					text := appearanceSheets[ai][si].Text
					ad := appearanceSpans[ai][di]
					aexprs := mixExpressions(stripCSSComments(text[ad.start:ad.end]))
					if ad.property != d.property || len(aexprs) != len(exprs) {
						return nil, refuse("%s: %s differs between appearances beyond paint roles", sheet.Href, d.property)
					}
					cs, err := sc.evalColor(aexprs[mi], 0)
					if err != nil {
						return nil, refuse("%s: %s: %v", sheet.Href, d.property, err)
					}
					// The printed PDFs are scanned for sentinel colors, so no
					// appearance's own value may look like one.
					for _, c := range cs {
						for _, f := range sentinelColors {
							if math.Abs(c.r-f.r) < 0.5/255 && math.Abs(c.g-f.g) < 0.5/255 && math.Abs(c.b-f.b) < 0.5/255 {
								return nil, refuse("%s: %s: a value of %s cannot be told from a sentinel color", sheet.Href, d.property, m.Expression)
							}
						}
					}
					m.Values = append(m.Values, join(cs))
				}
				out = append(out, m)
			}
		}
	}
	return dedupeMixes(out), nil
}

func dedupeMixes(in []Mix) []Mix {
	seen := map[string]bool{}
	var out []Mix
	for _, m := range in {
		k := m.Sheet + "\x00" + m.Property + "\x00" + m.Expression
		if !seen[k] {
			seen[k] = true
			out = append(out, m)
		}
	}
	return out
}

var srgbValue = regexp.MustCompile(`^color\(srgb ([0-9.]+) ([0-9.]+) ([0-9.]+)(?: / [0-9.]+)?\)$`)

// SentinelColors lists every color a sentinel layout can paint and no
// appearance may print: each color role's sentinel and each value a
// color-mix() takes with the sentinels, as sRGB components in [0, 1].
func (s *RoleSet) SentinelColors() [][3]float64 {
	var out [][3]float64
	for _, r := range s.Roles {
		if r.Kind != RoleColor {
			continue
		}
		if c, ok := literalMixColor(r.Sentinel); ok {
			out = append(out, [3]float64{c.r, c.g, c.b})
		}
	}
	for _, m := range s.Mixes {
		for _, v := range strings.Split(m.Sentinel, " | ") {
			if p := srgbValue.FindStringSubmatch(v); p != nil {
				var c [3]float64
				for i := range c {
					c[i], _ = strconv.ParseFloat(p[i+1], 64)
				}
				out = append(out, c)
			}
		}
	}
	return out
}

// mixCollision is a refusal the allocator can avoid by choosing other
// sentinels.
type mixCollision struct{ r *Refusal }

func (m *mixCollision) Error() string { return m.r.Error() }
func (m *mixCollision) Unwrap() error { return m.r }

// themeMixValues evaluates every color-mix() of every appearance with that
// appearance's own values (expressions it cannot evaluate are left to
// checkMixes, which refuses them).
func themeMixValues(docs []*Document) []mixColor {
	var out []mixColor
	for _, d := range docs {
		var texts []string
		for _, sh := range d.Sheets {
			texts = append(texts, sh.Text)
		}
		scope, err := scopeOf(texts)
		if err != nil {
			continue
		}
		for _, text := range texts {
			spans, err := declarationSpans(text)
			if err != nil {
				continue
			}
			for _, sp := range spans {
				for _, expr := range mixExpressions(stripCSSComments(text[sp.start:sp.end])) {
					if cs, err := scope.evalColor(expr, 0); err == nil {
						out = append(out, cs...)
					}
				}
			}
		}
	}
	return out
}
