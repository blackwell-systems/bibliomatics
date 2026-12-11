package validation

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// ClaimBindingVersion names how a claim binding is computed.
const ClaimBindingVersion = "claim-binding-v1"

// ClaimBinding records what a verified claim was verified against: its
// section's content fingerprint and one digest over every file the claim
// depends on (the section's dependencies and the packages of linked tests).
// It is the author's statement, not authenticated review.
type ClaimBinding struct {
	Version      string `json:"version"`
	Revision     string `json:"revision,omitempty"`
	Section      string `json:"section"`
	Dependencies string `json:"dependencies"`
}

// Claim freshness states.
const (
	ClaimPending = "pending"
	ClaimUnbound = "unbound"
	ClaimFresh   = "fresh"
	ClaimStale   = "stale"
	ClaimUnknown = "unknown"
	ClaimMissing = "missing"
)

// testName matches Go test, benchmark, fuzz and example function names.
var testName = regexp.MustCompile(`^(Test|Benchmark|Fuzz|Example)(|[A-Z0-9_][A-Za-z0-9_]*)$`)

// ParseTestLink splits "dir:TestName" or "dir:TestName/subtest" into a
// root-relative package directory and the top-level test function name.
func ParseTestLink(link string) (string, string, error) {
	i := strings.LastIndexByte(link, ':')
	if i <= 0 || i == len(link)-1 {
		return "", "", fmt.Errorf("test link must be dir:TestName")
	}
	dir, name := link[:i], link[i+1:]
	if strings.HasPrefix(dir, "/") || strings.Contains(dir, "\\") || path.Clean(dir) != dir || dir == ".." || strings.HasPrefix(dir, "../") {
		return "", "", fmt.Errorf("test link directory must be root-relative")
	}
	top := strings.SplitN(name, "/", 2)[0]
	if !testName.MatchString(top) {
		return "", "", fmt.Errorf("invalid test name: must be a Go Test, Benchmark, Fuzz or Example function")
	}
	return dir, top, nil
}

// ResolveTestLink reports whether a Go test function exists in the link's
// package directory. Only Go tests are supported.
func ResolveTestLink(link string, fs FileSystem) error {
	dir, name, err := ParseTestLink(link)
	if err != nil {
		return err
	}
	files := fs.List(dir)
	pattern := regexp.MustCompile(`(?m)^func\s+` + regexp.QuoteMeta(name) + `\s*\(`)
	tests := 0
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			continue
		}
		tests++
		if b, ok := fs.Read(f); ok && pattern.Match(b) {
			return nil
		}
	}
	if tests == 0 {
		return fmt.Errorf("no Go test files in %s", dir)
	}
	return fmt.Errorf("test %s not found in %s", name, dir)
}

// claimSection resolves a claim's anchor to its nearest enclosing anchored
// section.
func claimSection(d document.Document, x document.SectionIndex, anchor string) (string, bool) {
	s, state := x.SectionOfAnchor(anchor)
	if state != document.AnchorResolved || d.Nodes[s].ID == "" {
		return "", false
	}
	return d.Nodes[s].ID, true
}

// ClaimDependencies lists every file a claim depends on: its section's
// dependencies and every file in the package of each linked test.
func ClaimDependencies(section string, tests []string, inputs SectionInputs, fs FileSystem) ([]string, error) {
	for _, u := range inputs.Unresolved {
		if u.Anchor == section {
			return nil, fmt.Errorf("section %s depends on %s, which cannot be resolved (%s)", section, u.File, u.Reason)
		}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, d := range inputs.Dependencies[section] {
		if !seen[d.Path] {
			seen[d.Path] = true
			out = append(out, d.Path)
		}
	}
	for _, link := range tests {
		dir, _, err := ParseTestLink(link)
		if err != nil {
			return nil, err
		}
		for _, f := range visible(fs.List(dir), dir) {
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// dependencyDigest hashes "path NUL sha256 LF" lines in path order. Every
// file must be readable; an unreadable one is an error, never skipped.
func dependencyDigest(files []string, digest func(string) (string, bool)) (string, error) {
	h := sha256.New()
	for _, f := range files {
		sum, ok := "", false
		if digest != nil {
			sum, ok = digest(f)
		}
		if !ok {
			return "", fmt.Errorf("dependency not readable: %s", f)
		}
		fmt.Fprintf(h, "%s\x00%s\n", f, sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// BindClaim computes a claim's binding at the snapshot's content. It
// refuses when any dependency or linked test cannot be resolved or read.
func BindClaim(d document.Document, claim EditorialEntry, inputs SectionInputs, fs FileSystem, revision string) (ClaimBinding, error) {
	x := d.NewSectionIndex()
	section, ok := claimSection(d, x, claim.Section)
	if !ok {
		return ClaimBinding{}, fmt.Errorf("claim %s: %s is not inside an anchored section", claim.ID, claim.Section)
	}
	digest := ""
	for _, c := range d.SectionContents() {
		if c.Anchor == section {
			digest = c.Digest
		}
	}
	for _, link := range claim.Tests {
		if err := ResolveTestLink(link, fs); err != nil {
			return ClaimBinding{}, fmt.Errorf("claim %s: %v", claim.ID, err)
		}
	}
	files, err := ClaimDependencies(section, claim.Tests, inputs, fs)
	if err != nil {
		return ClaimBinding{}, fmt.Errorf("claim %s: %v", claim.ID, err)
	}
	deps, err := dependencyDigest(files, inputs.Digest)
	if err != nil {
		return ClaimBinding{}, fmt.Errorf("claim %s: %v", claim.ID, err)
	}
	return ClaimBinding{Version: ClaimBindingVersion, Revision: revision, Section: digest, Dependencies: deps}, nil
}

type TestLinkStatus struct {
	Link   string `json:"link"`
	Found  bool   `json:"found"`
	Reason string `json:"reason,omitempty"`
}

type ClaimStatus struct {
	ID       string           `json:"id"`
	Section  string           `json:"section"`
	Status   string           `json:"status"`
	State    string           `json:"state"`
	Reason   string           `json:"reason,omitempty"`
	Revision string           `json:"revision,omitempty"`
	Tests    []TestLinkStatus `json:"tests,omitempty"`
}

// ClaimReport projects claim bindings onto a snapshot. It records facts
// only; it never changes a claim's status.
type ClaimReport struct {
	SchemaVersion       int            `json:"schema_version"`
	DocumentFingerprint string         `json:"document_fingerprint,omitempty"`
	BindingVersion      string         `json:"binding_version"`
	Claims              []ClaimStatus  `json:"claims"`
	Counts              map[string]int `json:"counts"`
	MissingTests        int            `json:"missing_tests"`
	Limits              string         `json:"limits"`
}

const claimLimits = "Bindings are the author's statement that the bound content is what was verified; they are not authenticated review. A claim is bound to its whole section, so any edit in that section makes its claims stale. Test links are checked for existence only (Go tests); they are not run here. No binding promotes or approves a claim."

// ClaimFreshness reports each claim as pending, unbound, fresh, stale,
// unknown (a dependency cannot be resolved or read now) or missing (its
// section no longer exists), and whether its linked tests still exist.
func ClaimFreshness(d document.Document, claims []EditorialEntry, inputs SectionInputs, fs FileSystem) ClaimReport {
	r := ClaimReport{SchemaVersion: 1, BindingVersion: ClaimBindingVersion, Claims: []ClaimStatus{}, Counts: map[string]int{}, Limits: claimLimits}
	x := d.NewSectionIndex()
	digests := map[string]string{}
	for _, c := range d.SectionContents() {
		digests[c.Anchor] = c.Digest
	}
	for _, c := range claims {
		st := ClaimStatus{ID: c.ID, Section: c.Section, Status: c.Status}
		for _, link := range c.Tests {
			t := TestLinkStatus{Link: link, Found: true}
			if err := ResolveTestLink(link, fs); err != nil {
				t.Found, t.Reason = false, err.Error()
				r.MissingTests++
			}
			st.Tests = append(st.Tests, t)
		}
		section, ok := claimSection(d, x, c.Section)
		switch {
		case c.Status != "verified":
			st.State = ClaimPending
		case c.VerifiedBinding == nil:
			st.State = ClaimUnbound
		case !ok:
			st.State, st.Reason = ClaimMissing, "section no longer exists"
		case c.VerifiedBinding.Version != ClaimBindingVersion:
			st.State, st.Reason = ClaimUnknown, "bound with a different binding version"
		case c.VerifiedBinding.Section != digests[section]:
			st.State, st.Reason = ClaimStale, "section content changed since verification"
		default:
			st.Revision = c.VerifiedBinding.Revision
			files, err := ClaimDependencies(section, c.Tests, inputs, fs)
			var deps string
			if err == nil {
				deps, err = dependencyDigest(files, inputs.Digest)
			}
			switch {
			case err != nil:
				st.State, st.Reason = ClaimUnknown, err.Error()
			case deps != c.VerifiedBinding.Dependencies:
				st.State, st.Reason = ClaimStale, "a dependency changed since verification"
			default:
				st.State = ClaimFresh
			}
		}
		if c.VerifiedBinding != nil {
			st.Revision = c.VerifiedBinding.Revision
		}
		r.Counts[st.State]++
		r.Claims = append(r.Claims, st)
	}
	return r
}
