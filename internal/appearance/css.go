// Package appearance decides whether several appearances of one edition
// share page geometry, and derives the paint-only transform that turns the
// laid-out primary appearance into each other one.
//
// Everything here is conservative: a construct the contract does not
// understand is a refusal, never an assumption. See
// docs/architecture/geometry-reuse-design.md.
package appearance

import (
	"fmt"
	"strings"
)

// Rule is one style rule or at-rule body flattened with its context: the
// enclosing preludes (at-rules and selectors), whitespace-normalized.
// A statement at-rule such as @import has Statement set and no declarations.
type Rule struct {
	Context   []string
	Decls     []Decl
	Statement string
}

// Decl is one declaration. Values keep any !important suffix.
type Decl struct {
	Property string
	Value    string
}

func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// stripComments removes /* */ comments outside strings.
func stripComments(css string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(css); {
		c := css[i]
		switch {
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(css) && css[j] != c {
				if css[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(css) {
				return "", fmt.Errorf("unterminated string")
			}
			b.WriteString(css[i : j+1])
			i = j + 1
		case c == '/' && i+1 < len(css) && css[i+1] == '*':
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				return "", fmt.Errorf("unterminated comment")
			}
			b.WriteByte(' ')
			i += end + 4
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

// ParseCSS flattens a stylesheet into rules. A nested rule is recorded
// before its parent; contexts differ, so the order is the same for every
// appearance. Backslash escapes outside strings are refused.
func ParseCSS(css string) ([]Rule, error) {
	text, err := stripComments(css)
	if err != nil {
		return nil, err
	}
	p := &parser{text: text}
	if err := p.block(nil); err != nil {
		return nil, err
	}
	return p.rules, nil
}

type parser struct {
	text  string
	i     int
	rules []Rule
}

func (p *parser) block(context []string) error {
	var decls []Decl
	var buf strings.Builder
	flush := func(s string) error {
		d, err := declarations(s)
		if err != nil {
			return err
		}
		decls = append(decls, d...)
		return nil
	}
	for p.i < len(p.text) {
		c := p.text[p.i]
		switch {
		case c == '"' || c == '\'':
			j := p.i + 1
			for j < len(p.text) && p.text[j] != c {
				if p.text[j] == '\\' {
					j++
				}
				j++
			}
			buf.WriteString(p.text[p.i : j+1])
			p.i = j + 1
		case c == '\\':
			return fmt.Errorf("escaped character in a stylesheet is not supported")
		case c == '{':
			head, prelude := splitLast(buf.String())
			if err := flush(head); err != nil {
				return err
			}
			buf.Reset()
			p.i++
			ctx := append(append([]string{}, context...), normalize(prelude))
			if normalize(prelude) == "" {
				return fmt.Errorf("block without a selector or at-rule")
			}
			if err := p.block(ctx); err != nil {
				return err
			}
		case c == '}':
			if context == nil {
				return fmt.Errorf("unbalanced closing brace")
			}
			if err := flush(buf.String()); err != nil {
				return err
			}
			p.i++
			if len(decls) > 0 {
				p.rules = append(p.rules, Rule{Context: context, Decls: decls})
			}
			return nil
		case c == ';' && strings.HasPrefix(strings.TrimSpace(lastSegment(buf.String())), "@"):
			// A statement at-rule (@import, @charset, @namespace).
			head, statement := splitLast(buf.String())
			if err := flush(head); err != nil {
				return err
			}
			buf.Reset()
			p.rules = append(p.rules, Rule{Context: append([]string{}, context...), Statement: normalize(statement)})
			p.i++
		default:
			buf.WriteByte(c)
			p.i++
		}
	}
	if context != nil {
		return fmt.Errorf("unterminated block")
	}
	if strings.TrimSpace(buf.String()) != "" {
		return fmt.Errorf("declarations outside any rule")
	}
	return nil
}

// splitLast splits at the last top-level semicolon: declarations before it,
// the prelude (or statement) after it.
func splitLast(s string) (string, string) {
	quote, depth := byte(0), 0
	last := -1
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ';' && depth == 0:
			last = i
		}
	}
	if last < 0 {
		return "", s
	}
	return s[:last], s[last+1:]
}

func lastSegment(s string) string {
	_, tail := splitLast(s)
	return tail
}

func declarations(s string) ([]Decl, error) {
	var out []Decl
	var part strings.Builder
	quote, depth := byte(0), 0
	emit := func() error {
		text := strings.TrimSpace(part.String())
		part.Reset()
		if text == "" {
			return nil
		}
		colon := strings.IndexByte(text, ':')
		if colon <= 0 {
			return fmt.Errorf("malformed declaration %q", text)
		}
		name := strings.TrimSpace(text[:colon])
		if !strings.HasPrefix(name, "--") {
			name = strings.ToLower(name)
		}
		out = append(out, Decl{Property: name, Value: normalize(text[colon+1:])})
		return nil
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ';' && depth == 0:
			if err := emit(); err != nil {
				return nil, err
			}
			continue
		}
		part.WriteByte(c)
	}
	if err := emit(); err != nil {
		return nil, err
	}
	return out, nil
}
