package units

import (
	"fmt"
	"strings"
)

// Style rules keyed on href values (for example contents rules such as
// li:has(> a[href="#x"])) would stop matching once units rewrite cross-unit
// links, so units keep every original href as data-tbk-href and serve the
// edition's style sheets to unit renders with every attribute selector on
// href rewritten to data-tbk-href, in place. This file walks style sheet
// text as CSS tokens: comments, strings and escapes are skipped, at-rules
// with nested rule lists (@media, @supports, @layer, @container, @scope,
// @document) are entered, other at-rules and every declaration block are
// copied unchanged (so attr(href) in content keeps reading the rewritten
// href, which link resolution needs), and only selector preludes are
// rewritten. Every selector list that holds an href attribute selector must
// then parse with the units selector engine, or the rewrite is refused.

const keptHref = "data-tbk-href"

// nestingAtRules hold rule lists rather than declarations.
var nestingAtRules = map[string]bool{"media": true, "supports": true, "layer": true, "container": true, "scope": true,
	"document": true, "-moz-document": true}

// hrefRewrite is the result of rewriting one style sheet.
type hrefRewrite struct {
	text      string
	selectors int // selector lists that held an href attribute selector
}

// rewriteHrefSheet rewrites every attribute selector on href in css's
// selector preludes to data-tbk-href.
func rewriteHrefSheet(css string) (hrefRewrite, error) {
	w := &hrefWriter{src: css}
	if err := w.rules(false); err != nil {
		return hrefRewrite{}, err
	}
	return hrefRewrite{text: w.out.String(), selectors: w.selectors}, nil
}

type hrefWriter struct {
	src       string
	i         int
	out       strings.Builder
	selectors int
}

// skipComment copies a comment at w.i, if any.
func (w *hrefWriter) skipComment() bool {
	if strings.HasPrefix(w.src[w.i:], "/*") {
		end := strings.Index(w.src[w.i+2:], "*/")
		stop := len(w.src)
		if end >= 0 {
			stop = w.i + 2 + end + 2
		}
		w.out.WriteString(w.src[w.i:stop])
		w.i = stop
		return true
	}
	return false
}

// stringEnd is the offset after the quoted string at i (with escapes).
func stringEnd(src string, i int) (int, error) {
	q := src[i]
	j := i + 1
	for j < len(src) && src[j] != q {
		if src[j] == '\\' {
			j++
		} else if src[j] == '\n' {
			return 0, fmt.Errorf("unterminated string at offset %d", i)
		}
		j++
	}
	if j >= len(src) {
		return 0, fmt.Errorf("unterminated string at offset %d", i)
	}
	return j + 1, nil
}

// copyString copies a quoted string at w.i (with escapes).
func (w *hrefWriter) copyString() error {
	j, err := stringEnd(w.src, w.i)
	if err != nil {
		return err
	}
	w.out.WriteString(w.src[w.i:j])
	w.i = j
	return nil
}

// copyBlock copies a {...} block at w.i unchanged (strings, comments and
// nested blocks included).
func (w *hrefWriter) copyBlock() error {
	depth := 0
	for w.i < len(w.src) {
		if w.skipComment() {
			continue
		}
		switch c := w.src[w.i]; c {
		case '"', '\'':
			if err := w.copyString(); err != nil {
				return err
			}
			continue
		case '\\':
			w.out.WriteString(w.src[w.i:min(w.i+2, len(w.src))])
			w.i = min(w.i+2, len(w.src))
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				w.out.WriteByte(c)
				w.i++
				return nil
			}
		}
		w.out.WriteByte(w.src[w.i])
		w.i++
	}
	return fmt.Errorf("unterminated block")
}

// rules rewrites a rule list until its closing brace (nested) or the end.
func (w *hrefWriter) rules(nested bool) error {
	for w.i < len(w.src) {
		if w.skipComment() {
			continue
		}
		c := w.src[w.i]
		switch {
		case c == '}' && nested:
			w.out.WriteByte(c)
			w.i++
			return nil
		case c == '}':
			return fmt.Errorf("unexpected } at offset %d", w.i)
		case strings.IndexByte(" \t\r\n\f;", c) >= 0:
			w.out.WriteByte(c)
			w.i++
		case c == '@':
			if err := w.atRule(); err != nil {
				return err
			}
		default:
			if err := w.styleRule(); err != nil {
				return err
			}
		}
	}
	if nested {
		return fmt.Errorf("unterminated block")
	}
	return nil
}

// atRule copies an at-rule, entering the rule list of a nesting one.
func (w *hrefWriter) atRule() error {
	j := w.i + 1
	for j < len(w.src) && (isNameByte(w.src[j], false)) {
		j++
	}
	name := strings.ToLower(w.src[w.i+1 : j])
	// The prelude, up to its block or semicolon.
	for w.i < len(w.src) {
		if w.skipComment() {
			continue
		}
		switch c := w.src[w.i]; c {
		case '"', '\'':
			if err := w.copyString(); err != nil {
				return err
			}
			continue
		case ';':
			w.out.WriteByte(c)
			w.i++
			return nil
		case '{':
			if nestingAtRules[name] {
				w.out.WriteByte(c)
				w.i++
				return w.rules(true)
			}
			return w.copyBlock()
		}
		w.out.WriteByte(w.src[w.i])
		w.i++
	}
	return nil
}

// styleRule rewrites a style rule's selector prelude and copies its
// declaration block.
func (w *hrefWriter) styleRule() error {
	start := w.i
	var prelude strings.Builder
	href := false
	ident := func(k int) int {
		n := k
		for n < len(w.src) && isNameByte(w.src[n], n == k) {
			n++
		}
		return n
	}
	for w.i < len(w.src) && w.src[w.i] != '{' {
		if strings.HasPrefix(w.src[w.i:], "/*") {
			end := strings.Index(w.src[w.i+2:], "*/")
			if end < 0 {
				return fmt.Errorf("unterminated comment")
			}
			w.i += 2 + end + 2 // Comments in selectors are dropped.
			continue
		}
		switch c := w.src[w.i]; c {
		case '"', '\'':
			j, err := stringEnd(w.src, w.i)
			if err != nil {
				return err
			}
			prelude.WriteString(w.src[w.i:j])
			w.i = j
			continue
		case '\\':
			prelude.WriteString(w.src[w.i:min(w.i+2, len(w.src))])
			w.i = min(w.i+2, len(w.src))
			continue
		case '}', ';':
			return fmt.Errorf("selector without a block at offset %d", start)
		case '[':
			prelude.WriteByte(c)
			w.i++
			// Whitespace, an optional namespace prefix (ident, * or empty,
			// then | not followed by =), then the attribute name.
			k := w.i
			for k < len(w.src) && strings.IndexByte(" \t\r\n\f", w.src[k]) >= 0 {
				k++
			}
			name := k
			switch {
			case k < len(w.src) && w.src[k] == '|' && (k+1 >= len(w.src) || w.src[k+1] != '='):
				name = k + 1
			case k < len(w.src) && w.src[k] == '*' && k+1 < len(w.src) && w.src[k+1] == '|':
				name = k + 2
			default:
				if n := ident(k); n > k && n < len(w.src) && w.src[n] == '|' && (n+1 >= len(w.src) || w.src[n+1] != '=') {
					name = n + 1
				}
			}
			end := ident(name)
			if strings.EqualFold(w.src[name:end], "href") {
				prelude.WriteString(w.src[w.i:name] + keptHref)
				w.i = end
				href = true
			}
			continue
		}
		prelude.WriteByte(w.src[w.i])
		w.i++
	}
	if w.i >= len(w.src) {
		return fmt.Errorf("selector without a block at offset %d", start)
	}
	text := prelude.String()
	if href {
		w.selectors++
		for _, item := range splitTop(text) {
			item = strings.TrimSpace(item)
			for _, p := range []string{"::before", "::after", ":before", ":after", "::marker", "::first-letter", "::first-line"} {
				item = strings.TrimSuffix(item, p)
			}
			if _, ok := parseSelector(item); !ok {
				return fmt.Errorf("cannot evaluate selector %q, which selects on href values", strings.TrimSpace(text))
			}
		}
	}
	w.out.WriteString(text)
	return w.copyBlock()
}
