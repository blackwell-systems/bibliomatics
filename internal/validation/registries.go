package validation

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/blackwell-systems/technical-book-toolkit/internal/execution"
	"github.com/blackwell-systems/technical-book-toolkit/internal/policy"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
	"os"
	"path/filepath"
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

type concept struct {
	DefinedAt string   `json:"defined_at"`
	Requires  []string `json:"requires"`
}

func (c *Check) Concepts(release bool) {
	if c.Policy.Rules["concepts"] == policy.Off {
		return
	}
	concepts := map[string]concept{}
	if e := readRegistry(c, c.Config.Concepts, &concepts); e != nil || concepts == nil {
		c.integrity("concepts", fmt.Sprintf("invalid concept registry: %v", e))
		return
	}
	keys := []string{}
	for k := range concepts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	seen, visiting := map[string]bool{}, map[string]bool{}
	var visit func(string)
	visit = func(k string) {
		if visiting[k] {
			c.add("concepts", "prerequisite cycle involving "+k, "concepts")
			return
		}
		if seen[k] {
			return
		}
		item, ok := concepts[k]
		if !ok {
			c.add("concepts", "unknown prerequisite "+k, "concepts")
			return
		}
		visiting[k] = true
		if _, ok := c.IDs[item.DefinedAt]; !ok {
			c.add(k, "definition anchor does not exist: "+item.DefinedAt, "concepts")
		}
		for _, d := range item.Requires {
			visit(d)
		}
		delete(visiting, k)
		seen[k] = true
	}
	for _, k := range keys {
		visit(k)
	}
	declared := map[string]int{}
	for _, u := range c.uses {
		item, ok := concepts[u.key]
		if !ok {
			c.add(u.where, "unknown concept "+u.key, "concepts")
			continue
		}
		if u.kind == "defines" {
			if _, ok := declared[u.key]; ok {
				c.add(u.where, "duplicate concept definition "+u.key, "concepts")
			}
			declared[u.key] = u.position
			if u.position == 0 || c.order[u.position-1] != item.DefinedAt {
				c.add(u.where, "definition marker must follow anchor "+item.DefinedAt, "concepts")
			}
		}
	}
	for _, u := range c.uses {
		if u.kind != "requires" {
			continue
		}
		if _, ok := concepts[u.key]; !ok {
			continue
		}
		p, ok := declared[u.key]
		if !ok {
			c.add(u.where, "missing explicit definition marker for "+u.key, "concepts")
		} else if p > u.position {
			c.add(u.where, "declared prerequisite appears later: "+u.key, "concepts")
		}
	}
	for _, k := range keys {
		p, ok := declared[k]
		if !ok {
			if release {
				c.add(k, "missing definition marker", "concepts")
			}
			continue
		}
		for _, d := range concepts[k].Requires {
			q, ok := declared[d]
			if !ok || q >= p {
				c.add(k, "prerequisite not defined earlier: "+d, "concepts")
			}
		}
	}
}

type editorial struct {
	ID              string `json:"id"`
	Section         string `json:"section"`
	Claim           string `json:"claim"`
	Evidence        string `json:"evidence"`
	Status          string `json:"status"`
	VerifiedAgainst string `json:"verified_against"`
	Description     string `json:"description"`
	Severity        string `json:"severity"`
	Resolution      string `json:"resolution"`
}

func (c *Check) Editorial(release bool) {
	for _, reg := range []struct{ kind, path string }{{"claims", c.Config.Claims}, {"findings", c.Config.Findings}} {
		if c.Policy.Rules[reg.kind] == policy.Off {
			continue
		}
		rows := []editorial{}
		if e := readRegistry(c, reg.path, &rows); e != nil || rows == nil {
			c.integrity(reg.kind, fmt.Sprintf("invalid registry: %v", e))
			continue
		}
		seen := map[string]bool{}
		for _, v := range rows {
			if v.ID == "" || seen[v.ID] {
				c.integrity(reg.kind, "missing or duplicate ID "+v.ID)
			}
			seen[v.ID] = true
			if _, ok := c.IDs[v.Section]; !ok {
				c.integrity(v.ID, "unknown section anchor")
			}
			if reg.kind == "claims" {
				if v.Claim == "" || v.Evidence == "" || v.Status == "" {
					c.integrity(v.ID, "claim, evidence and status required")
				}
				if v.Status != "pending" && v.Status != "verified" {
					c.integrity(v.ID, "invalid claim status")
				}
				if v.Status == "verified" && v.VerifiedAgainst == "" {
					c.integrity(v.ID, "verified claim needs version or evidence revision")
				}
				if release && v.Status != "verified" {
					c.add(v.ID, "claim awaits verification", "claims")
				}
			} else {
				if v.Description == "" || v.Severity == "" || v.Status == "" {
					c.integrity(v.ID, "description, severity and status required")
				}
				if v.Severity != "must-fix" && v.Severity != "should-fix" && v.Severity != "note" {
					c.integrity(v.ID, "invalid finding severity")
				}
				if v.Status != "open" && v.Status != "resolved" && v.Status != "accepted" {
					c.integrity(v.ID, "invalid finding status")
				}
				if (v.Status == "resolved" || v.Status == "accepted") && v.Resolution == "" {
					c.integrity(v.ID, "closed finding needs resolution")
				}
				if release && v.Severity != "note" && v.Status == "open" {
					c.add(v.ID, "unresolved review finding", "findings")
				}
			}
		}
	}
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
