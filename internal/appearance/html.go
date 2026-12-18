package appearance

import "strings"

// A small scanner for the converted HTML: it finds real start tags and
// their attributes, so text that merely looks like markup (a code listing
// with `data="ok"` or `src="x.png"`, which HTML does not require to be
// escaped) is never taken for an attribute. Comments, CDATA sections,
// doctypes, processing instructions, end tags and the contents of raw text
// and escapable raw text elements are skipped.

// htmlAttr is one attribute of a start tag. ValueStart and ValueEnd are the
// byte offsets of the value in the document (quotes excluded); both are -1
// for an attribute without a value.
type htmlAttr struct {
	Name                 string // lower case
	Value                string
	ValueStart, ValueEnd int
}

// htmlTag is one start tag.
type htmlTag struct {
	Name       string // lower case
	Start, End int    // the tag's own bytes, from '<' to just after '>'
	Attrs      []htmlAttr
}

func (t htmlTag) attr(name string) (htmlAttr, bool) {
	for _, a := range t.Attrs {
		if a.Name == name {
			return a, true
		}
	}
	return htmlAttr{}, false
}

// rawText are the elements whose contents are not markup.
var rawText = map[string]bool{"script": true, "style": true, "textarea": true, "title": true,
	"xmp": true, "iframe": true, "noembed": true, "noframes": true, "plaintext": true}

func isTagNameStart(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isHTMLSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// scanTags returns every start tag of html in document order.
func scanTags(html string) []htmlTag {
	var out []htmlTag
	i := 0
	skipTo := func(from int, marker string) int {
		j := strings.Index(html[from:], marker)
		if j < 0 {
			return len(html)
		}
		return from + j + len(marker)
	}
	for i < len(html) {
		lt := strings.IndexByte(html[i:], '<')
		if lt < 0 {
			break
		}
		i += lt
		rest := html[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			i = skipTo(i+4, "-->")
			continue
		case strings.HasPrefix(rest, "<![CDATA["):
			i = skipTo(i+9, "]]>")
			continue
		case strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?") ||
			strings.HasPrefix(rest, "</") && len(rest) > 2 && isTagNameStart(rest[2]):
			i = skipTo(i+2, ">")
			continue
		case len(rest) < 2 || !isTagNameStart(rest[1]):
			// A bare "<" in text.
			i++
			continue
		}
		tag, end := scanStartTag(html, i)
		out = append(out, tag)
		i = end
		if rawText[tag.Name] && !selfClosed(html, tag) {
			j := indexEndTag(html, i, tag.Name)
			if j < 0 {
				break
			}
			i = j
		}
	}
	return out
}

// indexEndTag returns the offset of the first "</name" at or after from,
// matching name case-insensitively in ASCII (tag names are ASCII), or -1.
func indexEndTag(html string, from int, name string) int {
	for i := from; ; i++ {
		j := strings.Index(html[i:], "</")
		if j < 0 {
			return -1
		}
		i += j
		rest := html[i+2:]
		if len(rest) >= len(name) && strings.EqualFold(rest[:len(name)], name) {
			return i
		}
	}
}

func selfClosed(html string, t htmlTag) bool {
	return t.End >= 2 && html[t.End-2] == '/'
}

// scanStartTag reads the start tag beginning at html[at] == '<'.
func scanStartTag(html string, at int) (htmlTag, int) {
	i := at + 1
	j := i
	for j < len(html) && !isHTMLSpace(html[j]) && html[j] != '>' && html[j] != '/' {
		j++
	}
	t := htmlTag{Name: strings.ToLower(html[i:j]), Start: at}
	i = j
	for i < len(html) {
		for i < len(html) && (isHTMLSpace(html[i]) || html[i] == '/') {
			i++
		}
		if i >= len(html) {
			break
		}
		if html[i] == '>' {
			i++
			break
		}
		// Attribute name.
		j = i
		for j < len(html) && !isHTMLSpace(html[j]) && html[j] != '>' && html[j] != '/' && html[j] != '=' {
			j++
		}
		if j == i {
			// A stray character such as '=' with no name; consume it.
			j++
		}
		a := htmlAttr{Name: strings.ToLower(html[i:j]), ValueStart: -1, ValueEnd: -1}
		i = j
		k := i
		for k < len(html) && isHTMLSpace(html[k]) {
			k++
		}
		if k < len(html) && html[k] == '=' {
			k++
			for k < len(html) && isHTMLSpace(html[k]) {
				k++
			}
			if k < len(html) && (html[k] == '"' || html[k] == '\'') {
				q := html[k]
				e := strings.IndexByte(html[k+1:], q)
				if e < 0 {
					e = len(html) - k - 1
				}
				a.ValueStart, a.ValueEnd = k+1, k+1+e
				i = min(len(html), k+1+e+1)
			} else {
				e := k
				for e < len(html) && !isHTMLSpace(html[e]) && html[e] != '>' {
					e++
				}
				a.ValueStart, a.ValueEnd = k, e
				i = e
			}
			a.Value = html[a.ValueStart:a.ValueEnd]
		}
		t.Attrs = append(t.Attrs, a)
	}
	t.End = i
	return t, i
}

// srcSpans returns the value spans of every src attribute in a real start tag.
func srcSpans(html string) [][2]int {
	var out [][2]int
	for _, t := range scanTags(html) {
		if a, ok := t.attr("src"); ok && a.ValueStart >= 0 {
			out = append(out, [2]int{a.ValueStart, a.ValueEnd})
		}
	}
	return out
}

// SrcValues returns the value of every src attribute of a real start tag,
// in document order and as written (entities not decoded). Text that only
// looks like markup is skipped: escaped text such as `&lt;img src="x"&gt;`,
// comments, CDATA sections and the contents of raw text elements (script,
// style, textarea, title and the like).
func SrcValues(html string) []string { return srcValues(html) }

// srcValues returns the value of every src attribute in a real start tag.
func srcValues(html string) []string {
	var out []string
	for _, s := range srcSpans(html) {
		out = append(out, html[s[0]:s[1]])
	}
	return out
}

// refusedAttributes names the first attribute the contract cannot follow
// (another image or resource reference), or "".
func refusedAttributes(html string) string {
	for _, t := range scanTags(html) {
		for _, a := range t.Attrs {
			switch a.Name {
			case "srcset", "poster", "xlink:href", "data":
				return a.Name + " on <" + t.Name + ">"
			}
		}
	}
	return ""
}
