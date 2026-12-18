package units

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Static cross-unit state: the values of declared running strings and book
// counters at each unit boundary, computed from the converted edition and
// its stylesheets without a browser, so every unit starts from the state the
// monolithic edition has at that point.

// staticRule is one selector's declaration of a tracked property.
type staticRule struct {
	sel       selector
	value     string
	important bool
	order     int
}

// cascadeIndex holds the style rules that set the tracked properties.
type cascadeIndex map[string][]staticRule

// trackedProps are the properties the static walk evaluates.
var trackedProps = []string{"string-set", "counter-reset", "counter-increment", "counter-set", "display", "content",
	"break-before", "page-break-before"}

// strictProps refuse a rule whose selector cannot be evaluated; the others
// (display and content, set by many unrelated rules) skip such a rule.
var strictProps = map[string]bool{"string-set": true, "counter-reset": true, "counter-increment": true, "counter-set": true}

// newCascade indexes the style rules of the sheets that set a tracked
// property. refuse, if not nil, reports a strict rule it cannot evaluate
// whose declaration relevant accepts.
func newCascade(sheets []sheetRules, refuse func(string, string, ...any), relevant func(prop, value string) bool) cascadeIndex {
	idx := cascadeIndex{}
	order := 0
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			order++
			if len(rule.Context) == 0 || strings.HasPrefix(rule.Context[len(rule.Context)-1], "@") {
				continue
			}
			var decls [][2]string
			for _, d := range rule.Decls {
				p := strings.ToLower(d.Property)
				for _, t := range trackedProps {
					if p == t {
						decls = append(decls, [2]string{p, strings.TrimSpace(d.Value)})
					}
				}
			}
			if len(decls) == 0 {
				continue
			}
			applies, ok := mediaApplies(rule.Context)
			strict := false
			for _, d := range decls {
				strict = strict || (strictProps[d[0]] && (relevant == nil || relevant(d[0], d[1])))
			}
			if !ok {
				if strict && refuse != nil {
					refuse("generated-content", "%s: cannot evaluate %q, which sets strings or counters", sh.href, strings.Join(rule.Context, " "))
				}
				continue
			}
			if !applies {
				continue
			}
			for _, raw := range splitTop(rule.Context[len(rule.Context)-1]) {
				text := strings.TrimSpace(raw)
				if strings.HasPrefix(text, ":root") {
					text = "html" + strings.TrimPrefix(text, ":root")
				}
				sel, ok := parseSelector(text)
				if !ok {
					if strict && refuse != nil {
						refuse("generated-content", "%s: cannot evaluate selector %q, which sets strings or counters", sh.href, text)
					}
					continue
				}
				for _, d := range decls {
					value := d[1]
					important := strings.HasSuffix(value, "!important")
					value = strings.TrimSpace(strings.TrimSuffix(value, "!important"))
					idx[d[0]] = append(idx[d[0]], staticRule{sel: sel, value: value, important: important, order: order})
				}
			}
		}
	}
	return idx
}

// value is the cascaded value of prop for the element at the end of chain
// (or its ::before or ::after pseudo-element).
func (idx cascadeIndex) value(chain []element, pseudo, prop string) (string, bool) {
	var best *staticRule
	for k := range idx[prop] {
		r := &idx[prop][k]
		if r.sel.pseudo != pseudo || !r.sel.matches(chain) {
			continue
		}
		if best == nil || ruleBeats(r, best) {
			best = r
		}
	}
	if best == nil {
		return "", false
	}
	return best.value, true
}

func ruleBeats(a, b *staticRule) bool {
	if a.important != b.important {
		return a.important
	}
	if a.sel.specificity != b.sel.specificity {
		for i := 0; i < 3; i++ {
			if a.sel.specificity[i] != b.sel.specificity[i] {
				return a.sel.specificity[i] > b.sel.specificity[i]
			}
		}
	}
	return a.order > b.order
}

// span is one element of the converted HTML with its extent.
type span struct {
	chain      []element
	start      int // offset of the start tag
	open       int // offset after the start tag
	end        int // offset of the matching end tag (open for void elements)
	closeAfter int // offset after the end tag
}

// spans lists every element in document order with its extent.
func spans(source string) []span {
	var out []span
	var stack []int
	tree := &docTree{}
	for _, m := range tagPattern.FindAllStringSubmatchIndex(source, -1) {
		if m[4] < 0 {
			continue // A comment.
		}
		closing, tag := source[m[2]:m[3]] == "/", strings.ToLower(source[m[4]:m[5]])
		if closing {
			for i := len(stack) - 1; i >= 0; i-- {
				if out[stack[i]].chain[len(out[stack[i]].chain)-1].tag == tag {
					for _, k := range stack[i:] {
						if out[k].end < 0 {
							out[k].end, out[k].closeAfter = m[0], m[1]
						}
					}
					stack = stack[:i]
					break
				}
			}
			continue
		}
		attrs := parseAttrs(source[m[6]:m[7]])
		e := element{tag: tag, id: attrs["id"], classes: strings.Fields(attrs["class"]), offset: m[0], attrs: attrs,
			tree: tree, node: len(tree.nodes)}
		parent := -1
		var chain []element
		for _, k := range stack {
			chain = append(chain, out[k].chain[len(out[k].chain)-1])
		}
		if len(chain) > 0 {
			parent = chain[len(chain)-1].node
			tree.nodes[parent].kids = append(tree.nodes[parent].kids, e.node)
		}
		tree.nodes = append(tree.nodes, docNode{e: e, parent: parent})
		chain = append(chain, e)
		s := span{chain: chain, start: m[0], open: m[1], end: -1}
		if voidTags[tag] || strings.HasSuffix(strings.TrimSpace(source[m[6]:m[7]]), "/") {
			s.end, s.closeAfter = m[1], m[1]
			out = append(out, s)
			continue
		}
		out = append(out, s)
		stack = append(stack, len(out)-1)
	}
	for _, k := range stack {
		out[k].end, out[k].closeAfter = len(source), len(source)
	}
	return out
}

var anyTag = regexp.MustCompile(`<[^>]+>`)

// textOf is an element's text content with whitespace collapsed.
func textOf(source string, s span) string {
	return strings.Join(strings.Fields(html.UnescapeString(anyTag.ReplaceAllString(source[s.open:s.end], ""))), " ")
}

// splitTop splits a declaration value at top-level commas.
func splitTop(value string) []string {
	var parts []string
	depth, quote, start := 0, byte(0), 0
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			parts = append(parts, value[start:i])
			start = i + 1
		}
	}
	return append(parts, value[start:])
}

// stringPart is one piece of a string-set value: literal text, or the
// element's text content.
type stringPart struct {
	literal string
	text    bool
}

var stringToken = regexp.MustCompile(`^\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'|(content\(\s*(?:text)?\s*\)))`)

// parseStringSet parses a string-set value into each named string's parts.
// Only literals and content(text) are supported.
func parseStringSet(value string) (map[string][]stringPart, []string, error) {
	out := map[string][]stringPart{}
	var order []string
	if strings.TrimSpace(value) == "none" {
		return out, nil, nil
	}
	for _, item := range splitTop(value) {
		item = strings.TrimSpace(item)
		end := strings.IndexAny(item, " \t\n")
		if end < 0 {
			return nil, nil, fmt.Errorf("string-set %q has no value", item)
		}
		name, rest := item[:end], strings.TrimSpace(item[end:])
		if !identifier.MatchString(name) {
			return nil, nil, fmt.Errorf("string-set name %q", name)
		}
		var parts []stringPart
		for rest != "" {
			m := stringToken.FindStringSubmatch(rest)
			if m == nil {
				return nil, nil, fmt.Errorf("string-set %s: unsupported value %q (literals and content(text) only)", name, rest)
			}
			switch {
			case m[3] != "":
				parts = append(parts, stringPart{text: true})
			default:
				lit := m[1] + m[2]
				lit = regexp.MustCompile(`\\(.)`).ReplaceAllString(lit, "$1")
				parts = append(parts, stringPart{literal: lit})
			}
			rest = strings.TrimSpace(rest[len(m[0]):])
		}
		if _, dup := out[name]; !dup {
			order = append(order, name)
		}
		out[name] = parts
	}
	return out, order, nil
}

// counterOp is one counter in a counter-reset, -increment or -set value.
type counterOp struct {
	name  string
	value int
}

// parseCounters parses a counter list; def is the value when none is given.
func parseCounters(value string, def int) ([]counterOp, error) {
	fields := strings.Fields(value)
	if len(fields) == 1 {
		switch strings.ToLower(fields[0]) {
		case "none", "initial", "unset":
			return nil, nil // These counter properties are not inherited: unset is initial, which is none.
		case "inherit", "revert", "revert-layer":
			return nil, fmt.Errorf("counter list %q (a cascade keyword that units do not evaluate)", value)
		}
	}
	var ops []counterOp
	for i := 0; i < len(fields); i++ {
		if !identifier.MatchString(fields[i]) {
			return nil, fmt.Errorf("counter list %q", value)
		}
		op := counterOp{name: fields[i], value: def}
		if i+1 < len(fields) {
			if n, err := strconv.Atoi(fields[i+1]); err == nil {
				op.value = n
				i++
			}
		}
		ops = append(ops, op)
	}
	return ops, nil
}

// boundaryState is the cross-unit state at the start of one unit.
type boundaryState struct {
	strings  map[string]string // running string values set before the unit
	selfSet  map[string]bool   // strings the unit's first element (or its first heading) sets itself
	own      string            // the first element's own cascaded string-set value
	counters map[string]int    // book counter values before the unit
	bodyOwn  string            // the body's own cascaded counter-reset value
}

// staticState computes the state at each cut (a source offset where a unit
// starts) for the declared running strings and book counters.
func staticState(c *Config, source string, idx cascadeIndex, cuts []int) ([]boundaryState, error) {
	declared := map[string]bool{}
	for _, s := range c.RunningStrings {
		declared[s.Name] = true
	}
	book := map[string]bool{}
	for _, n := range c.BookCounters {
		book[n] = true
	}
	type event struct {
		offset  int
		strs    map[string]string
		reset   []counterOp
		set     []counterOp
		incr    []counterOp
		subject int // the span the event belongs to
	}
	all := spans(source)
	var events []event
	hiddenUntil := -1
	counterEvent := func(chain []element, pseudo string) (reset, set, incr []counterOp, err error) {
		pick := func(ops []counterOp) []counterOp {
			var out []counterOp
			for _, op := range ops {
				if book[op.name] {
					out = append(out, op)
				}
			}
			return out
		}
		if v, ok := idx.value(chain, pseudo, "counter-reset"); ok {
			ops, err := parseCounters(v, 0)
			if err != nil {
				return nil, nil, nil, err
			}
			reset = pick(ops)
		}
		if v, ok := idx.value(chain, pseudo, "counter-increment"); ok {
			ops, err := parseCounters(v, 1)
			if err != nil {
				return nil, nil, nil, err
			}
			incr = pick(ops)
		}
		if v, ok := idx.value(chain, pseudo, "counter-set"); ok {
			ops, err := parseCounters(v, 0)
			if err != nil {
				return nil, nil, nil, err
			}
			set = pick(ops)
		}
		return reset, set, incr, nil
	}
	generated := func(chain []element, pseudo string) bool {
		v, ok := idx.value(chain, pseudo, "content")
		return ok && v != "none" && v != "normal"
	}
	for k, s := range all {
		if s.start < hiddenUntil {
			continue
		}
		if v, ok := idx.value(s.chain, "", "display"); ok && v == "none" {
			hiddenUntil = s.closeAfter
			continue
		}
		e := event{offset: s.start, subject: k}
		if len(declared) > 0 {
			if v, ok := idx.value(s.chain, "", "string-set"); ok {
				parts, _, err := parseStringSet(v)
				if err != nil {
					return nil, err
				}
				for name, ps := range parts {
					if !declared[name] {
						continue
					}
					if e.strs == nil {
						e.strs = map[string]string{}
					}
					var b strings.Builder
					for _, p := range ps {
						if p.text {
							b.WriteString(textOf(source, s))
						} else {
							b.WriteString(p.literal)
						}
					}
					e.strs[name] = b.String()
				}
			}
		}
		if len(book) > 0 {
			var err error
			if e.reset, e.set, e.incr, err = counterEvent(s.chain, ""); err != nil {
				return nil, err
			}
			events = append(events, e)
			for _, pseudo := range []string{"::before", "::after"} {
				if !generated(s.chain, pseudo) {
					continue
				}
				p := event{offset: s.open, subject: k}
				if pseudo == "::after" {
					p.offset = s.end
				}
				if p.reset, p.set, p.incr, err = counterEvent(s.chain, pseudo); err != nil {
					return nil, err
				}
				events = append(events, p)
			}
			continue
		}
		events = append(events, e)
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].offset < events[j].offset })
	out := make([]boundaryState, len(cuts))
	strs, counters := map[string]string{}, map[string]int{}
	next := 0
	for i, cut := range cuts {
		for ; next < len(events) && events[next].offset < cut; next++ {
			ev := events[next]
			for name, v := range ev.strs {
				strs[name] = v
			}
			for _, op := range ev.reset {
				counters[op.name] = op.value
			}
			for _, op := range ev.incr {
				counters[op.name] += op.value
			}
			for _, op := range ev.set {
				counters[op.name] = op.value
			}
		}
		st := boundaryState{strings: map[string]string{}, selfSet: map[string]bool{}, counters: map[string]int{}}
		for k, v := range strs {
			st.strings[k] = v
		}
		for k, v := range counters {
			st.counters[k] = v
		}
		// The unit's first element, and its first heading if it is a section.
		for k, s := range all {
			if s.start != cut {
				continue
			}
			st.own, _ = idx.value(s.chain, "", "string-set")
			subjects := []span{s}
			for _, d := range all[k+1:] {
				if d.start >= s.end {
					break
				}
				if t := d.chain[len(d.chain)-1].tag; len(t) == 2 && t[0] == 'h' && t[1] >= '1' && t[1] <= '6' {
					subjects = append(subjects, d)
					break
				}
			}
			for _, sub := range subjects {
				if v, ok := idx.value(sub.chain, "", "string-set"); ok {
					parts, _, err := parseStringSet(v)
					if err != nil {
						return nil, err
					}
					for name := range parts {
						st.selfSet[name] = true
					}
				}
			}
			break
		}
		for _, s := range all {
			if s.chain[len(s.chain)-1].tag == "body" {
				st.bodyOwn, _ = idx.value(s.chain, "", "counter-reset")
				break
			}
		}
		out[i] = st
	}
	return out, nil
}

// cssString quotes a value as a CSS string.
func cssString(v string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(v, `\`, `\\`), `'`, `\'`) + "'"
}

// carriedStrings is the string-set value that carries the boundary's
// running strings onto the unit's first element: every declared string with
// a nonempty value that the element (or its first heading) does not set
// itself, then the element's own value. Empty when nothing is carried.
func carriedStrings(c *Config, st boundaryState) string {
	var items []string
	for _, s := range c.RunningStrings {
		if v := st.strings[s.Name]; v != "" && !st.selfSet[s.Name] {
			items = append(items, s.Name+" "+cssString(v))
		}
	}
	if len(items) == 0 {
		return ""
	}
	if st.own != "" && st.own != "none" {
		items = append(items, st.own)
	}
	return strings.Join(items, ", ")
}

// carriedCounters is the counter-reset value for a unit's body: the body's
// own resets with every book counter set to its value at the boundary.
// Empty when there are no book counters.
func carriedCounters(c *Config, st boundaryState) (string, error) {
	if len(c.BookCounters) == 0 {
		return "", nil
	}
	own, err := parseCounters(st.bodyOwn, 0)
	if err != nil {
		return "", err
	}
	book := map[string]bool{}
	for _, n := range c.BookCounters {
		book[n] = true
	}
	var items []string
	for _, op := range own {
		if !book[op.name] {
			items = append(items, fmt.Sprintf("%s %d", op.name, op.value))
		}
	}
	for _, n := range c.BookCounters {
		items = append(items, fmt.Sprintf("%s %d", n, st.counters[n]))
	}
	return strings.Join(items, " "), nil
}

// addStyle adds a style attribute with the declaration to the start tag at
// offset at in text (which must have none).
func addStyle(text string, at int, decl string) (string, error) {
	end := strings.Index(text[at:], ">")
	if end < 0 {
		return "", fmt.Errorf("unterminated start tag")
	}
	tag := text[at : at+end]
	if strings.Contains(tag, " style=") {
		return "", fmt.Errorf("start tag %.40s already has a style attribute", tag)
	}
	end += at
	if text[end-1] == '/' {
		end--
	}
	return text[:end] + ` style="` + html.EscapeString(decl) + `"` + text[end:], nil
}

// breakBefore is the cascaded forced break before the element at the end of
// chain, with the legacy page-break-before value always read as page.
func (idx cascadeIndex) breakBefore(chain []element) string {
	if v, ok := idx.value(chain, "", "break-before"); ok {
		return strings.ToLower(v)
	}
	if v, ok := idx.value(chain, "", "page-break-before"); ok {
		if v = strings.ToLower(v); v == "always" {
			return "page"
		}
		return v
	}
	return ""
}
