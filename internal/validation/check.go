// Package validation enforces policy on parser-derived manuscript semantics.
package validation

import (
	"fmt"
	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	conceptPattern = regexp.MustCompile(`^//\s*(requires|defines):\s*(.+)$`)
	proseIgnore    = regexp.MustCompile("\x60[^\x60]*\x60|https?://\\S+")
	emDash         = regexp.MustCompile(`\s--\s`)
)

type location struct{ anchor, source string }
type reference struct{ key, where string }
type Check struct {
	Root           workspace.Root
	Config         config.Config
	Policy         policy.Policy
	Diagnostics    []policy.Diagnostic
	IDs            map[string]string
	Dependencies   map[string]map[string]bool
	Optional       map[string]map[string]bool
	locations      map[string]location
	refs           []reference
	pending        []document.PlannedReference
	uses           []concepts.Event
	nextPosition   int
	exampleSources map[string]bool
	// includedTags records tagged regions selected by parsed includes;
	// includedWhole records sources included without a tag-only selection.
	includedTags  map[string]map[string]bool
	includedWhole map[string]bool
	// sections records anchors that name section nodes, for review scope.
	sections map[string]bool
	// Snapshots, when set, lets Manuscript reuse proven parse snapshots under
	// the cache's explicit policy. SnapshotUses records every lookup in order.
	Snapshots    *asciidoc.SnapshotCache
	SnapshotUses []asciidoc.SnapshotUse
}

func New(root workspace.Root, c config.Config, p policy.Policy) *Check {
	return &Check{Root: root, Config: c, Policy: p, IDs: map[string]string{}, Dependencies: map[string]map[string]bool{}, Optional: map[string]map[string]bool{}, locations: map[string]location{}, exampleSources: map[string]bool{}, includedTags: map[string]map[string]bool{}, includedWhole: map[string]bool{}, sections: map[string]bool{}}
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

func (c *Check) Affected(changed []string) ([]string, error) {
	paths := []string{}
	for _, name := range changed {
		p, err := c.Root.Resolve("", name)
		if err != nil {
			return nil, err
		}
		paths = append(paths, c.relative(p))
	}
	out := []string{}
	for _, row := range c.DependencyGraph().Affected(paths) {
		out = append(out, row.Entry)
	}
	return out, nil
}
func (c *Check) ReferenceCount() int { return len(c.refs) }

func (c *Check) recordPlannedReferences(d document.Document) {
	c.pending = append(c.pending, d.PendingReferences()...)
}

// CheckPlannedReferences preserves draft obligations and enforces them in
// release mode through the existing non-overridable cross-reference rule.
func (c *Check) CheckPlannedReferences(release bool) []document.PlannedReference {
	out := append([]document.PlannedReference{}, c.pending...)
	if release {
		for _, ref := range out {
			where := ref.Path
			if ref.Line != nil {
				where += fmt.Sprintf(":%d", *ref.Line)
			}
			c.add(where, "unresolved planned cross-reference "+ref.Target, "cross-reference")
		}
	}
	return out
}
