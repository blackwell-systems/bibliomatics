// Package inlinesubs finds AsciiDoc inline constructs that Asciidoctor
// silently rewrites in technical text: replacements, character references
// and quote markup inside code spans, backticks that fail to close a code
// span, and, optionally, double hyphens in prose that become em dashes.
//
// It simulates Asciidoctor 2.0's normal inline substitutions on one block's
// raw source, in Asciidoctor's order: passthrough extraction, quotes (strong,
// curved quotes, monospace, emphasis, mark, superscript, subscript), then
// replacements. Each rule was checked against Asciidoctor 2.0.23 output.
package inlinesubs

import (
	"strings"
)

// Context says where a construct sits: inside a code span or in prose.
const (
	Code  = "code"
	Prose = "prose"
)

// Trap is one construct Asciidoctor rewrites. Offset is a byte offset into
// the scanned source.
type Trap struct {
	Offset     int    `json:"-"`
	Context    string `json:"context"`
	Construct  string `json:"construct"`
	Text       string `json:"text"`
	Renders    string `json:"renders"`
	Suggestion string `json:"suggestion"`
}

// Options select optional prose rules.
type Options struct {
	// ProseDashes reports double hyphens in prose that Asciidoctor renders
	// as em dashes, for projects that disallow em dashes.
	ProseDashes bool
}

const (
	masked = 0x00 // passthrough content: never substituted
	marker = 0x02 // consumed quote marker
)

type quote struct {
	name        string
	open, close int // offsets of the first byte of each marker
	width       int // marker width in bytes
}

type scanner struct {
	src   string
	b     []byte // working copy, same length as src
	code  []bool // inside a monospace span's content
	quote []quote
	traps []Trap
	opts  Options
}

// Scan reports the traps in one block's raw source. When allCode is true the
// whole block renders as code, as in a monospaced table cell.
func Scan(src string, allCode bool, opts Options) []Trap {
	s := &scanner{src: src, b: []byte(src), code: make([]bool, len(src)), opts: opts}
	if allCode {
		for i := range s.code {
			s.code[i] = true
		}
	}
	s.passthroughs()
	s.quotes()
	s.replacements()
	sortTraps(s.traps)
	return s.traps
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 }
func isAlnum(c byte) bool { return isAlpha(c) || c >= '0' && c <= '9' }

// left is the character before offset i as Asciidoctor sees it after
// special characters are escaped: <, > and & become entities ending in ";".
func (s *scanner) left(i int) (byte, bool) {
	if i <= 0 {
		return 0, false
	}
	c := s.b[i-1]
	if c == '<' || c == '>' || c == '&' {
		return ';', true
	}
	return c, true
}

func (s *scanner) mask(from, to int) {
	for i := from; i < to; i++ {
		s.b[i] = masked
	}
}

// passthroughs masks content Asciidoctor extracts before any substitution.
func (s *scanner) passthroughs() {
	b := s.b
	n := len(b)
	// pass:[...] and pass:subs[...]
	for i := 0; i+5 < n; i++ {
		if string(b[i:i+5]) != "pass:" || (i > 0 && b[i-1] == '\\') {
			continue
		}
		j := i + 5
		for j < n && (b[j] >= 'a' && b[j] <= 'z' || b[j] == ',') {
			j++
		}
		if j >= n || b[j] != '[' {
			continue
		}
		k := j + 1
		for k < n && !(b[k] == ']' && b[k-1] != '\\') {
			k++
		}
		if k < n {
			s.mask(i, k+1)
			i = k
		}
	}
	// +++...+++, $$...$$ and ++...++, unconstrained.
	for _, delim := range []string{"+++", "$$", "++"} {
		s.unconstrainedPass(delim)
	}
	// Constrained +...+ and literal monospace `+...+`.
	for i := 0; i < n; i++ {
		c := b[i]
		if c != '+' && c != '`' {
			continue
		}
		if l, ok := s.left(i); ok && (isWord(l) || l == ';' || l == ':' || l == '\\') {
			continue
		}
		if c == '`' {
			if i+1 < n && b[i+1] == '+' {
				if j := strings.Index(string(b[i+2:]), "+`"); j > 0 {
					end := i + 2 + j + 2
					if end >= n || !isWord(b[end]) {
						// Literal monospace: a code span whose content is protected.
						s.mask(i+1, end-1)
						i = end - 1
					}
				}
			}
			continue
		}
		if i+1 >= n || isSpace(b[i+1]) {
			continue
		}
		for j := i + 1; j < n; j++ {
			if b[j] == '+' && !isSpace(b[j-1]) && (j+1 >= n || !isWord(b[j+1])) {
				s.mask(i, j+1)
				i = j
				break
			}
		}
	}
}

func (s *scanner) unconstrainedPass(delim string) {
	b := s.b
	w := len(delim)
	for i := 0; i+w <= len(b); i++ {
		if string(b[i:i+w]) != delim || (i > 0 && b[i-1] == '\\') {
			continue
		}
		rest := string(b[i+w:])
		j := strings.Index(rest, delim)
		if j < 1 {
			continue
		}
		s.mask(i, i+w+j+w)
		i += w + j + w - 1
	}
}

// quotes runs the quote substitutions in Asciidoctor's order, consuming
// markers so later rules see what Asciidoctor sees.
func (s *scanner) quotes() {
	s.unconstrained("strong", "**")
	s.constrained("strong", "*", "*", ";:}", "")
	s.constrained("double-quote", "\"`", "`\"", ";:}", "")
	s.constrained("single-quote", "'`", "`'", ";:`}", "")
	s.monospace()
	s.unconstrained("emphasis", "__")
	s.constrained("emphasis", "_", "_", ";:}", "")
	s.unconstrained("mark", "##")
	s.constrained("mark", "#", "#", "&;:}", "")
	s.script("superscript", '^')
	s.script("subscript", '~')
	// Quote markup is a trap only where a marker sits inside code.
	for _, q := range s.quote {
		if q.name == "monospace" {
			continue
		}
		at := -1
		switch {
		case s.code[q.open]:
			at = q.open
		case s.code[q.close]:
			at = q.close
		}
		if at < 0 {
			continue
		}
		text := s.src[q.open : q.close+q.width]
		s.add(at, Code, q.name, text, renders(q.name), "protect the code with literal monospace `+...+`")
	}
}

func renders(name string) string {
	switch name {
	case "strong":
		return "bold text without the asterisks"
	case "emphasis":
		return "italic text without the underscores"
	case "mark":
		return "highlighted text without the hash marks"
	case "superscript":
		return "superscript without the carets"
	case "subscript":
		return "subscript without the tildes"
	case "double-quote", "single-quote":
		return "curved quotation marks"
	}
	return name
}

func (s *scanner) record(name string, open, close, width int) {
	for i := 0; i < width; i++ {
		s.b[open+i] = marker
		s.b[close+i] = marker
	}
	s.quote = append(s.quote, quote{name, open, close, width})
}

// unconstrained matches DELIM(.+?)DELIM anywhere, multiline, unescaped.
func (s *scanner) unconstrained(name, delim string) {
	b := s.b
	w := len(delim)
	for i := 0; i+w <= len(b); i++ {
		if string(b[i:i+w]) != delim || (i > 0 && b[i-1] == '\\') {
			continue
		}
		j := strings.Index(string(b[i+w:]), delim)
		if j < 1 {
			continue
		}
		s.record(name, i, i+w+j, w)
		i += w + j + w - 1
	}
}

// constrained matches OPEN(\S|\S.*?\S)CLOSE with Asciidoctor's boundaries:
// the character before OPEN is not a word character or one of leftExtra,
// and the character after CLOSE is not a word character or rightExtra.
func (s *scanner) constrained(name, open, close, leftExtra, rightExtra string) {
	b := s.b
	n := len(b)
	wo, wc := len(open), len(close)
	for i := 0; i+wo <= n; i++ {
		if string(b[i:i+wo]) != open {
			continue
		}
		if l, ok := s.left(i); ok && (isWord(l) || strings.IndexByte(leftExtra, l) >= 0 || l == '\\') {
			continue
		}
		start := i + wo
		if start >= n || isSpace(b[start]) {
			continue
		}
		for j := start; j+wc <= n; j++ {
			if string(b[j:j+wc]) != close || j == start || isSpace(b[j-1]) {
				continue
			}
			after := j + wc
			if after < n && (isWord(b[after]) || strings.IndexByte(rightExtra, b[after]) >= 0) {
				continue
			}
			if wo == 1 && wc == 1 {
				s.record(name, i, j, 1)
			} else {
				s.recordPair(name, i, wo, j, wc)
			}
			i = j + wc - 1
			break
		}
	}
}

func (s *scanner) recordPair(name string, open, wo, close, wc int) {
	for k := 0; k < wo; k++ {
		s.b[open+k] = marker
	}
	for k := 0; k < wc; k++ {
		s.b[close+k] = marker
	}
	s.quote = append(s.quote, quote{name, open, close, max(wo, wc)})
}

// monospace finds code spans. A backtick followed by a word character, a
// quote or a backtick cannot close a constrained span: Asciidoctor extends
// the span to a later backtick or forms none, so that backtick is a trap.
func (s *scanner) monospace() {
	b := s.b
	n := len(b)
	// ``unconstrained``
	for i := 0; i+2 <= n; i++ {
		if b[i] != '`' || i+1 >= n || b[i+1] != '`' || (i > 0 && b[i-1] == '\\') {
			continue
		}
		j := strings.Index(string(b[i+2:]), "``")
		if j < 1 {
			continue
		}
		s.markCode(i+2, i+2+j)
		s.record("monospace", i, i+2+j, 2)
		i += 2 + j + 1
	}
	reported := map[int]bool{}
	nonClosing := func(j int) bool {
		return j+1 < n && (isWord(b[j+1]) || b[j+1] == '"' || b[j+1] == '\'' || b[j+1] == '`')
	}
	for i := 0; i < n; i++ {
		if b[i] != '`' {
			continue
		}
		if l, ok := s.left(i); ok && (isWord(l) || strings.IndexByte(";:\"'`}\\", l) >= 0) {
			continue
		}
		start := i + 1
		if start >= n || isSpace(b[start]) {
			continue
		}
		closed := false
		for j := start; j < n; j++ {
			if b[j] != '`' || j == start || isSpace(b[j-1]) {
				continue
			}
			if nonClosing(j) {
				continue
			}
			for k := start; k < j; k++ {
				if b[k] == '`' && !isSpace(b[k-1]) && nonClosing(k) && !reported[k] {
					reported[k] = true
					s.backtickTrap(k)
				}
			}
			s.markCode(start, j)
			s.record("monospace", i, j, 1)
			i = j
			closed = true
			break
		}
		if !closed {
			// No span forms; report the first backtick that looked like
			// the intended close.
			for k := start; k < n; k++ {
				if b[k] == '`' && !isSpace(b[k-1]) && nonClosing(k) && !reported[k] {
					reported[k] = true
					s.backtickTrap(k)
					break
				}
			}
		}
	}
}

func (s *scanner) backtickTrap(k int) {
	next := string(s.src[k+1])
	what := "a letter or digit"
	switch next {
	case "'":
		what = "an apostrophe"
	case "\"":
		what = "a double quote"
	case "`":
		what = "another backtick"
	}
	s.add(k, Prose, "unclosed-code", s.src[k:k+2], "a code span that does not end here ("+what+" follows the backtick): it extends to a later backtick or does not form, leaving literal backticks", "add {empty} after the closing backtick, as in `Widget`{empty}'s, or reword")
}

func (s *scanner) markCode(from, to int) {
	for i := from; i < to; i++ {
		s.code[i] = true
	}
}

// script matches ^text^ and ~text~: unconstrained, no whitespace inside.
func (s *scanner) script(name string, c byte) {
	b := s.b
	for i := 0; i < len(b); i++ {
		if b[i] != c || (i > 0 && b[i-1] == '\\') {
			continue
		}
		for j := i + 1; j < len(b); j++ {
			if isSpace(b[j]) || b[j] == masked {
				break
			}
			if b[j] == c {
				if j > i+1 {
					s.record(name, i, j, 1)
					i = j
				}
				break
			}
		}
	}
}

// replacements runs Asciidoctor's replacement rules in order. A backslash
// before a construct keeps it literal. Matched characters are consumed so a
// later rule cannot reuse them, as in Asciidoctor's sequential passes.
func (s *scanner) replacements() {
	b := s.b
	n := len(b)
	inCode := func(i int) bool { return s.code[i] }
	escaped := func(i int) bool { return i > 0 && b[i-1] == '\\' }
	consume := func(from, to int) {
		for k := from; k < to; k++ {
			b[k] = marker
		}
	}
	// Character references: &name; &#ddd; &#xhh; render as the character.
	for i := 0; i < n; i++ {
		if b[i] != '&' || !inCode(i) {
			continue
		}
		if l := entityLength(b[i+1:]); l > 0 {
			if !escaped(i) {
				s.add(i, Code, "character-reference", s.src[i:i+1+l], "the referenced character instead of the spelled reference", "protect the code with literal monospace `+...+`")
			}
			consume(i, i+1+l)
		}
	}
	literal := func(text, construct, glyph string) {
		w := len(text)
		for i := 0; i+w <= n; i++ {
			if string(b[i:i+w]) != text {
				continue
			}
			if !escaped(i) && inCode(i) {
				s.add(i, Code, construct, text, glyph, "protect the code with literal monospace `+...+`")
			}
			consume(i, i+w)
			i += w - 1
		}
	}
	literal("(C)", "mark-symbol", "U+00A9 copyright sign")
	literal("(R)", "mark-symbol", "U+00AE registered sign")
	literal("(TM)", "mark-symbol", "U+2122 trade mark sign")
	// Spaced double hyphen: (^|\n| |\\)--( |\n|$).
	for i := 0; i+2 <= n; i++ {
		if b[i] != '-' || b[i+1] != '-' {
			continue
		}
		before := i == 0 || b[i-1] == ' ' || b[i-1] == '\n' || b[i-1] == '\\'
		after := i+2 == n || b[i+2] == ' ' || b[i+2] == '\n'
		if !before || !after {
			continue
		}
		if !escaped(i) {
			s.dash(i)
		}
		consume(i, i+2)
		i++
	}
	// Joined double hyphen: (\w)\\?--(?=\w).
	for i := 1; i+2 < n; i++ {
		if b[i] != '-' || b[i+1] != '-' || !isWord(b[i+2]) {
			continue
		}
		esc := b[i-1] == '\\' && i >= 2 && isWord(b[i-2])
		if !esc && !isWord(b[i-1]) {
			continue
		}
		if !esc {
			s.dash(i)
		}
		consume(i, i+2)
		i++
	}
	literal("...", "ellipsis", "U+2026 horizontal ellipsis and a zero-width space")
	// Apostrophe between an alphanumeric and a letter.
	for i := 1; i+1 < n; i++ {
		if b[i] != '\'' || !isAlpha(b[i+1]) {
			continue
		}
		esc := b[i-1] == '\\' && i >= 2 && isAlnum(b[i-2])
		if !esc && !isAlnum(b[i-1]) {
			continue
		}
		if !esc && inCode(i) {
			s.add(i, Code, "apostrophe", s.src[i-1:i+2], "U+2019 right single quotation mark", "protect the code with literal monospace `+...+`")
		}
		consume(i, i+1)
	}
	literal("->", "arrow", "U+2192 rightwards arrow")
	literal("=>", "arrow", "U+21D2 rightwards double arrow")
	literal("<-", "arrow", "U+2190 leftwards arrow")
	literal("<=", "arrow", "U+21D0 leftwards double arrow")
}

func (s *scanner) dash(i int) {
	if s.code[i] {
		s.add(i, Code, "double-hyphen", "--", "U+2014 em dash", "protect the code with literal monospace `+...+`")
	} else if s.opts.ProseDashes {
		s.add(i, Prose, "double-hyphen", "--", "U+2014 em dash", "reword with a colon, comma, semicolon or parentheses, or escape it as \\--")
	}
}

// entityLength matches [a-zA-Z][a-zA-Z]+\d{0,2}; or #\d\d\d{0,4}; or
// #x[0-9a-fA-F]{2,5}; and returns its length including the semicolon.
func entityLength(b []byte) int {
	i := 0
	switch {
	case len(b) > 0 && b[0] == '#' && len(b) > 1 && (b[1] == 'x'):
		i = 2
		for i < len(b) && i < 7 && isHex(b[i]) {
			i++
		}
		if i-2 < 2 {
			return 0
		}
	case len(b) > 0 && b[0] == '#':
		i = 1
		for i < len(b) && i < 7 && b[i] >= '0' && b[i] <= '9' {
			i++
		}
		if i-1 < 2 {
			return 0
		}
	default:
		for i < len(b) && (b[i] >= 'a' && b[i] <= 'z' || b[i] >= 'A' && b[i] <= 'Z') {
			i++
		}
		if i < 2 {
			return 0
		}
		d := 0
		for i < len(b) && d < 2 && b[i] >= '0' && b[i] <= '9' {
			i++
			d++
		}
	}
	if i < len(b) && b[i] == ';' {
		return i + 1
	}
	return 0
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func (s *scanner) add(offset int, context, construct, text, renders, suggestion string) {
	s.traps = append(s.traps, Trap{Offset: offset, Context: context, Construct: construct, Text: text, Renders: renders, Suggestion: suggestion})
}

func sortTraps(t []Trap) {
	for i := 1; i < len(t); i++ {
		for j := i; j > 0 && t[j].Offset < t[j-1].Offset; j-- {
			t[j], t[j-1] = t[j-1], t[j]
		}
	}
}
