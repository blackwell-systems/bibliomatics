package units

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
)

type sheetRules struct {
	href  string
	rules []appearance.Rule
}

// The one page-number form the renderer resolves and units can reproduce.
const pageRef = "target-counter(attr(href url), page)"

var (
	compound    = regexp.MustCompile(`^(\*|[a-zA-Z][a-zA-Z0-9-]*)?((?:[.#][a-zA-Z_][a-zA-Z0-9_-]*)*)$`)
	part        = regexp.MustCompile(`[.#][a-zA-Z_][a-zA-Z0-9_-]*`)
	targetFn    = regexp.MustCompile(`target-(?:counters?|text)\s*\(`)
	counterFn   = regexp.MustCompile(`(?:^|[^a-zA-Z0-9_-])counters?\(\s*([a-zA-Z_][a-zA-Z0-9_-]*)`)
	countersFn  = regexp.MustCompile(`(?:^|[^a-zA-Z0-9_-])counters\(\s*([a-zA-Z_][a-zA-Z0-9_-]*)`)
	stringFn    = regexp.MustCompile(`string\(\s*([a-zA-Z_][a-zA-Z0-9_-]*)`)
	pageCounter = regexp.MustCompile(`(^|[\s,])page(\s|$|,)|(^|[\s,])pages(\s|$|,)`)
	// Margin boxes of a page context, as the parser records them.
	marginBox = regexp.MustCompile(`^@(top|bottom|left|right)-[a-z-]+$`)
)

// defaultPageReferences print link target pages in the contents and index.
var defaultPageReferences = []string{"#toc a::after", ".tbk-index-page::after"}

type selector struct {
	steps       []step // Outermost first; each step's combinator joins it to the previous one.
	pseudo      string // A trailing ::before or ::after.
	specificity [3]int
}

type step struct {
	combinator string // "" for the first, " " (descendant) or ">" (child).
	tag        string
	ids        []string
	classes    []string
}

// parseSelector parses the supported subset: type, universal, ID and class
// compounds joined by descendant or child combinators, with an optional
// trailing ::before or ::after. Anything else is unsupported (ok false).
func parseSelector(s string) (selector, bool) {
	var sel selector
	s = strings.TrimSpace(s)
	for _, p := range []string{"::before", "::after"} {
		if strings.HasSuffix(s, p) {
			sel.pseudo, s = p, strings.TrimSuffix(s, p)
		}
	}
	s = strings.ReplaceAll(s, ">", " > ")
	comb := ""
	for _, tok := range strings.Fields(s) {
		if tok == ">" {
			if comb != " " && comb != "" || len(sel.steps) == 0 {
				return sel, false
			}
			comb = ">"
			continue
		}
		m := compound.FindStringSubmatch(tok)
		if m == nil || tok == "" {
			return sel, false
		}
		st := step{combinator: comb, tag: strings.ToLower(m[1])}
		if len(sel.steps) == 0 {
			st.combinator = ""
		}
		if st.tag == "*" {
			st.tag = ""
		} else if st.tag != "" {
			sel.specificity[2]++
		}
		for _, p := range part.FindAllString(m[2], -1) {
			if p[0] == '#' {
				st.ids = append(st.ids, p[1:])
				sel.specificity[0]++
			} else {
				st.classes = append(st.classes, p[1:])
				sel.specificity[1]++
			}
		}
		sel.steps = append(sel.steps, st)
		comb = " "
	}
	if comb == ">" || len(sel.steps) == 0 {
		return sel, false
	}
	return sel, true
}

func (st step) matches(e element) bool {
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
	return true
}

// matches reports whether the selector's subject is the last element of chain.
func (sel selector) matches(chain []element) bool {
	var match func(si, ci int) bool
	match = func(si, ci int) bool {
		if !sel.steps[si].matches(chain[ci]) {
			return false
		}
		if si == 0 {
			return true
		}
		switch sel.steps[si].combinator {
		case ">":
			return ci > 0 && match(si-1, ci-1)
		default:
			for a := ci - 1; a >= 0; a-- {
				if match(si-1, a) {
					return true
				}
			}
			return false
		}
	}
	return len(chain) > 0 && match(len(sel.steps)-1, len(chain)-1)
}

// mediaApplies reports whether a rule context applies to print, or whether
// it is unknown (ok false).
func mediaApplies(context []string) (applies, ok bool) {
	applies = true
	for _, c := range context[:len(context)-1] {
		lower := strings.ToLower(c)
		if !strings.HasPrefix(lower, "@media") {
			return false, false
		}
		q := strings.TrimSpace(strings.TrimPrefix(lower, "@media"))
		switch q {
		case "print", "all", "print, screen", "screen, print":
		case "screen":
			applies = false
		default:
			return false, false
		}
	}
	return applies, true
}

// requireRecto requires the cascaded break-before of the element at the end
// of chain to be a forced right (recto) page break.
// With allowPage, a forced page break (break-before: page) is accepted too:
// the unit then starts on either side and renders with its start parity.
func requireRecto(chain []element, sheets []sheetRules, what string, allowPage bool, refuse func(string, string, ...any)) {
	type candidate struct {
		value       string
		important   bool
		specificity [3]int
		order       int
	}
	var best *candidate
	order := 0
	better := func(a, b candidate) bool {
		if a.important != b.important {
			return a.important
		}
		if a.specificity != b.specificity {
			for i := 0; i < 3; i++ {
				if a.specificity[i] != b.specificity[i] {
					return a.specificity[i] > b.specificity[i]
				}
			}
		}
		return a.order > b.order
	}
	subject := chain[len(chain)-1]
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			order++
			if len(rule.Context) == 0 || strings.HasPrefix(rule.Context[len(rule.Context)-1], "@") {
				continue
			}
			var value string
			for _, d := range rule.Decls {
				switch strings.ToLower(d.Property) {
				case "break-before", "page-break-before":
					value = strings.ToLower(d.Value)
				}
			}
			if value == "" {
				continue
			}
			applies, ok := mediaApplies(rule.Context)
			if !ok {
				refuse("boundaries", "%s: cannot evaluate break-before inside %q", sh.href, strings.Join(rule.Context, " "))
				continue
			}
			if !applies {
				continue
			}
			for _, raw := range strings.Split(rule.Context[len(rule.Context)-1], ",") {
				sel, ok := parseSelector(raw)
				if !ok {
					refuse("boundaries", "%s: cannot evaluate selector %q that sets break-before", sh.href, strings.TrimSpace(raw))
					continue
				}
				if sel.pseudo != "" || !sel.matches(chain) {
					continue
				}
				important := strings.HasSuffix(value, "!important")
				c := candidate{value: strings.TrimSpace(strings.TrimSuffix(value, "!important")), important: important,
					specificity: sel.specificity, order: order}
				if best == nil || better(c, *best) {
					best = &c
				}
			}
		}
	}
	name := subject.tag
	if subject.id != "" {
		name += "#" + subject.id
	}
	if best != nil && allowPage && (best.value == "page" || best.value == "always") {
		return
	}
	if best == nil || (best.value != "right" && best.value != "recto") {
		got := "none"
		if best != nil {
			got = best.value
		}
		refuse("boundaries", "%s %s must start with a forced recto break (break-before: right), has %s", what, name, got)
	}
}

func allowed(selectors []string, s string) bool {
	norm := strings.Join(strings.Fields(strings.ReplaceAll(s, ">", " > ")), " ")
	for _, a := range selectors {
		if strings.Join(strings.Fields(strings.ReplaceAll(a, ">", " > ")), " ") == norm {
			return true
		}
	}
	return false
}

// checkGeneratedContent limits page-dependent and cross-unit generated content.
func checkGeneratedContent(c *Config, sheets []sheetRules, refuse func(string, string, ...any)) {
	refs := append(append([]string{}, defaultPageReferences...), c.PageReferences...)
	strs, counters, book := map[string]bool{}, map[string]bool{}, map[string]bool{}
	setters := map[string][]string{}
	for _, s := range c.RunningStrings {
		strs[s.Name] = true
		setters[s.Name] = s.setters()
	}
	for _, n := range c.LocalCounters {
		counters[n] = true
	}
	for _, n := range c.BookCounters {
		counters[n], book[n] = true, true
	}
	// Rules that set declared strings or book counters must be evaluable,
	// since their values at each boundary are computed statically.
	newCascade(sheets, refuse, func(prop, value string) bool {
		for _, f := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
			if (prop == "string-set" && strs[f]) || (prop != "string-set" && book[f]) {
				return true
			}
		}
		return false
	})
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			if len(rule.Context) == 0 {
				continue
			}
			ctx := strings.Join(rule.Context, " ")
			inPage := strings.HasPrefix(rule.Context[0], "@page")
			inMargin := inPage && marginBox.MatchString(rule.Context[len(rule.Context)-1])
			for _, d := range rule.Decls {
				prop, value := strings.ToLower(d.Property), d.Value
				switch prop {
				case "content":
					if targetFn.MatchString(value) {
						rest := strings.ReplaceAll(value, pageRef, "")
						if targetFn.MatchString(rest) {
							refuse("page-references", "%s: %s uses page-dependent content other than %s", sh.href, ctx, pageRef)
						} else if inPage || !allSelectorsAllowed(rule.Context[len(rule.Context)-1], refs) {
							refuse("page-references", "%s: %s prints link target pages but is not a declared page reference", sh.href, ctx)
						}
					}
					for _, m := range counterFn.FindAllStringSubmatch(strings.ReplaceAll(value, pageRef, ""), -1) {
						name := m[1]
						switch {
						case name == "page" && inMargin:
						case name == "page" || name == "pages":
							refuse("folios", "%s: %s uses counter(%s) outside a page margin box", sh.href, ctx, name)
						case inMargin:
							refuse("generated-content", "%s: %s prints counter %q in a margin box; its value would cross unit boundaries", sh.href, ctx, name)
						case !counters[name]:
							refuse("generated-content", "%s: %s uses counter %q; declare it in local_counters if it is reset inside every unit, or in book_counters", sh.href, ctx, name)
						}
					}
					for _, m := range countersFn.FindAllStringSubmatch(value, -1) {
						if book[m[1]] {
							refuse("generated-content", "%s: %s uses counters(%s); nested values of a book counter are not carried", sh.href, ctx, m[1])
						}
					}
					for _, m := range stringFn.FindAllStringSubmatch(value, -1) {
						if !strs[m[1]] {
							refuse("running-strings", "%s: %s uses string(%s), which is not a declared running string", sh.href, ctx, m[1])
						}
					}
					if strings.Contains(value, "running(") || strings.Contains(value, "element(") {
						refuse("running-strings", "%s: %s uses running elements, which do not cross units", sh.href, ctx)
					}
				case "string-set":
					_, names, err := parseStringSet(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important")))
					if err != nil {
						refuse("running-strings", "%s: %s: %v", sh.href, ctx, err)
						continue
					}
					if inPage || strings.Contains(rule.Context[len(rule.Context)-1], "::") {
						refuse("running-strings", "%s: %s sets a named string outside an element rule", sh.href, ctx)
						continue
					}
					for _, name := range names {
						if !strs[name] {
							refuse("running-strings", "%s: %s sets an undeclared named string %s", sh.href, ctx, name)
							continue
						}
						for _, sel := range strings.Split(rule.Context[len(rule.Context)-1], ",") {
							if !allowed(setters[name], sel) {
								refuse("running-strings", "%s: %s sets %s, which is not a declared setter (%s)", sh.href, strings.TrimSpace(sel), name, strings.Join(setters[name], ", "))
							}
						}
					}
				case "counter-reset", "counter-increment", "counter-set":
					if pageCounter.MatchString(strings.ToLower(value)) {
						refuse("folios", "%s: %s changes the page counter (%s: %s); page label resets are not supported", sh.href, ctx, prop, value)
					}
					def := 0
					if prop == "counter-increment" {
						def = 1
					}
					ops, err := parseCounters(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important")), def)
					if err != nil {
						if !inPage {
							refuse("generated-content", "%s: %s: %v", sh.href, ctx, err)
						}
						continue
					}
					for _, op := range ops {
						if !book[op.name] {
							continue
						}
						if inPage {
							refuse("generated-content", "%s: %s changes book counter %s in a page context", sh.href, ctx, op.name)
							continue
						}
						if prop == "counter-reset" {
							for _, sel := range strings.Split(rule.Context[len(rule.Context)-1], ",") {
								switch strings.TrimSpace(strings.ToLower(sel)) {
								case "html", ":root", "body":
								default:
									refuse("generated-content", "%s: %s resets book counter %s; reset book counters only on html, :root or body", sh.href, strings.TrimSpace(sel), op.name)
								}
							}
						}
					}
				}
			}
		}
	}
}

func allSelectorsAllowed(list string, refs []string) bool {
	for _, s := range strings.Split(list, ",") {
		if !allowed(refs, s) {
			return false
		}
	}
	return true
}

// checkFolios requires one continuous decimal folio, in one margin box of
// the base @page rule, that page selectors (for example :blank or a named
// page) may only suppress.
func checkFolios(sheets []sheetRules, refuse func(string, string, ...any)) {
	box := ""
	type pageRule struct {
		href, page, box, value string
	}
	var others []pageRule
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			if len(rule.Context) == 0 || !strings.HasPrefix(strings.ToLower(rule.Context[0]), "@page") {
				continue
			}
			page := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(rule.Context[0]), "@page"))
			if strings.Contains(page, ":first") {
				// Every unit has a first page: units render restores the
				// suppressed boxes on every unit's first page but the edition's.
				if page != ":first" {
					refuse("folios", "%s: @page %s rules are not supported (every unit has a first page)", sh.href, page)
				} else if len(rule.Decls) > 0 && !suppressesMarginBox(rule) {
					refuse("folios", "%s: @page :first may only suppress margin boxes (content: none), found %s",
						sh.href, strings.Join(rule.Context, " "))
				}
				continue
			}
			if len(rule.Context) < 2 || !marginBox.MatchString(rule.Context[len(rule.Context)-1]) {
				continue
			}
			name := rule.Context[len(rule.Context)-1]
			for _, d := range rule.Decls {
				if strings.ToLower(d.Property) != "content" {
					continue
				}
				value := strings.Join(strings.Fields(strings.TrimSuffix(strings.TrimSpace(d.Value), "!important")), " ")
				folio := strings.Contains(value, "counter(page")
				switch {
				case folio && page != "":
					refuse("folios", "%s: the folio is set on @page %s; declare it once on the base @page rule", sh.href, page)
				case folio && value != "counter(page)" && value != "counter(page, decimal)":
					refuse("folios", "%s: folio %q must be exactly counter(page) (continuous decimal)", sh.href, value)
				case folio && box != "" && box != name:
					refuse("folios", "%s: folios in both %s and %s; one margin box is supported", sh.href, box, name)
				case folio:
					box = name
				case page != "":
					others = append(others, pageRule{sh.href, page, name, value})
				}
			}
		}
	}
	if box == "" {
		refuse("folios", "no folio: declare counter(page) in one margin box of the base @page rule")
		return
	}
	// A page selector may suppress the folio (content: none), for example on
	// blank or named opener pages: the renderer then generates no folio box
	// there, units render records those pages and the folio overlay skips
	// them while numbering continues.
	for _, o := range others {
		switch {
		case o.box != box:
		case o.value == "none" && !strings.Contains(o.page, ":nth("):
		default:
			refuse("folios", "%s: @page %s sets the folio box %s to %q; a page selector may only suppress it (content: none)",
				o.href, o.page, box, o.value)
		}
	}
}

// suppressesMarginBox reports whether a rule only sets a margin box's
// content to none.
func suppressesMarginBox(rule appearance.Rule) bool {
	if len(rule.Context) != 2 || !marginBox.MatchString(rule.Context[1]) {
		return false
	}
	for _, d := range rule.Decls {
		value := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(d.Value), "!important"))
		if strings.ToLower(d.Property) != "content" || value != "none" {
			return false
		}
	}
	return true
}

// firstRestore returns, for every margin box that an @page :first rule
// suppresses, the content the box has on a right page without that rule
// (from the last @page :right rule that sets it, else the last @page rule,
// else none). Units after the first apply it to their own first page, which
// in the monolithic edition is an ordinary right page.
func firstRestore(sheets []sheetRules) map[string]string {
	suppressed, right, base := map[string]bool{}, map[string]string{}, map[string]string{}
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			if len(rule.Context) != 2 || !strings.HasPrefix(strings.ToLower(rule.Context[0]), "@page") || !marginBox.MatchString(rule.Context[1]) {
				continue
			}
			page := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(rule.Context[0]), "@page"))
			name := strings.TrimPrefix(rule.Context[1], "@")
			for _, d := range rule.Decls {
				if strings.ToLower(d.Property) != "content" {
					continue
				}
				switch page {
				case ":first":
					suppressed[name] = true
				case ":right", ":recto":
					right[name] = d.Value
				case "":
					base[name] = d.Value
				}
			}
		}
	}
	out := map[string]string{}
	for name := range suppressed {
		switch {
		case right[name] != "":
			out[name] = right[name]
		case base[name] != "":
			out[name] = base[name]
		default:
			out[name] = "none"
		}
	}
	return out
}

// restoreCSS is the stylesheet that undoes @page :first suppressions on a
// unit's first page.
func restoreCSS(restore map[string]string) string {
	if len(restore) == 0 {
		return ""
	}
	names := make([]string, 0, len(restore))
	for name := range restore {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("@page :first {")
	for _, name := range names {
		fmt.Fprintf(&b, " @%s { content: %s; }", name, restore[name])
	}
	b.WriteString(" }\n")
	return b.String()
}

func appearanceRules(css string) ([]appearance.Rule, error) { return appearance.ParseCSS(css) }
