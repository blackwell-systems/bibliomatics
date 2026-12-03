// Package validation performs source checks for the documented AsciiDoc subset.
// Real Asciidoctor preprocessing is a separate verification authority.
package validation

import (
	"fmt"
	"github.com/blackwell-systems/technical-book-toolkit/internal/config"
	"github.com/blackwell-systems/technical-book-toolkit/internal/policy"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	idPattern      = regexp.MustCompile(`^\[#([\w.-]+)\]$|^\[\[([\w.-]+)(?:,[^\]]+)?\]\]$`)
	includePattern = regexp.MustCompile(`^include::([^\[]+)\[([^\]]*)\]$`)
	imagePattern   = regexp.MustCompile(`^image::([^\[]+)\[([^\]]*)\]$`)
	xrefPattern    = regexp.MustCompile(`<<([\w.-]+)(?:,[^>]+)?>>|\bxref:([\w.-]+)\[[^\]]*\]`)
	tagPattern     = regexp.MustCompile(`^\s*(?://|#)\s*(tag|end)::([\w.-]+)\[\]\s*$`)
	singleTag      = regexp.MustCompile(`(?:^|,)\s*tag=([\w.-]+)(?:,|$)`)
	multiTag       = regexp.MustCompile(`(?:^|,)\s*(?:tags|lines)=`)
	attributePath  = regexp.MustCompile(`^\{([\w-]+)\}(?:/|$)`)
	conceptPattern = regexp.MustCompile(`^//\s*(requires|defines):\s*(.+)$`)
	proseIgnore    = regexp.MustCompile("\x60[^\x60]*\x60|https?://\\S+")
	emDash         = regexp.MustCompile(`\s--\s`)
)

type location struct{ anchor, source string }
type reference struct{ key, where string }
type conceptUse struct {
	kind, key, where string
	position         int
}
type Check struct {
	Root           workspace.Root
	Config         config.Config
	Policy         policy.Policy
	Diagnostics    []policy.Diagnostic
	IDs            map[string]string
	Dependencies   map[string]map[string]bool
	locations      map[string]location
	refs           []reference
	order          []string
	uses           []conceptUse
	exampleSources map[string]bool
}

func New(root workspace.Root, c config.Config, p policy.Policy) *Check {
	return &Check{Root: root, Config: c, Policy: p, IDs: map[string]string{}, Dependencies: map[string]map[string]bool{}, locations: map[string]location{}, exampleSources: map[string]bool{}}
}
func (c *Check) add(where, message, rule string) {
	sev := c.Policy.Rules[rule]
	if sev == policy.Off {
		return
	}
	l := c.locations[where]
	c.Diagnostics = append(c.Diagnostics, policy.Diagnostic{Rule: rule, Severity: sev, Where: where, Message: message, Anchor: l.anchor, Source: l.source})
}
func (c *Check) integrity(where, message string) { c.add(where, message, "integrity") }
func (c *Check) record(owner, target string) {
	if c.Dependencies[owner] == nil {
		c.Dependencies[owner] = map[string]bool{}
	}
	c.Dependencies[owner][target] = true
}
func (c *Check) relative(p string) string { r, _ := c.Root.Relative(p); return r }
func (c *Check) resolve(base, target string) (string, error) {
	if m := attributePath.FindStringSubmatch(target); m != nil {
		v, ok := c.Config.Attributes[m[1]]
		if !ok {
			return "", fmt.Errorf("unknown path attribute: %s", m[1])
		}
		p, e := c.Root.Resolve("", v)
		if e != nil {
			return "", e
		}
		suffix := target[len(m[0]):]
		if suffix == "" {
			return p, nil
		}
		return c.Root.Resolve(p, suffix)
	}
	if strings.Contains(target, "{") || strings.Contains(target, "://") {
		return "", fmt.Errorf("unsupported include target: %s", target)
	}
	return c.Root.Resolve(base, target)
}
func lines(path string) ([]string, error) {
	if !workspace.Regular(path) {
		return nil, fmt.Errorf("missing or non-regular file: %s", path)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("invalid UTF-8: %s", path)
	}
	s := strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if s == "" {
		return []string{}, nil
	}
	return strings.Split(s, "\n"), nil
}
func expandTabs(s string) string {
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 4 - col%4
			b.WriteString(strings.Repeat(" ", n))
			col += n
		} else {
			b.WriteRune(r)
			col++
		}
	}
	return b.String()
}
func (c *Check) listing(path, attrs, where string) []string {
	src, e := lines(path)
	if e != nil {
		c.integrity(where, e.Error())
		return nil
	}
	if multiTag.MatchString(attrs) {
		c.add(where, "only single tag= includes supported by listing checker", "unsupported-syntax")
		return nil
	}
	wanted := singleTag.FindStringSubmatch(attrs)
	stack := []string{}
	seen := map[string]bool{}
	out := []string{}
	for _, s := range src {
		if m := tagPattern.FindStringSubmatch(s); m != nil {
			name := m[2]
			if m[1] == "tag" {
				if seen[name] {
					c.integrity(where, "duplicate tag "+name+" in "+c.relative(path))
				}
				seen[name] = true
				stack = append(stack, name)
			} else if len(stack) == 0 || stack[len(stack)-1] != name {
				c.integrity(where, "unbalanced end tag "+name)
			} else {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		use := wanted == nil
		if wanted != nil {
			for _, v := range stack {
				if v == wanted[1] {
					use = true
				}
			}
		}
		if use {
			out = append(out, s)
		}
	}
	if len(stack) > 0 {
		c.integrity(where, "unclosed tags: "+strings.Join(stack, ", "))
	}
	if wanted != nil && !seen[wanted[1]] {
		c.integrity(where, "missing tag "+wanted[1])
	}
	if strings.Contains(attrs, "indent=0") {
		min := -1
		for i, s := range out {
			out[i] = expandTabs(s)
			if strings.TrimSpace(s) != "" {
				n := len(out[i]) - len(strings.TrimLeft(out[i], " "))
				if min < 0 || n < min {
					min = n
				}
			}
		}
		if min > 0 {
			for i, s := range out {
				if len(s) >= min {
					out[i] = s[min:]
				} else {
					out[i] = ""
				}
			}
		}
	}
	return out
}
func (c *Check) finishListing(body []string, where, role string) {
	for len(body) > 0 && strings.TrimSpace(body[0]) == "" {
		body = body[1:]
	}
	for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
		body = body[:len(body)-1]
	}
	if len(body) > c.Config.Listing.Lines {
		c.add(where, fmt.Sprintf("listing has %d lines (limit %d)", len(body), c.Config.Listing.Lines), "listing-size")
	}
	if !strings.Contains(role, "role=wrap") {
		for _, s := range body {
			if utf8.RuneCountInString(expandTabs(s)) > c.Config.Listing.Columns {
				c.add(where, fmt.Sprintf("listing exceeds %d columns", c.Config.Listing.Columns), "listing-size")
				break
			}
		}
	}
}
func forbiddenPattern(term string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(term) + `\b`)
}

func (c *Check) scan(path, owner string, stack map[string]bool) {
	rel := c.relative(path)
	if stack[path] {
		c.integrity(rel, "cyclic manuscript include")
		return
	}
	stack[path] = true
	defer delete(stack, path)
	c.record(owner, rel)
	src, e := lines(path)
	if e != nil {
		c.integrity(rel, e.Error())
		return
	}
	if filepath.Ext(path) != ".adoc" {
		return
	}
	block, start, role, anchor := "", "", "", ""
	var body []string
	for i, raw := range src {
		s := strings.TrimSpace(raw)
		where := fmt.Sprintf("%s:%d", rel, i+1)
		c.locations[where] = location{anchor, s}
		if block == "////" {
			if s == block {
				block = ""
			}
			continue
		}
		if block != "" {
			if s == block {
				c.finishListing(body, start, role)
				block = ""
				role = ""
				continue
			}
			if m := includePattern.FindStringSubmatch(s); m != nil {
				target, e := c.resolve(filepath.Dir(path), m[1])
				if e != nil {
					c.integrity(where, e.Error())
					continue
				}
				r := c.relative(target)
				c.record(owner, r)
				c.exampleSources[r] = true
				body = append(body, c.listing(target, m[2], where)...)
			} else {
				body = append(body, raw)
			}
			continue
		}
		switch s {
		case "----", "....", "////":
			block, start, body = s, where, nil
			continue
		}
		if strings.HasPrefix(s, "//") {
			if m := conceptPattern.FindStringSubmatch(s); m != nil {
				for _, v := range strings.Split(m[2], ",") {
					c.uses = append(c.uses, conceptUse{m[1], strings.TrimSpace(v), where, len(c.order)})
				}
			}
			continue
		}
		if m := idPattern.FindStringSubmatch(s); m != nil {
			key := m[1]
			if key == "" {
				key = m[2]
			}
			anchor = key
			if first, ok := c.IDs[key]; ok {
				c.add(where, "duplicate ID "+key+"; first at "+first, "cross-reference")
			} else {
				c.IDs[key] = where
			}
			c.order = append(c.order, key)
			continue
		}
		if m := includePattern.FindStringSubmatch(s); m != nil {
			target, e := c.resolve(filepath.Dir(path), m[1])
			if e != nil {
				c.integrity(where, e.Error())
			} else {
				c.scan(target, owner, stack)
			}
			continue
		}
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			role = s
			continue
		}
		if strings.HasPrefix(s, ":") || strings.HasPrefix(s, "=") {
			continue
		}
		if strings.HasPrefix(s, "image::") {
			m := imagePattern.FindStringSubmatch(s)
			if m == nil || strings.TrimSpace(strings.Split(m[2], ",")[0]) == "" {
				c.add(where, "figure needs descriptive alt text", "alt-text")
			}
			if m != nil {
				target, e := c.resolve(filepath.Dir(path), m[1])
				if e != nil {
					c.integrity(where, e.Error())
				} else {
					c.record(owner, c.relative(target))
					if !workspace.Regular(target) {
						c.integrity(where, "missing image "+m[1])
					}
				}
			}
			continue
		}
		if s != "" {
			role = ""
		}
		for _, m := range xrefPattern.FindAllStringSubmatch(s, -1) {
			key := m[1]
			if key == "" {
				key = m[2]
			}
			c.refs = append(c.refs, reference{key, where})
		}
		prose := proseIgnore.ReplaceAllString(s, "")
		if c.Config.Prose.NoEmDash && (strings.Contains(prose, "—") || emDash.MatchString(prose)) {
			c.add(where, "em dash in prose", "prose")
		}
		for _, term := range c.Config.Prose.Forbidden {
			if forbiddenPattern(term).MatchString(prose) {
				c.add(where, "forbidden prose term: "+term, "prose")
			}
		}
	}
	if block != "" {
		c.integrity(start, "unclosed block "+block)
	}
}
func (c *Check) Manuscript() {
	if len(c.Config.Entries) == 0 {
		c.integrity("config", "at least one manuscript entry is required")
	}
	for _, name := range c.Config.Entries {
		p, e := c.Root.Resolve("", name)
		if e != nil {
			c.integrity(name, e.Error())
			continue
		}
		c.scan(p, name, map[string]bool{})
	}
	for _, ref := range c.refs {
		if _, ok := c.IDs[ref.key]; !ok {
			c.add(ref.where, "unresolved cross-reference "+ref.key, "cross-reference")
		}
	}
}
func (c *Check) Affected(changed []string) ([]string, error) {
	out := []string{}
	all := false
	paths := map[string]bool{}
	for _, name := range changed {
		p, e := c.Root.Resolve("", name)
		if e != nil {
			return nil, e
		}
		rel := c.relative(p)
		paths[rel] = true
		for _, g := range c.Config.GlobalDependencies {
			if rel == g {
				all = true
			}
		}
		for _, g := range c.Config.GlobalPrefixes {
			if strings.HasPrefix(rel, g) {
				all = true
			}
		}
	}
	for entry, deps := range c.Dependencies {
		hit := all
		for p := range paths {
			if deps[p] {
				hit = true
			}
		}
		if hit {
			out = append(out, entry)
		}
	}
	sort.Strings(out)
	return out, nil
}
func (c *Check) ReferenceCount() int { return len(c.refs) }
