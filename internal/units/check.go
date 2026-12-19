// Package units checks whether one converted edition can be built from
// separately rendered layout units and assembled into one PDF. Only the
// static contract exists so far: no browser, no rendering. See
// docs/architecture/incremental-units-design.md.
//
// Everything here is conservative: a construct the contract does not
// understand is a refusal, never an assumption.
package units

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
)

// Config is trusted operator input describing one edition's units. Relative
// paths are resolved against the configuration file's directory.
type Config struct {
	SchemaVersion int `json:"schema_version"`
	// Entry is the converted HTML of the whole edition.
	Entry string `json:"entry"`
	Split Split  `json:"split"`
	// RunningStrings are named strings that the renderer does not carry from
	// one document to the next; the value current at each cut is applied to
	// the next unit as a literal.
	RunningStrings []RunningString `json:"running_strings,omitempty"`
	// PageReferences are selectors (with their pseudo-element) whose
	// generated content may print the page of a link target, besides the
	// contents (#toc a::after) and the print index (.tbk-index-page::after).
	PageReferences []string `json:"page_references,omitempty"`
	// LocalCounters are CSS counters used in body content that the consumer
	// asserts are reset inside every unit, so no value crosses a boundary.
	LocalCounters []string `json:"local_counters,omitempty"`
	// BookCounters are CSS counters that run across the whole edition (for
	// example chapter numbers): reset only on the root or body, their
	// values at each boundary are computed statically and set on the unit.
	BookCounters []string `json:"book_counters,omitempty"`
	// Render configures units render (research preview); check ignores it.
	Render *RenderConfig `json:"render,omitempty"`
	// Appearances, if set, prints every appearance from one layout per unit.
	Appearances *UnitAppearances `json:"appearances,omitempty"`

	base   string
	digest string
}

// Split declares unit boundaries. Version 1 supports parts only.
type Split struct {
	By           string `json:"by"`
	IsolateIndex bool   `json:"isolate_index,omitempty"`
}

// RunningString is a named string and what sets it: From, an element type
// (shorthand for one setter), and Setters, selectors whose string-set rules
// may assign it. The value at each boundary is computed statically.
type RunningString struct {
	Name    string   `json:"name"`
	From    string   `json:"from,omitempty"`
	Setters []string `json:"setters,omitempty"`
}

// setters lists every selector allowed to set the string.
func (s RunningString) setters() []string {
	out := append([]string{}, s.Setters...)
	if s.From != "" {
		out = append(out, s.From)
	}
	return out
}

// ReadConfig parses and validates a configuration file.
func ReadConfig(name string) (*Config, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("units config: %w", err)
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	c.base = filepath.Dir(abs)
	sum := sha256.Sum256(b)
	c.digest = hex.EncodeToString(sum[:])
	if c.SchemaVersion != 1 {
		return nil, fmt.Errorf("units config: schema_version must be 1")
	}
	if c.Entry == "" {
		return nil, fmt.Errorf("units config: entry is required")
	}
	if c.Split.By != "part" {
		return nil, fmt.Errorf("units config: split.by must be \"part\"")
	}
	for _, s := range c.RunningStrings {
		if !identifier.MatchString(s.Name) || (s.From != "" && !identifier.MatchString(s.From)) || len(s.setters()) == 0 {
			return nil, fmt.Errorf("units config: running string %q needs a plain name and a from element or setters", s.Name)
		}
		for _, sel := range s.Setters {
			if p, ok := parseSelector(sel); !ok || p.pseudo != "" {
				return nil, fmt.Errorf("units config: running string %q setter %q is not a supported selector", s.Name, sel)
			}
		}
	}
	local := map[string]bool{}
	for _, n := range c.LocalCounters {
		if !identifier.MatchString(n) || n == "page" || n == "pages" {
			return nil, fmt.Errorf("units config: local counter %q is not allowed", n)
		}
		local[n] = true
	}
	for _, n := range c.BookCounters {
		if !identifier.MatchString(n) || n == "page" || n == "pages" || local[n] {
			return nil, fmt.Errorf("units config: book counter %q is not allowed", n)
		}
	}
	if c.Appearances != nil {
		if err := c.Appearances.validate(&c); err != nil {
			return nil, fmt.Errorf("units config: %w", err)
		}
	}
	return &c, nil
}

// Path resolves a configured path against the configuration's directory.
func (c *Config) Path(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.base, filepath.FromSlash(p))
}

// Refusal is one reason the edition cannot be built from units.
type Refusal struct {
	Rule   string `json:"rule"`
	Detail string `json:"detail"`
}

// Unit is one planned unit: where it starts.
type Unit struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	FirstAnchor string `json:"first_anchor,omitempty"`
}

// Report is the static contract result.
type Report struct {
	SchemaVersion int       `json:"schema_version"`
	Entry         string    `json:"entry"`
	Passed        bool      `json:"passed"`
	Units         []Unit    `json:"units"`
	Refusals      []Refusal `json:"refusals"`
	Stylesheets   []string  `json:"stylesheets"`
}

// maxPDFName is the PDF name length limit (ISO 32000, implementation limits).
const maxPDFName = 127

var (
	identifier  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	tagPattern  = regexp.MustCompile(`(?s)<!--.*?-->|<(/?)([A-Za-z][A-Za-z0-9]*)\b((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	attrPattern = regexp.MustCompile(`(?s)([A-Za-z_:][-A-Za-z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	hrefPattern = regexp.MustCompile(`\shref\s*=\s*"#([^"]+)"`)
	inlineStyle = regexp.MustCompile(`\sstyle\s*=\s*"([^"]*)"`)
	inlineRisk  = regexp.MustCompile(`content\s*:|counter-|string-set|target-|break-(?:before|after)\s*:\s*(?:left|right|recto|verso)|page\s*:`)
	voidTags    = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
		"img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}
)

// element is one start tag of the converted HTML with its ancestors.
type element struct {
	tag     string
	id      string
	classes []string
	offset  int
	attrs   map[string]string
	// tree and node place the element in its parsed document, for selectors
	// that look at children, descendants or siblings (nil when unknown).
	tree *docTree
	node int
}

// attr is the element's attribute value (id and class included).
func (e element) attr(name string) (string, bool) {
	if v, ok := e.attrs[name]; ok {
		return v, true
	}
	switch name {
	case "id":
		return e.id, e.id != ""
	case "class":
		return strings.Join(e.classes, " "), len(e.classes) > 0
	}
	return "", false
}

func parseAttrs(s string) map[string]string {
	out := map[string]string{}
	for _, m := range attrPattern.FindAllStringSubmatch(s, -1) {
		out[strings.ToLower(m[1])] = m[2] + m[3]
	}
	return out
}

// scan walks the start tags of the document in order, calling visit with
// every element and its ancestor chain (outermost first, the element last).
func scan(html string, visit func(chain []element)) {
	for _, s := range spans(html) {
		visit(s.chain)
	}
}

func hasClass(e element, name string) bool {
	for _, c := range e.classes {
		if c == name {
			return true
		}
	}
	return false
}

// Check runs the static contract on the configured edition.
func Check(c *Config) (*Report, error) {
	doc, err := appearance.Load(c.Path(c.Entry))
	if err != nil {
		return nil, err
	}
	r := &Report{SchemaVersion: 1, Entry: c.Entry, Units: []Unit{}, Refusals: []Refusal{}, Stylesheets: []string{}}
	refuse := func(rule, format string, args ...any) {
		r.Refusals = append(r.Refusals, Refusal{Rule: rule, Detail: fmt.Sprintf(format, args...)})
	}
	var sheets []sheetRules
	for _, s := range doc.Sheets {
		r.Stylesheets = append(r.Stylesheets, s.Href)
		rules, err := appearance.ParseCSS(s.Text)
		if err != nil {
			refuse("stylesheet", "%s: %v", s.Href, err)
			continue
		}
		sheets = append(sheets, sheetRules{href: s.Href, rules: rules})
		// Rules keyed on href values are served to unit renders rewritten
		// to the kept original href; each must be rewritten and evaluable.
		if _, err := usesHrefSelectors([]string{s.Text}); err != nil {
			refuse("href-selectors", "%s: %v", s.Href, err)
		}
	}
	if strings.Contains(strings.ToLower(doc.HTML), "<style") {
		refuse("stylesheet", "style elements are not checked; convert with linked stylesheets (linkcss)")
	}
	for _, m := range inlineStyle.FindAllStringSubmatch(doc.HTML, -1) {
		if inlineRisk.MatchString(strings.ToLower(m[1])) {
			refuse("stylesheet", "inline style %q sets generated content, counters, strings or page breaks to the side; not checked", m[1])
		}
	}
	if msg := trailingContent(doc.HTML); msg != "" {
		refuse("document-end", "%s", msg)
	}
	checkStructure(c, doc.HTML, sheets, r, refuse)
	checkGeneratedContent(c, sheets, refuse)
	checkFolios(sheets, refuse)
	if c.Appearances != nil {
		// The PL4 role contract, once per edition, on the whole editions.
		if _, err := loadAppearances(c); err != nil {
			refuse("roles", "%v", err)
		}
	}
	r.Passed = len(r.Refusals) == 0
	return r, nil
}

func checkStructure(c *Config, html string, sheets []sheetRules, r *Report, refuse func(string, string, ...any)) {
	ids := map[string]string{}
	var parts, indexes [][]element
	content := -1
	scan(html, func(chain []element) {
		e := chain[len(chain)-1]
		if e.id != "" {
			if _, dup := ids[e.id]; dup {
				refuse("anchors", "duplicate id %q", e.id)
			}
			ids[e.id] = e.tag
		}
		if e.tag == "div" && e.id == "content" && content < 0 {
			content = e.offset
		}
		if e.tag == "h1" && hasClass(e, "sect0") {
			parts = append(parts, chain)
		}
		if e.tag == "div" && hasClass(e, "sect1") && hasClass(e, "tbk-print-index") {
			indexes = append(indexes, chain)
		}
	})
	if content < 0 || len(parts) == 0 || content > parts[0][len(parts[0])-1].offset {
		refuse("boundaries", "no part headings (h1.sect0) inside the content wrapper to cut at")
		return
	}
	r.Units = append(r.Units, Unit{Name: "unit-0", Kind: "front"})
	for i, chain := range parts {
		r.Units = append(r.Units, Unit{Name: fmt.Sprintf("unit-%d", i+1), Kind: "part", FirstAnchor: chain[len(chain)-1].id})
		requireRecto(chain, sheets, "part heading", false, refuse)
	}
	if c.Split.IsolateIndex {
		switch {
		case len(indexes) != 1:
			refuse("boundaries", "isolate_index needs exactly one print index section, found %d", len(indexes))
		case indexes[0][len(indexes[0])-1].offset < parts[len(parts)-1][len(parts[len(parts)-1])-1].offset:
			refuse("boundaries", "the print index must follow the last part")
		default:
			r.Units = append(r.Units, Unit{Name: fmt.Sprintf("unit-%d", len(parts)+1), Kind: "index",
				FirstAnchor: indexes[0][len(indexes[0])-1].id})
			requireRecto(indexes[0], sheets, "print index", true, refuse)
		}
	}
	// Every fragment link resolves to an element that can hold a hidden link.
	missing, void := map[string]bool{}, map[string]bool{}
	for _, m := range hrefPattern.FindAllStringSubmatch(html, -1) {
		tag, ok := ids[m[1]]
		switch {
		case !ok:
			missing[m[1]] = true
		case voidTags[tag]:
			void[m[1]] = true
		}
	}
	for _, list := range []struct {
		set  map[string]bool
		text string
	}{{missing, "links to missing anchors"}, {void, "link targets on void elements"}} {
		if len(list.set) > 0 {
			refuse("link-targets", "%s: %s", list.text, sample(list.set))
		}
	}
	// Every link target becomes a named PDF destination of the assembled
	// edition (the renderer's viv-id- name of the document URL and the
	// anchor), and PDF names are limited to 127 bytes.
	if c.Render != nil && c.Render.Port > 0 {
		url := fmt.Sprintf("http://localhost:%d/vivliostyle/%s#", c.Render.Port, filepath.Base(c.Entry))
		long := map[string]bool{}
		for _, m := range hrefPattern.FindAllStringSubmatch(html, -1) {
			if len(encodeDest(url+m[1])) > maxPDFName {
				long[m[1]] = true
			}
		}
		if len(long) > 0 {
			refuse("link-targets", "destination names longer than the %d-byte PDF name limit (%d bytes of prefix, %d left for an anchor): %s; "+
				"shorten these IDs (for section-local index anchors, set :tbk-index-anchor-max-bytes: to at most %d)",
				maxPDFName, len(encodeDest(url)), maxPDFName-len(encodeDest(url)), sample(long), maxPDFName-len(encodeDest(url)))
		}
	}
	// Index occurrence anchors must be section-local, so an edit renames only its section's.
	for id := range ids {
		if strings.HasPrefix(id, "tbk-index-occurrence-") {
			refuse("index-anchors", "index occurrence anchors are numbered document-wide (%s); convert with :tbk-index-anchors: section", id)
			break
		}
	}
}

func sample(set map[string]bool) string {
	var keys []string
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 5 {
		keys = append(keys[:5], fmt.Sprintf("and %d more", len(keys)-5))
	}
	return strings.Join(keys, ", ")
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// trailingContent reports content after the document body: units split the
// edition inside <body>, so anything after </body> or </html> (for example
// a block a converter extension appended to the whole output) would be lost
// or misplaced. Whitespace and comments are allowed.
func trailingContent(html string) string {
	// Search the original bytes (ASCII case folding only): offsets in a
	// strings.ToLower copy can differ from the original's.
	body := appearance.LastIndexFoldASCII(html, "</body>")
	if body < 0 {
		return "the edition has no </body> end tag (standalone HTML output is required)"
	}
	rest := htmlComment.ReplaceAllString(html[body+len("</body>"):], "")
	rest = strings.TrimSpace(rest)
	if appearance.HasPrefixFoldASCII(rest, "</html>") {
		rest = strings.TrimSpace(rest[len("</html>"):])
	}
	if rest != "" {
		if len(rest) > 80 {
			rest = rest[:80] + "..."
		}
		return fmt.Sprintf("content after the document body (</body> or </html>): %q; every element must be inside <body>", rest)
	}
	return ""
}
