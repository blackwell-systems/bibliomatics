package units

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Splitting a converted edition into unit documents (ported from the PL2 and
// PL3 research harness, examples/pagination/partition.py and unitplan.py).
// Conversion runs once on the unchanged manuscript, so anchors, numbering,
// contents and index are identical to the monolithic edition.

var (
	partHeading  = regexp.MustCompile(`<h1 id="[^"]*" class="sect0">`)
	indexSection = regexp.MustCompile(`<div class="sect1 tbk-print-index"`)
	bodyOpen     = regexp.MustCompile(`(?s)\A(.*?<body[^>]*>)`)
	anchorAttr   = regexp.MustCompile(`\sid="([^"]+)"`)
	localLink    = regexp.MustCompile(`(\s)href="#([^"]+)"`)
	anyLink      = regexp.MustCompile(`<a\b([^>]*?)\shref="([^"#]*)#([^"]+)"`)
)

// closing is how the converter ends a body: the content wrapper, then the body.
const closing = "</div>\n</body>\n</html>\n"

// Hidden target links, the end sentinel that every non-final unit gets (a
// page break instead of a recto break before an index that starts on either
// side) and the lead page that makes such an index start on a verso.
const (
	unitStyle = "<style>.tbk-unit-target { visibility: hidden; }\n" +
		".tbk-unit-end { break-before: right; height: 1px; }\n" +
		".tbk-unit-end-page { break-before: page; height: 1px; }\n" +
		".tbk-unit-lead { break-after: page; height: 1px; }</style>"
	sentinel     = "<div class=\"tbk-unit-end\"></div>\n"
	sentinelPage = "<div class=\"tbk-unit-end-page\"></div>\n"
	lead         = "<div class=\"tbk-unit-lead\"></div>\n"
)

// withLead makes a unit start on a verso: a lead page the assembly drops.
func withLead(text string) string {
	return strings.Replace(text, "<div id=\"content\">\n", "<div id=\"content\">\n"+lead, 1)
}

// Document is one unit's prepared HTML before any page numbers are applied.
type Document struct {
	Name   string // the unit's file name, also the document name in its URL
	Kind   string // front, part or index
	HTML   string
	First  string          // the unit's first anchor
	Owned  map[string]bool // anchors in this unit
	Target map[string]bool // anchors in this unit that other units link to
	// FreeStart is set on an index whose boundary is a page break, not a
	// recto break: it starts on either side.
	FreeStart bool
	// Trailer is set on a last unit that ends with a page holding its
	// exposure links (see exposureLinks), which assembly drops like every
	// other unit's end sentinel page.
	Trailer bool
}

// SplitEdition cuts the converted HTML before each part heading and before the print
// index, rewrites links that cross units, carries the declared running
// strings, exposes targets that only other units link to, and ends every unit
// but the last with a forced recto sentinel. Names are prefix-0.html,
// prefix-1.html and so on.
func SplitEdition(c *Config, source, prefix string) ([]Document, error) {
	return splitEdition(c, source, prefix, nil)
}

// splitEdition is SplitEdition under the edition's stylesheets, whose
// cascade decides what sets running strings and book counters. Without
// stylesheets, each running string is set to its from element's text.
func splitEdition(c *Config, source, prefix string, sheets []sheetRules) ([]Document, error) {
	head := bodyOpen.FindStringSubmatch(source)
	content := strings.Index(source, `<div id="content">`)
	parts := partHeading.FindAllStringIndex(source, -1)
	if head == nil || content < 0 || len(parts) == 0 || content > parts[0][0] {
		return nil, fmt.Errorf("unsupported converter output: missing body, content or part headings")
	}
	cuts := []int{}
	for _, p := range parts {
		cuts = append(cuts, p[0])
	}
	if c.Split.IsolateIndex {
		idx := indexSection.FindAllStringIndex(source, -1)
		if len(idx) != 1 {
			return nil, fmt.Errorf("isolate_index needs exactly one print index section")
		}
		cuts = append(cuts, idx[0][0])
	}
	sort.Ints(cuts)
	opening := head[1] + "\n"
	bounds := append(append([]int{len(head[0])}, cuts...), len(source))
	var texts []string
	for i := 0; i+1 < len(bounds); i++ {
		body := source[bounds[i]:bounds[i+1]]
		var text string
		switch {
		case i == 0:
			text = opening + body + closing
		case i == len(bounds)-2:
			text = opening + "<div id=\"content\">\n" + body
		default:
			text = opening + "<div id=\"content\">\n" + body + closing
		}
		texts = append(texts, text)
	}
	docs := make([]Document, len(texts))
	owner := map[string]int{}
	for i, text := range texts {
		kind := "part"
		switch {
		case i == 0:
			kind = "front"
		case c.Split.IsolateIndex && i == len(texts)-1:
			kind = "index"
		}
		docs[i] = Document{Name: fmt.Sprintf("%s-%d.html", prefix, i), Kind: kind, Owned: map[string]bool{},
			Target: map[string]bool{}}
		for _, m := range anchorAttr.FindAllStringSubmatch(text, -1) {
			if m[1] == "content" {
				continue // Each unit repeats the converter's content wrapper.
			}
			if j, dup := owner[m[1]]; dup {
				return nil, fmt.Errorf("anchor %s in units %d and %d", m[1], j, i)
			}
			owner[m[1]] = i
			docs[i].Owned[m[1]] = true
			if docs[i].First == "" {
				docs[i].First = m[1]
			}
		}
		if docs[i].First == "" {
			return nil, fmt.Errorf("unit %d has no anchor", i)
		}
	}
	for i := range texts {
		var err error
		texts[i] = localLink.ReplaceAllStringFunc(texts[i], func(m string) string {
			g := localLink.FindStringSubmatch(m)
			space, anchor := g[1], g[2]
			j, ok := owner[anchor]
			if !ok {
				err = fmt.Errorf("link to unknown anchor %s", anchor)
				return m
			}
			if j == i {
				return m
			}
			docs[j].Target[anchor] = true
			return fmt.Sprintf(`%shref="%s#%s"`, space, docs[j].Name, anchor)
		})
		if err != nil {
			return nil, err
		}
	}
	idx := newCascade(sheets, nil, nil)
	if sheets == nil {
		for _, rs := range c.RunningStrings {
			if sel, ok := parseSelector(rs.From); ok && rs.From != "" {
				idx["string-set"] = append(idx["string-set"], staticRule{sel: sel, value: rs.Name + " content(text)"})
			}
		}
	}
	texts, err := carry(c, idx, source, texts, bounds[1:len(bounds)-1])
	if err != nil {
		return nil, err
	}
	if c.Split.IsolateIndex {
		at := bounds[len(bounds)-2]
		for _, sp := range spans(source) {
			if sp.start == at {
				if b := idx.breakBefore(sp.chain); b == "page" {
					docs[len(docs)-1].FreeStart = true
				}
				break
			}
		}
	}
	for i := range texts {
		text := withStyle(texts[i])
		links, err := exposureLinks(text, docs[i].Target)
		if err != nil {
			return nil, fmt.Errorf("unit %d: %w", i, err)
		}
		if i < len(texts)-1 {
			if !strings.HasSuffix(text, closing) {
				return nil, fmt.Errorf("unit %d: unexpected end", i)
			}
			end := sentinel
			if i == len(texts)-2 && docs[i+1].FreeStart {
				end = sentinelPage
			}
			end = strings.Replace(end, "></div>", ">"+links+"</div>", 1)
			text = text[:len(text)-len(closing)] + end + closing
		} else if links != "" {
			at := strings.LastIndex(text, "</body>")
			if at < 0 {
				return nil, fmt.Errorf("unit %d: no body end", i)
			}
			text = text[:at] + strings.Replace(sentinelPage, "></div>", ">"+links+"</div>", 1) + text[at:]
			docs[i].Trailer = true
		}
		docs[i].HTML = text
	}
	return docs, nil
}

func withStyle(text string) string {
	return strings.Replace(text, "</head>", unitStyle+"\n</head>", 1)
}

// carry starts every unit after the first from the edition's state at its
// boundary, which the renderer does not carry from one document to the
// next: the declared running strings' values as a literal string-set on the
// unit's first element (unless that element or its first heading sets them
// itself), and the book counters' values as a counter-reset on its body.
func carry(c *Config, idx cascadeIndex, source string, texts []string, cuts []int) ([]string, error) {
	out := append([]string{}, texts...)
	if len(c.RunningStrings) == 0 && len(c.BookCounters) == 0 {
		return out, nil
	}
	states, err := staticState(c, source, idx, cuts)
	if err != nil {
		return nil, err
	}
	for k, st := range states {
		i := k + 1
		if v := carriedStrings(c, st); v != "" {
			at := strings.Index(out[i], `<div id="content">`)
			if at < 0 {
				return nil, fmt.Errorf("unit %d: no content wrapper", i)
			}
			at += len(`<div id="content">`)
			at += len(out[i][at:]) - len(strings.TrimLeft(out[i][at:], " \t\r\n"))
			if out[i], err = addStyle(out[i], at, "string-set: "+v); err != nil {
				return nil, fmt.Errorf("unit %d: %w", i, err)
			}
		}
		v, err := carriedCounters(c, st)
		if err != nil {
			return nil, err
		}
		if v != "" {
			at := strings.Index(out[i], "<body")
			if at < 0 {
				return nil, fmt.Errorf("unit %d: no body", i)
			}
			if out[i], err = addStyle(out[i], at, "counter-reset: "+v); err != nil {
				return nil, fmt.Errorf("unit %d: %w", i, err)
			}
		}
	}
	return out, nil
}

// exposureLinks returns a hidden empty same-document link to each anchor,
// so that the renderer emits a named destination for it. The links go on
// the unit's end sentinel page (or, for the last unit, a trailing page of
// their own), which assembly drops with its link annotations: the anchored
// elements and the text around them are untouched, so every destination
// keeps the position and page it has in the edition.
func exposureLinks(text string, anchors map[string]bool) (string, error) {
	if len(anchors) == 0 {
		return "", nil
	}
	// One pass over the start tags collects every id attribute, instead of
	// one regular expression per anchor (which dominated the split of a
	// large edition).
	ids := map[string]bool{}
	for _, tag := range startTag.FindAllString(text, -1) {
		for _, m := range idAttr.FindAllStringSubmatch(tag, -1) {
			ids[m[1]] = true
		}
	}
	var names []string
	for a := range anchors {
		names = append(names, a)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, anchor := range names {
		if !ids[anchor] {
			return "", fmt.Errorf("anchor %s not found", anchor)
		}
		b.WriteString(`<a class="tbk-unit-target" href="#` + html.EscapeString(anchor) + `" aria-hidden="true" tabindex="-1"></a>`)
	}
	return b.String(), nil
}

var (
	// An element start tag, and an id attribute inside one (exposureLinks).
	startTag = regexp.MustCompile(`<[a-zA-Z][a-zA-Z0-9]*\b[^>]*>`)
	idAttr   = regexp.MustCompile(`\sid="([^"]*)"`)
)

// pages looks up a target's page in a map or the placeholder.
func pageOf(pages map[string]int, anchor string) (int, bool) {
	if pages == nil {
		return 8888, true
	}
	p, ok := pages[anchor]
	return p, ok
}

var (
	// A whole link to a fragment, start tag to end tag (links do not nest).
	wholeLink = regexp.MustCompile(`(?s)<a\b[^>]*\shref="[^"#]*#([^"]+)"[^>]*>.*?</a>`)
	// The start tag of a print index page link (its ::after prints the page).
	indexClass = regexp.MustCompile(`\sclass="([^"]*\s)?tbk-index-page(\s[^"]*)?"`)
	printSpan  = regexp.MustCompile(`(?s)<span class="(pageref|tbk-digit-box)">.*?</span>`)
	divTag     = regexp.MustCompile(`<div\b|</div>`)
)

// pseudoPage mirrors the renderer's structure for a generated page reference:
// a pseudo-element span holding the text and a span for the number.
const pseudoPage = `<span class="tbk-ref-after">%s<span class="tbk-ref-page">%d</span>%s</span>`

// Reference is a declared page-reference form whose text is materialized:
// the generated ::after content becomes real markup of the renderer's own
// shape (pseudoPage) at the end of each printing link.
type Reference struct {
	// Kind is "span" (links inside a span of class Span, `.Span a::after`),
	// "toc" (links in the contents, `#toc a::after`), "index" (print index
	// page links, `.tbk-index-page::after`) or "marked" (any other declared
	// form: the links its selector matches in the edition carry
	// data-tbk-ref, the form's index, see PrepareEdition).
	Kind   string
	Span   string // the class of the span holding the link
	Before string // generated text before the number
	After  string // generated text after the number
	// Selector is a marked form's selector without its ::after.
	Selector string
	sel      selector
}

var refMark = regexp.MustCompile(`\sdata-tbk-ref="([0-9]+)"`)

// NumberPrinted gives every link that prints its target's page the global
// page (nil pages: the four-digit placeholder) and returns the pages it
// printed. Links in materialized reference spans get the renderer's own
// structure as elements; links in the contents, digit boxes and index get
// a data-tbk-page attribute for the literal stylesheet.
func NumberPrinted(text string, pages map[string]int, materialized []Reference) (string, map[string]int, error) {
	shown := map[string]int{}
	var err error
	var toc, index *Reference
	for k := range materialized {
		switch materialized[k].Kind {
		case "toc":
			toc = &materialized[k]
		case "index":
			index = &materialized[k]
		}
	}
	// insert puts a materialized reference's markup before a link's end tag.
	insert := func(link string, ref *Reference, target string) string {
		p, ok := pageOf(pages, target)
		if !ok {
			err = fmt.Errorf("no page for link target %s", target)
			return link
		}
		shown[target] = p
		end := strings.LastIndex(link, "</a>")
		return link[:end] + fmt.Sprintf(pseudoPage, html.EscapeString(ref.Before), p, html.EscapeString(ref.After)) + link[end:]
	}
	if toc != nil {
		if r := tocRegion(text); r[1] > r[0] {
			region := wholeLink.ReplaceAllStringFunc(text[r[0]:r[1]], func(m string) string {
				return insert(m, toc, wholeLink.FindStringSubmatch(m)[1])
			})
			text = text[:r[0]] + region + text[r[1]:]
		}
	}
	if index != nil {
		text = wholeLink.ReplaceAllStringFunc(text, func(m string) string {
			if !indexClass.MatchString(m[:strings.Index(m, ">")+1]) {
				return m
			}
			return insert(m, index, wholeLink.FindStringSubmatch(m)[1])
		})
	}
	// Links of the other declared forms, marked in the edition.
	marks, numbered := 0, 0
	text = wholeLink.ReplaceAllStringFunc(text, func(m string) string {
		mark := refMark.FindStringSubmatch(m[:strings.Index(m, ">")+1])
		if mark == nil {
			return m
		}
		marks++
		k, _ := strconv.Atoi(mark[1])
		if k >= len(materialized) || materialized[k].Kind != "marked" {
			err = fmt.Errorf("link marked for an unknown page reference form %d", k)
			return m
		}
		numbered++
		return insert(m, &materialized[k], wholeLink.FindStringSubmatch(m)[1])
	})
	if err == nil && numbered != strings.Count(text, ` data-tbk-ref="`) {
		err = fmt.Errorf("%d links of declared page reference forms, %d numbered", strings.Count(text, ` data-tbk-ref="`), numbered)
	}
	for _, ref := range materialized {
		if ref.Kind != "span" && ref.Kind != "" {
			continue
		}
		span := regexp.MustCompile(`(?s)(<span class="` + regexp.QuoteMeta(ref.Span) + `">)(<a\b[^>]*\shref="[^"#]*#([^"]+)"[^>]*>.*?)(</a>)(</span>)`)
		text = span.ReplaceAllStringFunc(text, func(m string) string {
			g := span.FindStringSubmatch(m)
			p, ok := pageOf(pages, g[3])
			if !ok {
				err = fmt.Errorf("no page for link target %s", g[3])
				return m
			}
			shown[g[3]] = p
			return g[1] + g[2] + fmt.Sprintf(pseudoPage, html.EscapeString(ref.Before), p, html.EscapeString(ref.After)) + g[4] + g[5]
		})
	}
	if err != nil {
		return "", nil, err
	}
	regions := printingRegions(text, materialized)
	text = replaceIndexed(anyLink, text, func(start int, g []string) string {
		inside := strings.Contains(g[1], "tbk-index-page") && index == nil
		for _, r := range regions {
			if r[0] <= start && start < r[1] {
				inside = true
			}
		}
		if !inside {
			return g[0]
		}
		p, ok := pageOf(pages, g[3])
		if !ok {
			err = fmt.Errorf("no page for link target %s", g[3])
			return g[0]
		}
		shown[g[3]] = p
		return fmt.Sprintf(`<a%s data-tbk-page="%d" href="%s#%s"`, g[1], p, g[2], g[3])
	})
	return text, shown, err
}

// printingRegions are the contents list and the page-printing spans whose
// links take a data-tbk-page attribute (materialized spans already carry
// their number as elements).
func printingRegions(text string, materialized []Reference) [][2]int {
	var out [][2]int
	skip := map[string]bool{}
	tocDone := false
	for _, r := range materialized {
		if r.Kind == "toc" {
			tocDone = true
		} else if r.Kind == "span" || r.Kind == "" {
			skip[r.Span] = true
		}
	}
	for _, m := range printSpan.FindAllStringSubmatchIndex(text, -1) {
		if !skip[text[m[2]:m[3]]] {
			out = append(out, [2]int{m[0], m[1]})
		}
	}
	if r := tocRegion(text); r[1] > r[0] && !tocDone {
		out = append(out, r)
	}
	return out
}

// tocRegion is the extent of the contents (<div id="toc">), or empty.
func tocRegion(text string) [2]int {
	toc := strings.Index(text, `<div id="toc"`)
	if toc < 0 {
		return [2]int{}
	}
	depth := 0
	for _, m := range divTag.FindAllStringIndex(text[toc:], -1) {
		if text[toc+m[0]:toc+m[1]] == "<div" {
			depth++
		} else {
			depth--
		}
		if depth == 0 {
			return [2]int{toc, toc + m[1]}
		}
	}
	return [2]int{}
}

// replaceIndexed is ReplaceAllStringFunc with the match offset and groups.
func replaceIndexed(re *regexp.Regexp, s string, f func(start int, groups []string) string) string {
	var b strings.Builder
	last := 0
	for _, loc := range re.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(s[last:loc[0]])
		groups := make([]string, len(loc)/2)
		for i := range groups {
			if loc[2*i] >= 0 {
				groups[i] = s[loc[2*i]:loc[2*i+1]]
			}
		}
		b.WriteString(f(loc[0], groups))
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// usesHrefSelectors reports whether any style sheet selects on href
// values, and refuses (an error) one whose href selectors cannot be
// rewritten and evaluated (see rewriteHrefSheet).
func usesHrefSelectors(sheets []string) (bool, error) {
	uses := false
	for _, s := range sheets {
		rw, err := rewriteHrefSheet(s)
		if err != nil {
			if strings.Contains(strings.ToLower(s), "href") {
				return false, err
			}
			continue // Nothing to rewrite in a sheet that never names href.
		}
		uses = uses || rw.selectors > 0
	}
	return uses, nil
}

// rewriteHrefSelectors is rewriteHrefSheet's text.
func rewriteHrefSelectors(css string) (string, error) {
	rw, err := rewriteHrefSheet(css)
	return rw.text, err
}

// PrepareEdition adds what units need to the converted edition before it is
// split: with keepHref, every element with an href also carries its
// original value as data-tbk-href (for href selectors, see
// rewriteHrefSelectors); every link that a marked page reference form's
// selector matches in the edition carries data-tbk-ref, the index of the
// form that its ::after takes in the cascade (the most specific, then the
// last).
func PrepareEdition(source string, refs []Reference, keepHref bool) (string, error) {
	type insertion struct {
		at   int
		text string
	}
	var adds []insertion
	for _, sp := range spans(source) {
		e := sp.chain[len(sp.chain)-1]
		href, has := e.attrs["href"]
		if !has {
			continue
		}
		at := sp.open - 1
		if at > 0 && source[at-1] == '/' {
			at--
		}
		var text string
		if keepHref {
			text += ` data-tbk-href="` + html.EscapeString(html.UnescapeString(href)) + `"`
		}
		if e.tag == "a" && strings.Contains(href, "#") {
			best := -1
			for k := range refs {
				r := &refs[k]
				if r.Kind != "marked" || !r.sel.matches(sp.chain) {
					continue
				}
				if best < 0 || !moreSpecific(refs[best].sel.specificity, r.sel.specificity) {
					best = k
				}
			}
			if best >= 0 {
				text += fmt.Sprintf(` data-tbk-ref="%d"`, best)
			}
		}
		if text != "" {
			adds = append(adds, insertion{at, text})
		}
	}
	var b strings.Builder
	last := 0
	for _, a := range adds {
		if a.at < last || source[a.at] != '>' {
			return "", fmt.Errorf("unexpected start tag at offset %d", a.at)
		}
		b.WriteString(source[last:a.at])
		b.WriteString(a.text)
		last = a.at
	}
	b.WriteString(source[last:])
	return b.String(), nil
}
