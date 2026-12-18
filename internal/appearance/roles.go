package appearance

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Role-based appearances (renderer driver only; see "Role-based appearances"
// in docs/architecture/renderer-driver-design.md). Every paint value in the
// stylesheets is a role, identified by its position: each color literal in a
// declaration value (custom properties included, so scoped declarations are
// their own roles), each numeric custom property whose consumers are all
// numeric paint properties, and each color-scheme value. The publication is
// laid out once with a sentinel value in every role and every appearance,
// the primary included, is derived by replacing each sentinel with that
// appearance's value for the role.

// RoleKind is what a role holds.
type RoleKind string

const (
	RoleColor   RoleKind = "color"
	RoleNumber  RoleKind = "number"
	RoleKeyword RoleKind = "keyword"
)

// Role is one paint position and its value in every appearance.
type Role struct {
	Sheet    string   `json:"sheet"`
	Property string   `json:"property"`
	Kind     RoleKind `json:"kind"`
	Sentinel string   `json:"sentinel"`
	Values   []string `json:"values"` // one per appearance, as authored
}

// RoleSet is the outcome of the role contract.
type RoleSet struct {
	Appearances []string `json:"appearances"`
	Roles       []Role   `json:"roles"`
	// Sheets maps each linked stylesheet (href) to its sentinel version.
	Sheets map[string]string `json:"-"`
	// Images maps each appearance to its theme image map (primary src to
	// that appearance's src).
	Images map[string]map[string]string `json:"images"`
	// Mixes lists every color-mix() with its sentinel and appearance values.
	Mixes []Mix `json:"mixes,omitempty"`
	// Ignored lists inert custom properties left out of the comparison.
	Ignored []IgnoredProperty `json:"ignored,omitempty"`
	// Materialized lists page background rules added with their initial
	// value to the appearances that lack them.
	Materialized []MaterializedRule `json:"materialized,omitempty"`
}

// Replacements returns the sentinel-to-value pairs of one appearance,
// longest sentinel first, so no sentinel is a prefix problem for another.
func (s *RoleSet) Replacements(appearance int) [][2]string {
	var out [][2]string
	for _, r := range s.Roles {
		out = append(out, [2]string{r.Sentinel, r.Values[appearance]})
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i][0]) > len(out[j][0]) })
	return out
}

// Sentinels lists every sentinel (for the residue check).
func (s *RoleSet) Sentinels() []string {
	var out []string
	for _, r := range s.Roles {
		out = append(out, r.Sentinel)
	}
	return out
}

var paintValueProperties = map[string]bool{
	"color": true, "background": true, "background-color": true, "border": true, "border-color": true,
	"border-top": true, "border-right": true, "border-bottom": true, "border-left": true,
	"border-top-color": true, "border-right-color": true, "border-bottom-color": true, "border-left-color": true,
	"outline": true, "outline-color": true, "text-decoration": true, "text-decoration-color": true,
	"text-emphasis": true, "text-emphasis-color": true, "column-rule": true, "column-rule-color": true,
	"caret-color": true, "fill": true, "stroke": true, "stop-color": true, "flood-color": true,
	"lighting-color": true, "-webkit-text-stroke": true, "-webkit-text-stroke-color": true,
	"-webkit-text-fill-color": true, "box-shadow": true, "text-shadow": true,
}

var numericPaintProperties = map[string]bool{
	"opacity": true, "fill-opacity": true, "stroke-opacity": true, "stop-opacity": true, "stroke-width": true,
}

// Constructs the role contract refuses: their value would depend on the
// element, the browser's preferences or functions without an exact
// evaluation here.
var unsupportedPaint = regexp.MustCompile(`(?i)(?:^|[^-\w])(?:(light-dark|lab|lch|oklab|oklch|hwb|color|device-cmyk)\(|from\s|(canvas|canvastext|linktext|visitedtext|activetext|buttonface|buttontext|field|fieldtext|highlight|highlighttext|graytext|mark|marktext|accentcolor|accentcolortext)\b)`)

var numericValue = regexp.MustCompile(`^-?(?:\d+\.?\d*|\.\d+)([a-z%]*)$`)
var varUse = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)`)

type declSpan struct {
	property   string
	start, end int // value byte offsets in the sheet text
	nameStart  int // where the declaration's statement begins
}

// declarationSpans lists every declaration's property and value span.
// Comments are blanked first (offsets kept), so a comment before, between
// or inside declarations, even one holding ':', ';' or braces, is never
// read as part of a property name or as a statement boundary; strings are
// skipped. Selectors and at-rule preludes are not values. Value spans may
// still contain comments; callers strip them.
func declarationSpans(text string) ([]declSpan, error) {
	blank, err := blankComments(text)
	if err != nil {
		return nil, err
	}
	var out []declSpan
	segStart := 0
	depth := 0
	flush := func(end int) {
		if depth == 0 {
			return
		}
		seg := blank[segStart:end]
		colon := strings.IndexByte(seg, ':')
		if colon < 0 {
			return
		}
		name := strings.TrimSpace(seg[:colon])
		if name == "" || strings.HasPrefix(name, "@") {
			return
		}
		if !strings.HasPrefix(name, "--") {
			name = strings.ToLower(name)
		}
		lead := len(seg[:colon]) - len(strings.TrimLeft(seg[:colon], " \t\n\r\f"))
		out = append(out, declSpan{property: name, start: segStart + colon + 1, end: end, nameStart: segStart + lead})
	}
	for i := 0; i < len(blank); i++ {
		c := blank[i]
		switch {
		case c == '"' || c == '\'':
			i = stringEnd(blank, i)
		case c == '(':
			// Skip a parenthesized group (url(), functions) as a unit.
			level := 0
			for j := i; j < len(blank); j++ {
				switch blank[j] {
				case '(':
					level++
				case ')':
					level--
				case '"', '\'':
					j = stringEnd(blank, j)
				}
				if level == 0 {
					i = j
					break
				}
			}
		case c == '{':
			depth++
			segStart = i + 1
		case c == '}':
			flush(i)
			depth--
			segStart = i + 1
		case c == ';':
			flush(i)
			segStart = i + 1
		}
	}
	return out, nil
}

// blankComments replaces every /* */ comment outside strings with spaces,
// keeping every offset.
func blankComments(text string) (string, error) {
	b := []byte(text)
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '"' || b[i] == '\'':
			i = stringEnd(text, i)
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return "", fmt.Errorf("unterminated comment")
			}
			stop := i + 2 + end + 2
			for k := i; k < stop; k++ {
				if b[k] != '\n' {
					b[k] = ' '
				}
			}
			i = stop - 1
		}
	}
	return string(b), nil
}

func stripCSSComments(s string) string {
	t, err := stripComments(s)
	if err != nil {
		return s
	}
	return t
}

type token struct{ start, end int }

var hexToken = regexp.MustCompile(`#[0-9A-Fa-f]{3,8}\b`)
var funcToken = regexp.MustCompile(`(?i)\b(rgba?|hsla?)\(`)
var identToken = regexp.MustCompile(`[A-Za-z][A-Za-z-]*`)

// colorTokens finds the color literals in one declaration value.
func colorTokens(text string, d declSpan) ([]token, error) {
	value := text[d.start:d.end]
	masked := []byte(value)
	// Blank out strings, comments and url() contents so nothing inside them matches.
	for i := 0; i < len(value); i++ {
		switch {
		case value[i] == '/' && i+1 < len(value) && value[i+1] == '*':
			j := strings.Index(value[i+2:], "*/")
			end := len(value)
			if j >= 0 {
				end = i + 2 + j + 2
			}
			for k := i; k < end; k++ {
				masked[k] = ' '
			}
			i = end - 1
		case value[i] == '"' || value[i] == '\'':
			j := i + 1
			for j < len(value) && value[j] != value[i] {
				if value[j] == '\\' {
					j++
				}
				j++
			}
			for k := i; k <= j && k < len(value); k++ {
				masked[k] = ' '
			}
			i = j
		case strings.HasPrefix(strings.ToLower(value[i:min(i+4, len(value))]), "url("):
			j := i + 4
			for j < len(value) && value[j] != ')' {
				masked[j] = ' '
				j++
			}
			i = j
		}
	}
	mv := string(masked)
	var out []token
	for _, m := range hexToken.FindAllStringIndex(mv, -1) {
		if _, ok := Canonical(mv[m[0]:m[1]]); ok {
			out = append(out, token{d.start + m[0], d.start + m[1]})
		}
	}
	for _, m := range funcToken.FindAllStringIndex(mv, -1) {
		depth, end := 0, -1
		for j := m[1] - 1; j < len(mv); j++ {
			if mv[j] == '(' {
				depth++
			} else if mv[j] == ')' {
				depth--
				if depth == 0 {
					end = j + 1
					break
				}
			}
		}
		if end < 0 {
			return nil, refuse("unterminated color function in %s", d.property)
		}
		lit := mv[m[0]:end]
		if strings.Contains(lit, "var(") {
			return nil, refuse("%s: var() inside %s is not supported", d.property, lit)
		}
		if _, ok := Canonical(lit); !ok {
			return nil, refuse("%s: color %q cannot be evaluated exactly", d.property, lit)
		}
		out = append(out, token{d.start + m[0], d.start + end})
	}
	if paintValueProperties[d.property] || strings.HasPrefix(d.property, "--") {
		for _, m := range identToken.FindAllStringIndex(mv, -1) {
			if m[0] > 0 && (mv[m[0]-1] == '-' || mv[m[0]-1] == '#' || isNameChar(mv[m[0]-1])) {
				continue
			}
			if m[1] < len(mv) && mv[m[1]] == '(' {
				continue
			}
			if _, ok := named[strings.ToLower(mv[m[0]:m[1]])]; ok || strings.EqualFold(mv[m[0]:m[1]], "transparent") {
				out = append(out, token{d.start + m[0], d.start + m[1]})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	for i := 1; i < len(out); i++ {
		if out[i].start < out[i-1].end {
			return nil, refuse("%s: overlapping color tokens", d.property)
		}
	}
	return out, nil
}

func isNameChar(c byte) bool {
	return c == '_' || c == '-' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

type sheetRoles struct {
	text     string
	tokens   []token
	kinds    []RoleKind
	props    []string
	skeleton string
}

// scanSheet finds the roles of one stylesheet and its skeleton (the text
// with comments removed, whitespace collapsed and every role replaced by a
// placeholder), which must be identical in every appearance.
func scanSheet(text string, numeric map[string]bool) (*sheetRoles, error) {
	spans, err := declarationSpans(text)
	if err != nil {
		return nil, refuse("%v", err)
	}
	s := &sheetRoles{text: text}
	for _, d := range spans {
		value := strings.TrimSpace(stripCSSComments(text[d.start:d.end]))
		if unsupportedPaint.MatchString(value) && (paintValueProperties[d.property] || strings.HasPrefix(d.property, "--")) {
			return nil, refuse("%s: %q is not supported by the role contract", d.property, value)
		}
		switch {
		case d.property == "color-scheme":
			lead := strings.Index(text[d.start:d.end], value)
			s.tokens = append(s.tokens, token{d.start + lead, d.start + lead + len(value)})
			s.kinds = append(s.kinds, RoleKeyword)
			s.props = append(s.props, d.property)
			continue
		case strings.HasPrefix(d.property, "--") && numeric[d.property]:
			if !numericValue.MatchString(value) {
				return nil, refuse("%s: numeric paint value %q is not a plain number", d.property, value)
			}
			lead := strings.Index(text[d.start:d.end], value)
			s.tokens = append(s.tokens, token{d.start + lead, d.start + lead + len(value)})
			s.kinds = append(s.kinds, RoleNumber)
			s.props = append(s.props, d.property)
			continue
		}
		toks, err := colorTokens(text, d)
		if err != nil {
			return nil, err
		}
		for _, t := range toks {
			s.tokens = append(s.tokens, t)
			s.kinds = append(s.kinds, RoleColor)
			s.props = append(s.props, d.property)
		}
	}
	order := make([]int, len(s.tokens))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return s.tokens[order[a]].start < s.tokens[order[b]].start })
	var tokens []token
	var kinds []RoleKind
	var props []string
	for _, i := range order {
		tokens, kinds, props = append(tokens, s.tokens[i]), append(kinds, s.kinds[i]), append(props, s.props[i])
	}
	s.tokens, s.kinds, s.props = tokens, kinds, props
	var b strings.Builder
	at := 0
	for _, t := range s.tokens {
		b.WriteString(text[at:t.start])
		b.WriteString("\x00")
		at = t.end
	}
	b.WriteString(text[at:])
	s.skeleton = cssSkeleton(stripCSSComments(b.String()))
	return s, nil
}

// numericRoles finds custom properties whose values are numbers and whose
// consumers (through var(), transitively) are all numeric paint properties.
func numericRoles(texts []string) (map[string]bool, error) {
	consumers := map[string]map[string]bool{}
	values := map[string][]string{}
	for _, text := range texts {
		spans, err := declarationSpans(text)
		if err != nil {
			return nil, refuse("%v", err)
		}
		for _, d := range spans {
			value := strings.TrimSpace(stripCSSComments(text[d.start:d.end]))
			if strings.HasPrefix(d.property, "--") {
				values[d.property] = append(values[d.property], value)
			}
			for _, m := range varUse.FindAllStringSubmatch(value, -1) {
				if consumers[m[1]] == nil {
					consumers[m[1]] = map[string]bool{}
				}
				consumers[m[1]][d.property] = true
			}
		}
	}
	var paintOnly func(name string, seen map[string]bool) bool
	paintOnly = func(name string, seen map[string]bool) bool {
		if seen[name] {
			return false
		}
		seen[name] = true
		if len(consumers[name]) == 0 {
			return false
		}
		for c := range consumers[name] {
			if strings.HasPrefix(c, "--") {
				if !paintOnly(c, seen) {
					return false
				}
			} else if !numericPaintProperties[c] {
				return false
			}
		}
		return true
	}
	out := map[string]bool{}
	for name, vals := range values {
		numeric := true
		for _, v := range vals {
			if !numericValue.MatchString(v) {
				numeric = false
			}
		}
		if numeric && paintOnly(name, map[string]bool{}) {
			out[name] = true
		}
	}
	return out, nil
}

// CheckRoles runs the role contract over every appearance (primary first)
// and allocates the sentinels.
func CheckRoles(docs []*Document, names []string) (*RoleSet, error) {
	// A color-mix() of sentinels can land near a sentinel or a content
	// color; allocation then starts again further along the sequence, a
	// bounded number of times, before the contract refuses.
	var err error
	for attempt := 0; attempt < sentinelAttempts; attempt++ {
		var set *RoleSet
		set, err = checkRoles(docs, names, attempt*1009)
		var collision *mixCollision
		if !errors.As(err, &collision) {
			return set, err
		}
	}
	return nil, err
}

const sentinelAttempts = 8

func checkRoles(docs []*Document, names []string, offset int) (*RoleSet, error) {
	primary := docs[0]
	set := &RoleSet{Appearances: names, Sheets: map[string]string{}, Images: map[string]map[string]string{}}
	for i, d := range docs {
		images := map[string]string{}
		if i > 0 {
			var err error
			if images, err = documentContract(primary, d); err != nil {
				return nil, err
			}
			if strings.Contains(d.HTML, "<style") {
				return nil, refuse("style elements are not supported by the role contract")
			}
		}
		set.Images[names[i]] = images
	}
	if hasFormControls(primary.HTML) {
		return nil, refuse("form controls are not supported by the role contract")
	}
	docs, ignored, materialized, err := prepareRoleSheets(docs, names)
	if err != nil {
		return nil, err
	}
	primary = docs[0]
	set.Ignored, set.Materialized = ignored, materialized
	forbidden := map[string]bool{}
	for _, c := range []string{"#000", "#fff", "transparent", "rgb(0, 0, 238)", "rgb(85, 26, 139)", "rgb(255, 0, 0)"} {
		k, _ := Canonical(c)
		forbidden[k] = true
	}
	for c := range unchangedHTMLColors(primary.HTML) {
		forbidden[c] = true
	}
	for _, m := range literalColor.FindAllString(primary.HTML, -1) {
		if k, ok := Canonical(m); ok {
			forbidden[k] = true
		}
	}
	for _, d := range docs {
		for _, src := range srcValues(d.HTML) {
			if strings.HasSuffix(strings.ToLower(src), ".svg") {
				if p, err := localPath(d.Dir, src); err == nil {
					if b, err := os.ReadFile(p); err == nil {
						for _, c := range literalColor.FindAllString(string(b), -1) {
							if k, ok := Canonical(c); ok {
								forbidden[k] = true
							}
						}
					}
				}
			}
		}
	}
	// Pass 1: every sheet's roles and structure, so every literal color of
	// every appearance is known before any sentinel is allocated.
	allScans := make([][]*sheetRoles, len(primary.Sheets))
	for si := range primary.Sheets {
		var texts []string
		for _, d := range docs {
			texts = append(texts, d.Sheets[si].Text)
		}
		numeric, err := numericRoles(texts)
		if err != nil {
			return nil, err
		}
		var scans []*sheetRoles
		for di, text := range texts {
			if _, err := sheetRules(docs[di].Sheets[si], docs[di].Dir); err != nil {
				return nil, err
			}
			sc, err := scanSheet(text, numeric)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", names[di], err)
			}
			scans = append(scans, sc)
			for i, t := range sc.tokens {
				if sc.kinds[i] == RoleColor {
					if k, ok := Canonical(text[t.start:t.end]); ok {
						forbidden[k] = true
					}
				}
			}
		}
		for di := 1; di < len(scans); di++ {
			if scans[di].skeleton != scans[0].skeleton || len(scans[di].tokens) != len(scans[0].tokens) {
				return nil, refuse("%s: %s differs from %s beyond paint roles: %s", primary.Sheets[si].Href, names[di], names[0],
					skeletonDifference(scans[0].skeleton, scans[di].skeleton, names[0], names[di]))
			}
			for i := range scans[0].kinds {
				if scans[di].kinds[i] != scans[0].kinds[i] {
					return nil, refuse("%s: role %d is a %s in %s and a %s in %s", primary.Sheets[si].Href, i,
						scans[0].kinds[i], names[0], scans[di].kinds[i], names[di])
				}
			}
		}
		allScans[si] = scans
	}
	// Sentinels keep more than one 8-bit step (in some channel) from every
	// content color and every value a theme's color-mix() takes, so no
	// theme value can be mistaken for a sentinel in the printed PDF.
	avoid := []mixColor{}
	for k := range forbidden {
		if c, ok := literalMixColor(k); ok {
			avoid = append(avoid, c)
		}
	}
	avoid = append(avoid, themeMixValues(docs)...)
	colorN, numberN, keywordN := offset, 0, 0
	for si := range primary.Sheets {
		scans := allScans[si]
		// Numeric roles keep their unit, which must be the same everywhere.
		var b strings.Builder
		at := 0
		p := scans[0]
		for i, t := range p.tokens {
			role := Role{Sheet: primary.Sheets[si].Href, Property: p.props[i], Kind: p.kinds[i]}
			for _, sc := range scans {
				role.Values = append(role.Values, sc.text[sc.tokens[i].start:sc.tokens[i].end])
			}
			switch role.Kind {
			case RoleColor:
				role.Sentinel = nextSentinel(&colorN, forbidden, avoid)
			case RoleNumber:
				unit := numericValue.FindStringSubmatch(role.Values[0])[1]
				for _, v := range role.Values {
					if numericValue.FindStringSubmatch(v)[1] != unit {
						return nil, refuse("%s: numeric role %s changes unit between appearances", role.Sheet, role.Property)
					}
				}
				numberN++
				role.Sentinel = fmt.Sprintf("1.%04d%s", 1000+numberN, unit)
			case RoleKeyword:
				keywordN++
				role.Sentinel = fmt.Sprintf("bibliomatics-role-%d", keywordN)
			}
			set.Roles = append(set.Roles, role)
			b.WriteString(p.text[at:t.start])
			b.WriteString(role.Sentinel)
			at = t.end
		}
		b.WriteString(p.text[at:])
		set.Sheets[primary.Sheets[si].Href] = b.String()
	}
	if len(set.Roles) == 0 {
		return nil, refuse("no paint roles found")
	}
	var sentinelSheets []Sheet
	var appearanceSheets [][]Sheet
	for _, sh := range primary.Sheets {
		sentinelSheets = append(sentinelSheets, Sheet{Href: sh.Href, Text: set.Sheets[sh.Href]})
	}
	for _, d := range docs {
		appearanceSheets = append(appearanceSheets, d.Sheets)
	}
	mixes, err := checkMixes(sentinelSheets, appearanceSheets, set.Sentinels(), forbidden)
	if err != nil {
		return nil, err
	}
	set.Mixes = mixes
	return set, nil
}

var literalColor = regexp.MustCompile(`#[0-9A-Fa-f]{3,8}\b|(?i)\b(?:rgba?|hsla?)\([^)]*\)`)
var formControl = regexp.MustCompile(`(?i)<(input|select|textarea|button|meter|progress)\b`)

func hasFormControls(html string) bool { return formControl.MatchString(html) }

// nextSentinel returns the next unused opaque color, written exactly as the
// browser serializes it, so the same text appears in authored custom
// properties and in resolved values. It skips forbidden colors and any
// color within one 8-bit step, in every channel, of a color to avoid.
func nextSentinel(n *int, forbidden map[string]bool, avoid []mixColor) string {
	for {
		k := *n
		*n++
		r, g, b := (k*61+17)%256, (k*97+29)%256, (k*151+43)%256
		s := fmt.Sprintf("rgb(%d, %d, %d)", r, g, b)
		c, _ := Canonical(s)
		if forbidden[c] || nearAny(float64(r), float64(g), float64(b), avoid) {
			continue
		}
		forbidden[c] = true
		return s
	}
}

// nearAny reports whether an 8-bit color is within one step, in every
// channel, of any of the colors (components in [0, 1]).
func nearAny(r, g, b float64, colors []mixColor) bool {
	for _, c := range colors {
		if math.Abs(r-c.r*255) <= 1+1e-9 && math.Abs(g-c.g*255) <= 1+1e-9 && math.Abs(b-c.b*255) <= 1+1e-9 {
			return true
		}
	}
	return false
}
