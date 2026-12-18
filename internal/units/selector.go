package units

import (
	"strconv"
	"strings"
)

// The static cascade's selector subset (Selectors Level 4, evaluated on the
// converted edition without a browser): type and universal selectors, IDs,
// classes, attribute selectors ([a], =, ~=, |=, ^=, $=, *=, with an optional
// i or s flag), the structural pseudo-classes :root, :first-child,
// :last-child, :only-child and :nth-child(An+B), the logical pseudo-classes
// :not(), :is(), :where() and :has() (with a relative selector list), the
// descendant, child, next-sibling and subsequent-sibling combinators, and a
// trailing ::before or ::after (or the legacy :before or :after). Anything
// else is unsupported, so a rule that sets strings or counters with it is
// refused rather than guessed.

type selector struct {
	steps       []step // Outermost first; each step's combinator joins it to the previous one.
	pseudo      string // A trailing ::before or ::after.
	specificity [3]int
}

type step struct {
	// combinator joins the step to the previous one: "" for the first step
	// of an ordinary selector, " ", ">", "+" or "~". The first step of a
	// relative selector (inside :has) keeps the combinator to its anchor.
	combinator string
	tag        string
	ids        []string
	classes    []string
	attrs      []attrSelector
	pseudos    []pseudoClass
}

type attrSelector struct {
	name, op, value string
	fold            bool // the i flag: compare values ASCII case-insensitively
}

type pseudoClass struct {
	kind string // has, not, is, where, root, first-child, last-child, only-child, nth-child
	list []selector
	a, b int // nth-child(An+B)
}

// docTree is the element tree of a converted edition, for selectors that
// look at children, descendants or siblings.
type docTree struct {
	nodes []docNode
}

type docNode struct {
	e      element
	parent int // -1 for a root
	kids   []int
}

// parseSelector parses one complex selector of the supported subset.
func parseSelector(s string) (selector, bool) {
	p := &selParser{s: s}
	sel, ok := p.complex(false)
	p.ws()
	if !ok || p.i != len(p.s) {
		return selector{}, false
	}
	return sel, true
}

type selParser struct {
	s string
	i int
}

func (p *selParser) ws() bool {
	start := p.i
	for p.i < len(p.s) && strings.IndexByte(" \t\n\r\f", p.s[p.i]) >= 0 {
		p.i++
	}
	return p.i > start
}

func (p *selParser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func isNameByte(c byte, first bool) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c >= 0x80:
		return true
	case c >= '0' && c <= '9', c == '-':
		return !first || c == '-'
	}
	return false
}

// ident reads a CSS identifier without escapes.
func (p *selParser) ident() (string, bool) {
	start := p.i
	if p.i < len(p.s) && isNameByte(p.s[p.i], true) {
		p.i++
		for p.i < len(p.s) && isNameByte(p.s[p.i], false) {
			p.i++
		}
	}
	name := p.s[start:p.i]
	if name == "" || name == "-" || (name[0] == '-' && name[1] >= '0' && name[1] <= '9') {
		p.i = start
		return "", false
	}
	return name, true
}

// complex parses a complex selector; relative allows a leading combinator
// (a :has() argument).
func (p *selParser) complex(relative bool) (selector, bool) {
	var sel selector
	p.ws()
	comb := ""
	if relative {
		comb = " "
		if c := p.peek(); c == '>' || c == '+' || c == '~' {
			comb = string(c)
			p.i++
			p.ws()
		}
	}
	for {
		st, ok := p.compound(&sel)
		if !ok {
			return sel, false
		}
		st.combinator = comb
		sel.steps = append(sel.steps, st)
		if sel.pseudo != "" {
			return sel, true // A pseudo-element ends the selector.
		}
		spaced := p.ws()
		switch c := p.peek(); {
		case c == '>' || c == '+' || c == '~':
			comb = string(c)
			p.i++
			p.ws()
		case c == 0 || c == ',' || c == ')':
			return sel, true
		case spaced:
			comb = " "
		default:
			return sel, false
		}
	}
}

// compound parses one compound selector, adding its specificity to sel and
// setting sel's pseudo-element if it ends with one.
func (p *selParser) compound(sel *selector) (step, bool) {
	var st step
	start := p.i
	if p.peek() == '*' {
		p.i++
	} else if name, ok := p.ident(); ok {
		st.tag = strings.ToLower(name)
		sel.specificity[2]++
	}
	for {
		switch p.peek() {
		case '#':
			p.i++
			name, ok := p.ident()
			if !ok {
				return st, false
			}
			st.ids = append(st.ids, name)
			sel.specificity[0]++
		case '.':
			p.i++
			name, ok := p.ident()
			if !ok {
				return st, false
			}
			st.classes = append(st.classes, name)
			sel.specificity[1]++
		case '[':
			a, ok := p.attr()
			if !ok {
				return st, false
			}
			st.attrs = append(st.attrs, a)
			sel.specificity[1]++
		case ':':
			p.i++
			element := p.peek() == ':'
			if element {
				p.i++
			}
			name, ok := p.ident()
			if !ok {
				return st, false
			}
			name = strings.ToLower(name)
			if name == "before" || name == "after" {
				sel.pseudo = "::" + name
				return st, true
			}
			if element {
				return st, false
			}
			pc, spec, ok := p.pseudoClass(name)
			if !ok {
				return st, false
			}
			st.pseudos = append(st.pseudos, pc)
			for k := range spec {
				sel.specificity[k] += spec[k]
			}
		default:
			return st, p.i > start
		}
	}
}

func (p *selParser) attr() (attrSelector, bool) {
	var a attrSelector
	p.i++ // [
	p.ws()
	name, ok := p.ident()
	if !ok {
		return a, false
	}
	a.name = strings.ToLower(name)
	p.ws()
	if p.peek() == ']' {
		p.i++
		return a, true
	}
	for _, op := range []string{"=", "~=", "|=", "^=", "$=", "*="} {
		if strings.HasPrefix(p.s[p.i:], op) {
			a.op = op
			p.i += len(op)
			break
		}
	}
	if a.op == "" {
		return a, false
	}
	p.ws()
	switch q := p.peek(); q {
	case '"', '\'':
		end := strings.IndexByte(p.s[p.i+1:], q)
		if end < 0 || strings.Contains(p.s[p.i+1:p.i+1+end], `\`) {
			return a, false
		}
		a.value = p.s[p.i+1 : p.i+1+end]
		p.i += end + 2
	default:
		v, ok := p.ident()
		if !ok {
			return a, false
		}
		a.value = v
	}
	if p.ws() {
		if f := p.peek(); f == 'i' || f == 'I' || f == 's' || f == 'S' {
			a.fold = f == 'i' || f == 'I'
			p.i++
			p.ws()
		}
	}
	if p.peek() != ']' {
		return a, false
	}
	p.i++
	return a, true
}

// pseudoClass parses a supported pseudo-class after its name and returns
// its specificity.
func (p *selParser) pseudoClass(name string) (pseudoClass, [3]int, bool) {
	pc := pseudoClass{kind: name}
	switch name {
	case "root", "first-child", "last-child", "only-child":
		return pc, [3]int{0, 1, 0}, true
	case "nth-child":
		if p.peek() != '(' {
			return pc, [3]int{}, false
		}
		end := strings.IndexByte(p.s[p.i:], ')')
		if end < 0 {
			return pc, [3]int{}, false
		}
		a, b, ok := parseNth(p.s[p.i+1 : p.i+end])
		if !ok {
			return pc, [3]int{}, false
		}
		pc.a, pc.b = a, b
		p.i += end + 1
		return pc, [3]int{0, 1, 0}, true
	case "not", "is", "where", "has":
		if p.peek() != '(' {
			return pc, [3]int{}, false
		}
		p.i++
		for {
			sel, ok := p.complex(name == "has")
			if !ok || sel.pseudo != "" {
				return pc, [3]int{}, false
			}
			pc.list = append(pc.list, sel)
			p.ws()
			if p.peek() == ',' {
				p.i++
				continue
			}
			if p.peek() != ')' {
				return pc, [3]int{}, false
			}
			p.i++
			break
		}
		var spec [3]int
		if name != "where" {
			for _, s := range pc.list {
				if moreSpecific(s.specificity, spec) {
					spec = s.specificity
				}
			}
		}
		return pc, spec, true
	}
	return pc, [3]int{}, false
}

func moreSpecific(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// parseNth parses An+B, odd or even.
func parseNth(s string) (int, int, bool) {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	switch s {
	case "odd":
		return 2, 1, true
	case "even":
		return 2, 0, true
	}
	n := strings.IndexByte(s, 'n')
	if n < 0 {
		b, err := strconv.Atoi(s)
		return 0, b, err == nil
	}
	var a int
	switch head := s[:n]; head {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		v, err := strconv.Atoi(head)
		if err != nil {
			return 0, 0, false
		}
		a = v
	}
	b := 0
	if rest := s[n+1:]; rest != "" {
		if rest[0] != '+' && rest[0] != '-' {
			return 0, 0, false
		}
		v, err := strconv.Atoi(rest)
		if err != nil {
			return 0, 0, false
		}
		b = v
	}
	return a, b, true
}

// matches reports whether the selector's subject is the last element of
// chain (its ancestors outermost first). Children and siblings are known
// when the chain comes from a parsed document (spans or scan); a chain built
// by hand has only its ancestors.
func (sel selector) matches(chain []element) bool {
	if len(chain) == 0 {
		return false
	}
	last := chain[len(chain)-1]
	if last.tree != nil {
		return sel.matchNode(last.tree, last.node)
	}
	t := &docTree{}
	for i, e := range chain {
		e.tree, e.node = t, i
		t.nodes = append(t.nodes, docNode{e: e, parent: i - 1})
		if i > 0 {
			t.nodes[i-1].kids = []int{i}
		}
	}
	return sel.matchNode(t, len(chain)-1)
}

func (sel selector) matchNode(t *docTree, n int) bool {
	return matchSteps(sel.steps, len(sel.steps)-1, t, n, -1)
}

// matchSteps matches steps[:si+1] with steps[si] at node n. With anchor >= 0
// (a :has() argument) the first step must stand in its combinator's relation
// to the anchor.
func matchSteps(steps []step, si int, t *docTree, n, anchor int) bool {
	st := steps[si]
	if !st.matchesNode(t, n) {
		return false
	}
	if si == 0 {
		return anchor < 0 || related(t, anchor, n, st.combinator)
	}
	switch st.combinator {
	case ">":
		p := t.nodes[n].parent
		return p >= 0 && matchSteps(steps, si-1, t, p, anchor)
	case "+":
		s := previousSibling(t, n)
		return s >= 0 && matchSteps(steps, si-1, t, s, anchor)
	case "~":
		for s := previousSibling(t, n); s >= 0; s = previousSibling(t, s) {
			if matchSteps(steps, si-1, t, s, anchor) {
				return true
			}
		}
		return false
	default:
		for a := t.nodes[n].parent; a >= 0; a = t.nodes[a].parent {
			if matchSteps(steps, si-1, t, a, anchor) {
				return true
			}
		}
		return false
	}
}

// related reports whether n stands in relation comb to anchor.
func related(t *docTree, anchor, n int, comb string) bool {
	switch comb {
	case ">":
		return t.nodes[n].parent == anchor
	case "+":
		return previousSibling(t, n) == anchor
	case "~":
		for s := previousSibling(t, n); s >= 0; s = previousSibling(t, s) {
			if s == anchor {
				return true
			}
		}
		return false
	default:
		for a := t.nodes[n].parent; a >= 0; a = t.nodes[a].parent {
			if a == anchor {
				return true
			}
		}
		return false
	}
}

func previousSibling(t *docTree, n int) int {
	p := t.nodes[n].parent
	if p < 0 {
		return -1
	}
	kids := t.nodes[p].kids
	for i, k := range kids {
		if k == n {
			if i == 0 {
				return -1
			}
			return kids[i-1]
		}
	}
	return -1
}

func (st step) matchesNode(t *docTree, n int) bool {
	e := t.nodes[n].e
	if st.tag != "" && st.tag != e.tag {
		return false
	}
	for _, id := range st.ids {
		if id != e.id {
			return false
		}
	}
	for _, c := range st.classes {
		if !hasClass(e, c) {
			return false
		}
	}
	for _, a := range st.attrs {
		if !a.matches(e) {
			return false
		}
	}
	for _, pc := range st.pseudos {
		if !pc.matches(t, n) {
			return false
		}
	}
	return true
}

func (a attrSelector) matches(e element) bool {
	v, ok := e.attr(a.name)
	if !ok {
		return false
	}
	if a.op == "" {
		return true
	}
	want := a.value
	if a.fold {
		v, want = strings.ToLower(v), strings.ToLower(want)
	}
	switch a.op {
	case "=":
		return v == want
	case "~=":
		for _, w := range strings.Fields(v) {
			if w == want {
				return true
			}
		}
		return false
	case "|=":
		return v == want || strings.HasPrefix(v, want+"-")
	case "^=":
		return want != "" && strings.HasPrefix(v, want)
	case "$=":
		return want != "" && strings.HasSuffix(v, want)
	case "*=":
		return want != "" && strings.Contains(v, want)
	}
	return false
}

func (pc pseudoClass) matches(t *docTree, n int) bool {
	node := t.nodes[n]
	var siblings []int
	if node.parent >= 0 {
		siblings = t.nodes[node.parent].kids
	}
	index := -1
	for i, k := range siblings {
		if k == n {
			index = i
		}
	}
	switch pc.kind {
	case "root":
		return node.parent < 0 && node.e.tag == "html"
	case "first-child":
		return index == 0
	case "last-child":
		return index >= 0 && index == len(siblings)-1
	case "only-child":
		return index == 0 && len(siblings) == 1
	case "nth-child":
		if index < 0 {
			return false
		}
		pos := index + 1
		if pc.a == 0 {
			return pos == pc.b
		}
		k := pos - pc.b
		return k%pc.a == 0 && k/pc.a >= 0
	case "not":
		for _, s := range pc.list {
			if s.matchNode(t, n) {
				return false
			}
		}
		return true
	case "is", "where":
		for _, s := range pc.list {
			if s.matchNode(t, n) {
				return true
			}
		}
		return false
	case "has":
		for _, s := range pc.list {
			if hasMatch(s, t, n) {
				return true
			}
		}
		return false
	}
	return false
}

// hasMatch reports whether some element related to anchor matches the
// relative selector s.
func hasMatch(s selector, t *docTree, anchor int) bool {
	var candidates []int
	var descend func(k int)
	descend = func(k int) {
		for _, c := range t.nodes[k].kids {
			candidates = append(candidates, c)
			descend(c)
		}
	}
	switch first := s.steps[0].combinator; {
	case first == ">" && len(s.steps) == 1:
		candidates = t.nodes[anchor].kids // Only children can match.
	case first == "+" || first == "~":
		p := t.nodes[anchor].parent
		if p < 0 {
			return false
		}
		after := false
		for _, k := range t.nodes[p].kids {
			if after {
				candidates = append(candidates, k)
				descend(k)
			}
			after = after || k == anchor
		}
	default:
		descend(anchor)
	}
	for _, c := range candidates {
		if matchSteps(s.steps, len(s.steps)-1, t, c, anchor) {
			return true
		}
	}
	return false
}
