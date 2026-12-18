package appearance

import (
	"fmt"
	"strings"
)

// cssSkeleton writes a comment-free stylesheet in a canonical form for the
// role contract's structure comparison: whitespace that CSS ignores never
// counts, so `a{color:red;--x:1}` and `a { color: red; --x: 1; }` are the
// same. Statements are split at top-level `{`, `;` and `}`. In every
// statement whitespace runs become one space and spaces next to `,`, after
// `(`, before `)` and before `!` are dropped; in a declaration the spaces
// around its colon are dropped; in a selector the spaces around the `>`,
// `+` and `~` combinators are dropped; in an at-rule prelude the spaces
// around colons inside parentheses (media features) are dropped. Declarations always end in `;` and
// empty statements are dropped. Strings are kept as written. Whitespace
// that can matter (a descendant combinator, `a :hover`, `1px solid`,
// `calc(1px + 2px)`, `and (` in a media query) is kept as one space.
func cssSkeleton(text string) string {
	var out strings.Builder
	start, paren := 0, 0
	emit := func(seg string, term byte) {
		seg = canonicalStatement(seg, term)
		switch term {
		case '{':
			out.WriteString(seg + "{")
		case ';':
			if seg != "" {
				out.WriteString(seg + ";")
			}
		case '}':
			if seg != "" {
				out.WriteString(seg + ";")
			}
			out.WriteString("}")
		default:
			out.WriteString(seg)
		}
	}
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '"', '\'':
			i = stringEnd(text, i)
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '{', '}', ';':
			if paren == 0 {
				emit(text[start:i], c)
				start = i + 1
			}
		}
	}
	emit(text[start:], 0)
	return out.String()
}

// stringEnd returns the index of the quote closing the string that starts
// at text[i] (or the last index if it is unterminated).
func stringEnd(text string, i int) int {
	q := text[i]
	for j := i + 1; j < len(text); j++ {
		if text[j] == '\\' {
			j++
			continue
		}
		if text[j] == q {
			return j
		}
	}
	return len(text) - 1
}

func isCSSSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// canonicalStatement canonicalizes one statement; term is the character
// that ends it.
func canonicalStatement(seg string, term byte) string {
	// Collapse whitespace outside strings.
	var b []byte
	space := false
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if c == '"' || c == '\'' {
			j := stringEnd(seg, i)
			if space && len(b) > 0 {
				b = append(b, ' ')
			}
			space = false
			b = append(b, seg[i:j+1]...)
			i = j
			continue
		}
		if isCSSSpace(c) {
			space = true
			continue
		}
		if space && len(b) > 0 {
			b = append(b, ' ')
		}
		space = false
		b = append(b, c)
	}
	s := string(b)
	decl := term != '{' && !strings.HasPrefix(s, "@") && topLevelIndex(s, ":") >= 0
	selector := term == '{' && !strings.HasPrefix(s, "@")
	atPrelude := strings.HasPrefix(s, "@")
	drop := func(s string, at int) string { return s[:at] + s[at+1:] }
	// Drop single spaces next to insignificant punctuation, outside strings
	// and, for colons and combinators, only at the top level.
	for changed := true; changed; {
		changed = false
		depth := 0
		firstColon := -1
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '"' || c == '\'' {
				i = stringEnd(s, i)
				continue
			}
			switch c {
			case '(':
				depth++
			case ')':
				depth--
			}
			if c != ' ' {
				if c == ':' && depth == 0 && firstColon < 0 {
					firstColon = i
				}
				continue
			}
			var prev, next byte
			if i > 0 {
				prev = s[i-1]
			}
			if i+1 < len(s) {
				next = s[i+1]
			}
			insignificant := prev == ',' || next == ',' || prev == '(' || next == ')' || next == '!' ||
				(decl && depth == 0 && firstColon < 0 && next == ':') ||
				(decl && depth == 0 && prev == ':' && firstColon == i-1) ||
				(atPrelude && depth > 0 && (prev == ':' || next == ':')) ||
				(selector && depth == 0 && (prev == '>' || next == '>' || prev == '+' || next == '+' || prev == '~' || next == '~'))
			if insignificant {
				s = drop(s, i)
				changed = true
				break
			}
		}
	}
	return s
}

// topLevelIndex finds sub outside strings and parentheses, or -1.
func topLevelIndex(s, sub string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\'':
			i = stringEnd(s, i)
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && strings.HasPrefix(s[i:], sub):
			return i
		}
	}
	return -1
}

// skeletonDifference describes the first statement where two skeletons
// differ, with paint roles shown as <paint>.
func skeletonDifference(a, b, nameA, nameB string) string {
	split := func(s string) []string {
		var out []string
		at := 0
		for _, e := range statementEnds(s) {
			out = append(out, s[at:e])
			at = e
		}
		if at < len(s) {
			out = append(out, s[at:])
		}
		return out
	}
	sa, sb := split(a), split(b)
	show := func(s []string, i int) string {
		if i >= len(s) {
			return "nothing"
		}
		return fmt.Sprintf("%q", strings.ReplaceAll(s[i], "\x00", "<paint>"))
	}
	for i := 0; i < len(sa) || i < len(sb); i++ {
		if i >= len(sa) || i >= len(sb) || sa[i] != sb[i] {
			return fmt.Sprintf("%s has %s where %s has %s; every appearance needs the same rules and declarations, "+
				"differing only in paint values", nameA, show(sa, i), nameB, show(sb, i))
		}
	}
	return "the role counts differ"
}
