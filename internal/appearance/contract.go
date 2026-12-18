package appearance

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Refusal explains why an appearance cannot be derived from the primary
// layout. It is an ordinary outcome, not an error of the tool.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return r.Reason }

func refuse(format string, args ...any) error {
	return &Refusal{Reason: fmt.Sprintf(format, args...)}
}

// PageSet sets (or, with a nil Value, removes) one page-context paint
// property on every element matching Target in each laid-out page.
type PageSet struct {
	Target   string  `json:"target"`
	Property string  `json:"property"`
	Value    *string `json:"value"`
}

// Transform is the paint-only change from the primary appearance to one
// derived appearance, in the form the browser hook applies it.
type Transform struct {
	// Palette maps primary color literals to derived ones, by value.
	Palette [][2]string `json:"palette"`
	PageSet []PageSet   `json:"pageSet"`
	// Images maps a primary image source (as written in the HTML) to the
	// derived appearance's source, relative to the derived entry.
	Images map[string]string `json:"images"`
	// Residue lists primary colors that must not survive in a printed page.
	Residue       []string `json:"residue"`
	RequireMapped bool     `json:"require_mapped"`
	// ImageCount is how many img sources in the primary HTML are theme
	// images; the hook must replace exactly that many.
	ImageCount int `json:"image_count"`
}

// Paint longhands that cannot change geometry.
var paintProperties = map[string]bool{
	"color": true, "background-color": true, "border-top-color": true, "border-right-color": true,
	"border-bottom-color": true, "border-left-color": true, "outline-color": true,
	"text-decoration-color": true, "column-rule-color": true, "fill": true, "stroke": true,
	"caret-color": true, "text-emphasis-color": true,
}

var borderColors = []string{"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"}

// Shorthands whose color token is paint and whose other tokens are layout.
var shorthandColors = map[string][]string{
	"background": {"background-color"}, "border": borderColors,
	"border-top": {"border-top-color"}, "border-right": {"border-right-color"},
	"border-bottom": {"border-bottom-color"}, "border-left": {"border-left-color"},
	"outline": {"outline-color"}, "column-rule": {"column-rule-color"},
	"text-decoration": {"text-decoration-color"},
}

// PaintPattern matches the same longhands in the laid-out DOM's inline styles.
const PaintPattern = "^(color|background-color|border-(top|right|bottom|left)-color|outline-color|" +
	"text-decoration-color|column-rule-color|fill|stroke|caret-color|text-emphasis-color)$"

// Where Vivliostyle Core 2.47.2 writes @page paint in the laid-out DOM: the
// background on the bleed box, the color on the page box and on every
// margin box.
var pageTargets = map[string]string{
	"background-color": "[data-vivliostyle-bleed-box]",
	"color":            "[data-vivliostyle-page-box], [data-vivliostyle-page-margin-box]",
}

var (
	varRef     = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*(?:,\s*([^()]*(?:\([^()]*\)[^()]*)*))?\)`)
	urlRef     = regexp.MustCompile(`url\(\s*(?:"([^"]*)"|'([^']*)'|([^'")\s]+))\s*\)`)
	linkTag    = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	styleBlock = regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style>`)
	attribute  = regexp.MustCompile(`([A-Za-z_:][-A-Za-z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// Document is one appearance's converted entry HTML with the stylesheets it
// links, read from disk.
type Document struct {
	Entry  string
	Dir    string
	HTML   string
	Sheets []Sheet
}

// Sheet is one linked stylesheet.
type Sheet struct {
	Href string
	Path string
	Text string
}

// Load reads an entry HTML file and every stylesheet it links.
func Load(entry string) (*Document, error) {
	abs, err := filepath.Abs(entry)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	d := &Document{Entry: abs, Dir: filepath.Dir(abs), HTML: string(b)}
	for _, tag := range linkTag.FindAllString(d.HTML, -1) {
		attrs := attributes(tag)
		if !strings.Contains(" "+strings.ToLower(attrs["rel"])+" ", " stylesheet ") {
			continue
		}
		local, err := localPath(d.Dir, attrs["href"])
		if err != nil {
			return nil, err
		}
		text, err := os.ReadFile(local)
		if err != nil {
			return nil, err
		}
		d.Sheets = append(d.Sheets, Sheet{Href: attrs["href"], Path: local, Text: string(text)})
	}
	return d, nil
}

func attributes(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attribute.FindAllStringSubmatch(tag, -1) {
		out[strings.ToLower(m[1])] = m[2] + m[3]
	}
	return out
}

// localPath resolves a relative reference inside the publication directory.
func localPath(dir, ref string) (string, error) {
	if ref == "" || strings.Contains(ref, "://") || strings.HasPrefix(ref, "/") ||
		strings.HasPrefix(ref, "//") || strings.ContainsAny(ref, "?#\\") {
		return "", refuse("reference %q is not a relative path inside the publication", ref)
	}
	clean := path.Clean(ref)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", refuse("reference %q leaves the publication directory", ref)
	}
	return filepath.Join(dir, filepath.FromSlash(clean)), nil
}

// CheckDocuments decides whether derived can be printed from primary's
// layout and returns the transform. A *Refusal explains a "no"; other errors
// are I/O.
func CheckDocuments(primary, derived *Document) (Transform, error) {
	var t Transform
	images, err := documentContract(primary, derived)
	if err != nil {
		return t, err
	}
	var a, b []Rule
	for i := range primary.Sheets {
		ra, err := sheetRules(primary.Sheets[i], primary.Dir)
		if err != nil {
			return t, err
		}
		rb, err := sheetRules(derived.Sheets[i], derived.Dir)
		if err != nil {
			return t, err
		}
		if err := assetsMatch(primary.Dir, derived.Dir, primary.Sheets[i], derived.Sheets[i]); err != nil {
			return t, err
		}
		a, b = append(a, ra...), append(b, rb...)
	}
	// Style elements are identical in both (the HTML is), but their paint
	// takes part in the palette collision check.
	for _, m := range styleBlock.FindAllStringSubmatch(primary.HTML, -1) {
		rules, err := ParseCSS(m[1])
		if err != nil {
			return t, refuse("style element: %v", err)
		}
		a, b = append(a, rules...), append(b, rules...)
	}
	if a, err = substitute(a); err != nil {
		return t, err
	}
	if b, err = substitute(b); err != nil {
		return t, err
	}
	pa, err := projection(a)
	if err != nil {
		return t, err
	}
	pb, err := projection(b)
	if err != nil {
		return t, err
	}
	if len(pa) != len(pb) {
		return t, refuse("layout-affecting styles differ: %d rules against %d", len(pa), len(pb))
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return t, refuse("layout-affecting styles differ: %s against %s", pa[i], pb[i])
		}
	}
	sa, err := slots(a)
	if err != nil {
		return t, err
	}
	sb, err := slots(b)
	if err != nil {
		return t, err
	}
	t, err = derive(sa, sb, images, unchangedHTMLColors(primary.HTML))
	if err != nil {
		return t, err
	}
	t.ImageCount = themedImageCount(primary.HTML, images)
	return t, nil
}

// documentContract checks everything but the stylesheet paint: the HTML is
// equal except consistently mapped theme image sources of equal intrinsic
// size, equal sources name byte-identical files, and the same stylesheets
// are linked. It returns the image map.
func documentContract(primary, derived *Document) (map[string]string, error) {
	images, err := imageMap(primary.HTML, derived.HTML)
	if err != nil {
		return nil, err
	}
	if found := refusedAttributes(primary.HTML); found != "" {
		return nil, refuse("srcset, poster, xlink:href and data attributes are not supported (%s)", found)
	}
	for _, src := range srcValues(primary.HTML) {
		if strings.HasPrefix(src, "data:") {
			continue
		}
		if _, themed := images[imageKey(src)]; themed {
			continue
		}
		if err := sameFile(primary.Dir, derived.Dir, src); err != nil {
			return nil, err
		}
	}
	for old, new := range images {
		if err := sameSize(primary.Dir, old, derived.Dir, new); err != nil {
			return nil, err
		}
	}
	if len(primary.Sheets) != len(derived.Sheets) {
		return nil, refuse("the appearances link different stylesheets")
	}
	for i := range primary.Sheets {
		if primary.Sheets[i].Href != derived.Sheets[i].Href {
			return nil, refuse("the appearances link different stylesheets")
		}
	}
	return images, nil
}

func sheetRules(s Sheet, dir string) ([]Rule, error) {
	rules, err := ParseCSS(s.Text)
	if err != nil {
		return nil, refuse("%s: %v", s.Href, err)
	}
	for _, r := range rules {
		if r.Statement != "" && !strings.HasPrefix(strings.ToLower(r.Statement), "@charset") {
			return nil, refuse("%s: %s is not supported", s.Href, r.Statement)
		}
	}
	return rules, nil
}

// assetsMatch requires every local url() in both stylesheets to name
// byte-identical files (fonts and images can change layout or paint).
func assetsMatch(dirA, dirB string, a, b Sheet) error {
	refs := func(s Sheet) []string {
		var out []string
		for _, m := range urlRef.FindAllStringSubmatch(s.Text, -1) {
			out = append(out, m[1]+m[2]+m[3])
		}
		return out
	}
	ra, rb := refs(a), refs(b)
	if len(ra) != len(rb) {
		return refuse("%s: stylesheets reference different resources", a.Href)
	}
	for i := range ra {
		if ra[i] != rb[i] {
			return refuse("%s: stylesheets reference %q and %q", a.Href, ra[i], rb[i])
		}
		if strings.HasPrefix(ra[i], "data:") {
			continue
		}
		// Relative to the stylesheet, which itself is inside the publication.
		if err := sameFile(dirA, dirB, path.Join(path.Dir(a.Href), ra[i])); err != nil {
			return err
		}
	}
	return nil
}

func sameFile(dirA, dirB, ref string) error {
	pa, err := localPath(dirA, ref)
	if err != nil {
		return err
	}
	pb, err := localPath(dirB, ref)
	if err != nil {
		return err
	}
	x, err := os.ReadFile(pa)
	if err != nil {
		return refuse("resource %s: %v", ref, err)
	}
	y, err := os.ReadFile(pb)
	if err != nil {
		return refuse("resource %s: %v", ref, err)
	}
	if !bytes.Equal(x, y) {
		return refuse("resource %s differs between the appearances under the same name; give theme images distinct names", ref)
	}
	return nil
}

// imageMap returns {primary src: derived src} when the two documents differ
// only in src attribute values, mapped consistently. Both sides are
// publication-relative paths, cleaned (so "./images/a.svg" is
// "images/a.svg"); traversal, absolute paths and URLs are refused.
func imageMap(a, b string) (map[string]string, error) {
	pa, pb := srcSpans(a), srcSpans(b)
	if len(pa) != len(pb) {
		return nil, refuse("converted HTML differs beyond image sources")
	}
	out := map[string]string{}
	var unchanged []string
	ia, ib := 0, 0
	for i := range pa {
		if a[ia:pa[i][0]] != b[ib:pb[i][0]] {
			return nil, refuse("converted HTML differs beyond image sources")
		}
		x, y := a[pa[i][0]:pa[i][1]], b[pb[i][0]:pb[i][1]]
		if x == y {
			unchanged = append(unchanged, x)
		} else {
			for _, ref := range []string{x, y} {
				if _, err := localPath(".", ref); err != nil {
					return nil, err
				}
			}
			cx, cy := path.Clean(x), path.Clean(y)
			if prev, ok := out[cx]; ok && prev != cy {
				return nil, refuse("image %s maps to both %s and %s", cx, prev, cy)
			}
			out[cx] = cy
		}
		ia, ib = pa[i][1], pb[i][1]
	}
	if a[ia:] != b[ib:] {
		return nil, refuse("converted HTML differs beyond image sources")
	}
	// The browser swaps every image whose path is a themed source, so the
	// same image may not also stay unchanged elsewhere.
	for _, u := range unchanged {
		if _, themed := out[imageKey(u)]; themed {
			return nil, refuse("image %s is a theme image in one place and unchanged in another", imageKey(u))
		}
	}
	return out, nil
}

// imageKey is the image map key of a src value: its cleaned path when it is
// a relative path inside the publication, otherwise the value itself.
func imageKey(src string) string {
	if _, err := localPath(".", src); err != nil {
		return src
	}
	return path.Clean(src)
}

// themedImageCount counts the img sources of html that images replaces.
func themedImageCount(html string, images map[string]string) int {
	n := 0
	for _, src := range srcValues(html) {
		if _, ok := images[imageKey(src)]; ok {
			n++
		}
	}
	return n
}

func isRoot(prelude string) bool {
	root := false
	for _, sel := range strings.Split(prelude, ",") {
		switch strings.TrimSpace(sel) {
		case "html", ":root":
			root = true
		case "body":
		default:
			return false
		}
	}
	return root
}

// substitute replaces var() by root custom properties (html or :root,
// optionally grouped with body). Custom properties declared elsewhere depend
// on the element and are refused.
func substitute(rules []Rule) ([]Rule, error) {
	custom := map[string]string{}
	for _, r := range rules {
		for _, d := range r.Decls {
			if strings.HasPrefix(d.Property, "--") {
				if len(r.Context) != 1 || !isRoot(r.Context[0]) {
					return nil, refuse("custom property %s declared outside the root (%s)", d.Property, strings.Join(r.Context, " "))
				}
				custom[d.Property] = d.Value
			}
		}
	}
	var sub func(string, int) (string, error)
	sub = func(value string, depth int) (string, error) {
		if depth > 32 {
			return "", refuse("custom property cycle")
		}
		var failure error
		out := varRef.ReplaceAllStringFunc(value, func(match string) string {
			m := varRef.FindStringSubmatch(match)
			next, ok := custom[m[1]]
			if !ok {
				if !strings.Contains(match, ",") {
					failure = refuse("undefined custom property %s", m[1])
					return match
				}
				next = strings.TrimSpace(m[2])
			}
			v, err := sub(next, depth+1)
			if err != nil {
				failure = err
			}
			return v
		})
		if failure != nil {
			return "", failure
		}
		if strings.Contains(out, "var(") {
			return "", refuse("unsupported var() in %q", value)
		}
		return out, nil
	}
	out := make([]Rule, len(rules))
	for i, r := range rules {
		out[i] = Rule{Context: r.Context, Statement: r.Statement}
		for _, d := range r.Decls {
			v, err := sub(d.Value, 0)
			if err != nil {
				return nil, err
			}
			out[i].Decls = append(out[i].Decls, Decl{Property: d.Property, Value: v})
		}
	}
	return out, nil
}

func tokens(value string) []string {
	var out []string
	var buf strings.Builder
	depth := 0
	for _, c := range value {
		switch {
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		if c == ' ' && depth == 0 {
			if buf.Len() > 0 {
				out = append(out, buf.String())
			}
			buf.Reset()
			continue
		}
		buf.WriteRune(c)
	}
	if buf.Len() > 0 {
		out = append(out, buf.String())
	}
	return out
}

type paint struct {
	property string
	value    string
}

// split separates a declaration into its layout part (empty if none) and
// its paint longhands.
func split(d Decl) (string, []paint, error) {
	bare := strings.TrimSpace(strings.TrimSuffix(d.Value, "!important"))
	suffix := ""
	if bare != d.Value {
		suffix = " !important"
	}
	if strings.HasPrefix(d.Property, "--") {
		if _, ok := Canonical(bare); ok {
			return "", nil, nil
		}
		return d.Property + ": " + d.Value, nil, nil
	}
	if d.Property == "border-color" {
		if len(tokens(bare)) != 1 {
			return "", nil, refuse("border-color with several values: %q", d.Value)
		}
		var out []paint
		for _, p := range borderColors {
			out = append(out, paint{p, d.Value})
		}
		return "", out, nil
	}
	if paintProperties[d.Property] {
		return "", []paint{{d.Property, d.Value}}, nil
	}
	if longhands, ok := shorthandColors[d.Property]; ok {
		var colors, rest []string
		for _, tok := range tokens(bare) {
			if _, ok := Canonical(tok); ok {
				colors = append(colors, tok)
			} else {
				rest = append(rest, tok)
			}
		}
		if len(colors) > 1 {
			return "", nil, refuse("%s with several colors: %q", d.Property, d.Value)
		}
		layout := ""
		if len(rest) > 0 {
			layout = d.Property + ": " + strings.Join(rest, " ") + suffix
		}
		var out []paint
		if len(colors) == 1 {
			for _, p := range longhands {
				out = append(out, paint{p, colors[0] + suffix})
			}
		}
		return layout, out, nil
	}
	return d.Property + ": " + d.Value, nil, nil
}

// projection serializes every rule without its paint, dropping empty rules.
func projection(rules []Rule) ([]string, error) {
	var out []string
	for _, r := range rules {
		ctx := strings.Join(r.Context, " > ")
		if r.Statement != "" {
			out = append(out, ctx+" :: "+r.Statement)
			continue
		}
		var kept []string
		for _, d := range r.Decls {
			layout, _, err := split(d)
			if err != nil {
				return nil, err
			}
			if layout != "" {
				kept = append(kept, layout)
			}
		}
		if len(kept) > 0 {
			out = append(out, ctx+" { "+strings.Join(kept, "; ")+" }")
		}
	}
	return out, nil
}

type slotKey struct {
	context  string
	property string
}

type slotValue struct {
	key   slotKey
	value string
}

// slots lists every paint longhand by context, later declarations winning.
func slots(rules []Rule) ([]slotValue, error) {
	index := map[slotKey]int{}
	var out []slotValue
	for _, r := range rules {
		ctx := strings.Join(r.Context, " > ")
		for _, d := range r.Decls {
			_, paints, err := split(d)
			if err != nil {
				return nil, err
			}
			for _, p := range paints {
				k := slotKey{ctx, p.property}
				if i, ok := index[k]; ok {
					out[i].value = p.value
					continue
				}
				index[k] = len(out)
				out = append(out, slotValue{k, p.value})
			}
		}
	}
	return out, nil
}

func literal(value string) string {
	return strings.TrimSpace(strings.TrimSuffix(value, "!important"))
}

func pageContext(context string) bool {
	return strings.HasPrefix(context, "@page")
}

func rootColor(s []slotValue) string {
	found := ""
	for _, v := range s {
		if v.key.property != "color" || strings.Contains(v.key.context, " > ") {
			continue
		}
		for _, sel := range strings.Split(v.key.context, ",") {
			if s := strings.TrimSpace(sel); s == "html" || s == ":root" {
				found = v.value
			}
		}
	}
	return found
}

// unchangedHTMLColors collects colors used by inline style and color
// attributes, which are identical in every appearance and must not be
// recolored by the palette.
func unchangedHTMLColors(html string) map[string]bool {
	out := map[string]bool{}
	for _, t := range scanTags(html) {
		for _, a := range t.Attrs {
			switch a.Name {
			case "style":
				value, err := stripComments(a.Value)
				if err != nil {
					continue
				}
				decls, err := declarations(value)
				if err != nil {
					continue
				}
				for _, d := range decls {
					for _, tok := range tokens(literal(d.Value)) {
						if c, ok := Canonical(tok); ok {
							out[c] = true
						}
					}
				}
			case "fill", "stroke", "color", "bgcolor", "stop-color", "flood-color", "lighting-color":
				if c, ok := Canonical(a.Value); ok {
					out[c] = true
				}
			}
		}
	}
	return out
}

func derive(sa, sb []slotValue, images map[string]string, fixed map[string]bool) (Transform, error) {
	t := Transform{Images: images, Palette: [][2]string{}, PageSet: []PageSet{}, Residue: []string{}}
	valuesA, valuesB := map[slotKey]string{}, map[slotKey]string{}
	var keys []slotKey
	for _, v := range sa {
		valuesA[v.key] = v.value
		keys = append(keys, v.key)
	}
	for _, v := range sb {
		if _, ok := valuesA[v.key]; !ok {
			keys = append(keys, v.key)
		}
		valuesB[v.key] = v.value
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].context != keys[j].context {
			return keys[i].context < keys[j].context
		}
		return keys[i].property < keys[j].property
	})
	palette := map[string][2]string{}
	residue := map[string]string{}
	for _, k := range keys {
		va, inA := valuesA[k]
		vb, inB := valuesB[k]
		if pageContext(k.context) && k.property == "color" {
			// The page context inherits color from the root element.
			if !inA {
				va, inA = rootColor(sa), rootColor(sa) != ""
			}
			if !inB {
				vb, inB = rootColor(sb), rootColor(sb) != ""
			}
		}
		if inA == inB && va == vb {
			continue
		}
		if pageContext(k.context) {
			target, ok := pageTargets[k.property]
			if k.context != "@page" || !ok {
				return t, refuse("unsupported page-context paint %s %s", k.context, k.property)
			}
			set := PageSet{Target: target, Property: k.property}
			if inB {
				if _, ok := Canonical(literal(vb)); !ok {
					return t, refuse("page paint %s: %q is not a color literal", k.property, vb)
				}
				v := literal(vb)
				set.Value = &v
			}
			t.PageSet = append(t.PageSet, set)
			if c, ok := Canonical(literal(va)); inA && ok {
				residue[c] = literal(va)
			}
			continue
		}
		if !inA || !inB {
			return t, refuse("paint %s on %s is set by one appearance only", k.property, k.context)
		}
		ca, okA := Canonical(literal(va))
		cb, okB := Canonical(literal(vb))
		if !okA || !okB {
			return t, refuse("paint %s on %s is not a color literal", k.property, k.context)
		}
		if prev, ok := palette[ca]; ok {
			if pc, _ := Canonical(prev[1]); pc != cb {
				return t, refuse("primary color %s maps to both %s and %s", ca, pc, cb)
			}
			continue
		}
		palette[ca] = [2]string{literal(va), literal(vb)}
	}
	for _, k := range keys {
		va, inA := valuesA[k]
		vb, inB := valuesB[k]
		if inA && inB && va == vb {
			if c, ok := Canonical(literal(va)); ok {
				if _, mapped := palette[c]; mapped {
					return t, refuse("color %s is also used by unchanged paint %s on %s", c, k.property, k.context)
				}
			}
		}
	}
	for c := range palette {
		if fixed[c] {
			return t, refuse("color %s is also used by an inline style or color attribute in the HTML", c)
		}
	}
	used := map[string]bool{}
	for _, v := range sb {
		if c, ok := Canonical(literal(v.value)); ok {
			used[c] = true
		}
	}
	for c, pair := range palette {
		cb, _ := Canonical(pair[1])
		used[cb] = true
		residue[c] = pair[0]
	}
	for c, lit := range residue {
		if !used[c] {
			t.Residue = append(t.Residue, lit)
		}
	}
	for _, pair := range palette {
		t.Palette = append(t.Palette, pair)
	}
	sort.Slice(t.Palette, func(i, j int) bool { return t.Palette[i][0] < t.Palette[j][0] })
	sort.Strings(t.Residue)
	t.RequireMapped = len(t.Palette) > 0
	return t, nil
}
