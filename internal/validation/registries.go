package validation

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/execution"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

func readRegistry[T any](c *Check, name string, dst *T) error {
	if name == "" {
		return nil
	}
	p, e := c.Root.Resolve("", name)
	if e != nil {
		return e
	}
	if !workspace.Regular(p) {
		return fmt.Errorf("missing or non-regular registry: %s", name)
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, dst)
}

func (c *Check) Concepts(release bool) {
	if c.Policy.Rules["concepts"] == policy.Off {
		return
	}
	registry := map[string]concepts.Concept{}
	if e := readRegistry(c, c.Config.Concepts, &registry); e != nil || registry == nil {
		c.integrity("concepts", fmt.Sprintf("invalid concept registry: %v", e))
		return
	}
	report := concepts.Analyze(registry, c.IDs, c.uses, release)
	for _, finding := range report.Findings {
		c.add(finding.Where, finding.Message, "concepts")
	}
}

// EditorialEntry is a recorded registry entry, not authenticated review.
type EditorialEntry struct {
	ID              string `json:"id"`
	Section         string `json:"section"`
	Claim           string `json:"claim"`
	Evidence        string `json:"evidence"`
	Status          string `json:"status"`
	VerifiedAgainst string `json:"verified_against"`
	Description     string `json:"description"`
	Severity        string `json:"severity"`
	Resolution      string `json:"resolution"`
	// VerifiedBinding records the content a claim was verified against, so
	// later edits elsewhere never require re-establishing it.
	VerifiedBinding *ClaimBinding `json:"verified_binding,omitempty"`
	// Tests links a claim to tests that assert it, as "dir:TestName".
	Tests []string `json:"tests,omitempty"`
}

type EditorialRegistry struct {
	Kind  string           `json:"kind"`
	State string           `json:"state"`
	Rows  []EditorialEntry `json:"rows"`
}

type EditorialReport struct {
	SchemaVersion int                 `json:"schema_version"`
	Registries    []EditorialRegistry `json:"registries"`
}

// EditorialIssue is one integrity problem in a claims or findings registry.
type EditorialIssue struct {
	Row     int
	Where   string
	Message string
}

// EditorialIssues applies the integrity rules for one claims or findings
// registry, in row order (each issue names its row index): duplicate or missing IDs, unknown section anchors,
// required fields, statuses and the evidence needed to record a verified
// claim or close a finding. It never applies release rules, so pending claims
// and open findings are not issues. check and the Docker-free document
// command share it, so both report the same messages.
func EditorialIssues(kind string, rows []EditorialEntry, knownAnchor func(string) bool) []EditorialIssue {
	issues := []EditorialIssue{}
	seen := map[string]bool{}
	for i, v := range rows {
		add := func(where, message string) { issues = append(issues, EditorialIssue{i, where, message}) }
		if v.ID == "" || seen[v.ID] {
			add(kind, "missing or duplicate ID "+v.ID)
		}
		seen[v.ID] = true
		if !knownAnchor(v.Section) {
			add(v.ID, "unknown section anchor")
		}
		if kind == "claims" {
			if v.Claim == "" || v.Evidence == "" || v.Status == "" {
				add(v.ID, "claim, evidence and status required")
			}
			if v.Status != "pending" && v.Status != "verified" {
				add(v.ID, "invalid claim status")
			}
			if v.Status == "verified" && v.VerifiedAgainst == "" {
				add(v.ID, "verified claim needs version or evidence revision")
			}
			if b := v.VerifiedBinding; b != nil {
				switch {
				case v.Status != "verified":
					add(v.ID, "content binding on a claim that is not verified")
				case b.Version != ClaimBindingVersion || !sha256Hex.MatchString(b.Section) || !sha256Hex.MatchString(b.Dependencies) || (b.Revision != "" && !revisionLabel.MatchString(b.Revision)):
					add(v.ID, "invalid content binding")
				}
			}
			links := map[string]bool{}
			for _, link := range v.Tests {
				if _, _, err := ParseTestLink(link); err != nil || links[link] {
					add(v.ID, "invalid or repeated test link "+link)
				}
				links[link] = true
			}
			continue
		}
		if v.Description == "" || v.Severity == "" || v.Status == "" {
			add(v.ID, "description, severity and status required")
		}
		if v.Severity != "must-fix" && v.Severity != "should-fix" && v.Severity != "note" {
			add(v.ID, "invalid finding severity")
		}
		if v.Status != "open" && v.Status != "resolved" && v.Status != "accepted" {
			add(v.ID, "invalid finding status")
		}
		if (v.Status == "resolved" || v.Status == "accepted") && v.Resolution == "" {
			add(v.ID, "closed finding needs resolution")
		}
	}
	return issues
}

// Editorial preserves the existing validation path and returns the actual
// registry rows observed during that check. Recorded is not an approval.
func (c *Check) Editorial(release bool) EditorialReport {
	report := EditorialReport{SchemaVersion: 1, Registries: []EditorialRegistry{}}
	for _, reg := range []struct{ kind, path string }{{"claims", c.Config.Claims}, {"findings", c.Config.Findings}} {
		if c.Policy.Rules[reg.kind] == policy.Off {
			report.Registries = append(report.Registries, EditorialRegistry{Kind: reg.kind, State: "policy-off", Rows: []EditorialEntry{}})
			continue
		}
		rows := []EditorialEntry{}
		if e := readRegistry(c, reg.path, &rows); e != nil || rows == nil {
			c.integrity(reg.kind, fmt.Sprintf("invalid registry: %v", e))
			report.Registries = append(report.Registries, EditorialRegistry{Kind: reg.kind, State: "unavailable", Rows: []EditorialEntry{}})
			continue
		}
		state := "recorded"
		if reg.path == "" {
			state = "not-configured"
		}
		report.Registries = append(report.Registries, EditorialRegistry{Kind: reg.kind, State: state, Rows: rows})
		// Integrity issues and release rules interleave per row, as recorded
		// diagnostics have always been ordered.
		issues := EditorialIssues(reg.kind, rows, func(anchor string) bool { _, ok := c.IDs[anchor]; return ok })
		for i, v := range rows {
			for len(issues) > 0 && issues[0].Row == i {
				c.integrity(issues[0].Where, issues[0].Message)
				issues = issues[1:]
			}
			// Linked tests must still exist (#41). Reported under the claims
			// rule; linking never changes a claim's status.
			if reg.kind == "claims" {
				for _, link := range v.Tests {
					if _, _, err := ParseTestLink(link); err != nil {
						continue
					}
					if err := ResolveTestLink(link, RootFS{Root: c.Root}); err != nil {
						c.add(v.ID, "linked test not found: "+link+" ("+err.Error()+")", "claims")
					}
				}
			}
			if release && reg.kind == "claims" && v.Status != "verified" {
				c.add(v.ID, "claim awaits verification", "claims")
			}
			if release && reg.kind == "findings" && v.Severity != "note" && v.Status == "open" {
				c.add(v.ID, "unresolved review finding", "findings")
			}
		}
	}
	return report
}
func (c *Check) Examples(ctx context.Context, run, release bool) {
	registry, e := execution.NewRegistry(c.Config.Languages)
	if e != nil {
		c.integrity("languages", e.Error())
		return
	}
	rows := []execution.Example{}
	if e = readRegistry(c, c.Config.Examples, &rows); e != nil || rows == nil {
		c.integrity("examples", fmt.Sprintf("invalid example registry: %v", e))
		return
	}
	ids, sources := map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		if row.ID == "" || ids[row.ID] {
			c.integrity("examples", "missing or duplicate ID "+row.ID)
			continue
		}
		ids[row.ID] = true
		valid := true
		if row.Sources == nil {
			c.integrity(row.ID, "sources array required")
			valid = false
		}
		for _, name := range row.Sources {
			p, e := c.Root.Resolve("", name)
			if e != nil {
				c.integrity(row.ID, e.Error())
				valid = false
				continue
			}
			if !workspace.Regular(p) {
				c.integrity(row.ID, "missing source "+name)
				valid = false
			}
			sources[c.relative(p)] = true
		}
		cwdName := row.CWD
		if cwdName == "" {
			cwdName = "."
		}
		cwd, e := c.Root.Resolve("", cwdName)
		if e != nil {
			c.integrity(row.ID, e.Error())
			continue
		}
		info, e := os.Stat(cwd)
		if e != nil || !info.IsDir() {
			c.integrity(row.ID, "missing example working directory")
			continue
		}
		lang, cmd, e := registry.Resolve(row)
		if e != nil {
			c.integrity(row.ID, e.Error())
			continue
		}
		timeout := row.Timeout
		if timeout == 0 {
			timeout = 60
		}
		if timeout < 1 || timeout > 600 {
			c.integrity(row.ID, "timeout must be 1–600 seconds")
			continue
		}
		var golden []byte
		if row.Stdout != "" {
			p, e := c.Root.Resolve("", row.Stdout)
			if e != nil {
				c.integrity(row.ID, e.Error())
				continue
			}
			if !workspace.Regular(p) {
				c.integrity(row.ID, "missing golden output")
				continue
			}
			golden, e = os.ReadFile(p)
			if e != nil {
				c.integrity(row.ID, e.Error())
				continue
			}
		}
		if !run || !valid {
			continue
		}
		if e = lang.VerifyRuntime(ctx, cwd); e != nil {
			c.add(row.ID, e.Error(), "example-execution")
			continue
		}
		result, e := execution.Run(ctx, cwd, cmd, time.Duration(timeout)*time.Second)
		if e != nil {
			c.add(row.ID, e.Error(), "example-execution")
			continue
		}
		if result.Exit != row.Exit {
			msg := string(result.Stderr)
			if len(msg) > 500 {
				msg = msg[:500]
			}
			c.add(row.ID, fmt.Sprintf("unexpected exit %d: %s", result.Exit, msg), "example-execution")
		}
		if row.Stdout != "" && !execution.EqualOutput(result.Stdout, golden) {
			c.add(row.ID, "stdout differs from golden", "example-execution")
		}
	}
	if c.Config.Listing.Scope == "tagged" {
		c.taggedListings(sources)
	}
	names := []string{}
	for name := range c.exampleSources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if sources[name] {
			continue
		}
		for _, ext := range c.Config.ExampleSourceSuffixes {
			if filepath.Ext(name) == ext {
				c.add(name, "included source is absent from example manifest", "example-manifest")
				break
			}
		}
	}
	if release && !run {
		c.add("examples", "release checks require example execution", "example-execution")
	}
}

var tagDirective = regexp.MustCompile(`\b(tag|end)::([A-Za-z0-9_.-]+)\[\]`)

// taggedListings applies the listing-size rule to every tagged region in the
// example registry sources that no parsed entry already includes. Directive
// lines are excluded, as Asciidoctor excludes them from included regions.
func (c *Check) taggedListings(sources map[string]bool) {
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if c.includedWhole[name] {
			continue
		}
		p, err := c.Root.Resolve("", name)
		if err != nil {
			continue
		}
		src, err := lines(p)
		if err != nil {
			c.integrity(name, err.Error())
			continue
		}
		type region struct {
			start int
			body  []string
		}
		open := map[string]*region{}
		order := []string{}
		for i, line := range src {
			if m := tagDirective.FindStringSubmatch(line); m != nil {
				switch m[1] {
				case "tag":
					if open[m[2]] == nil {
						open[m[2]] = &region{start: i + 1}
						order = append(order, m[2])
					}
				case "end":
					if r := open[m[2]]; r != nil {
						delete(open, m[2])
						if !c.includedTags[name][m[2]] {
							c.finishListing(r.body, fmt.Sprintf("%s:%d (tag %s, not yet included)", name, r.start+1, m[2]), "")
						}
					}
				}
				continue
			}
			for _, tag := range order {
				if r := open[tag]; r != nil {
					r.body = append(r.body, line)
				}
			}
		}
	}
}
