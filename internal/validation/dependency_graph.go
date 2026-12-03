package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

// DependencyGraph records the actual configured-entry dependency relation
// observed during manuscript checking. It is not a full renderer graph.
type DependencyGraph struct {
	SchemaVersion      int                 `json:"schema_version"`
	Entries            []EntryDependencies `json:"entries"`
	GlobalDependencies []string            `json:"global_dependencies"`
	GlobalPrefixes     []string            `json:"global_prefixes"`
}

type EntryDependencies struct {
	Entry           string   `json:"entry"`
	Required        []string `json:"required"`
	MissingOptional []string `json:"missing_optional"`
}

type AffectedEntry struct {
	Entry string `json:"entry"`
}

// DependencyGraph records the same relation used by check --changed.
func (c *Check) DependencyGraph() DependencyGraph {
	r := DependencyGraph{
		SchemaVersion:      1,
		Entries:            []EntryDependencies{},
		GlobalDependencies: append([]string{}, c.Config.GlobalDependencies...),
		GlobalPrefixes:     append([]string{}, c.Config.GlobalPrefixes...),
	}
	for entry, deps := range c.Dependencies {
		row := EntryDependencies{Entry: entry, Required: []string{}, MissingOptional: []string{}}
		for name, present := range deps {
			if !present {
				continue
			}
			if c.Optional[entry][name] {
				row.MissingOptional = append(row.MissingOptional, name)
			} else {
				row.Required = append(row.Required, name)
			}
		}
		sort.Strings(row.Required)
		sort.Strings(row.MissingOptional)
		r.Entries = append(r.Entries, row)
	}
	sort.Slice(r.Entries, func(i, j int) bool { return r.Entries[i].Entry < r.Entries[j].Entry })
	return r
}

// Affected operates on labels only; callers that accept filesystem paths must
// resolve them before calling it. Global prefixes preserve the original
// literal prefix matching semantics of check --changed.
func (g DependencyGraph) Affected(changed []string) []AffectedEntry {
	paths := map[string]bool{}
	all := false
	for _, name := range changed {
		paths[name] = true
		for _, global := range g.GlobalDependencies {
			if name == global {
				all = true
			}
		}
		for _, prefix := range g.GlobalPrefixes {
			if strings.HasPrefix(name, prefix) {
				all = true
			}
		}
	}
	rows := []AffectedEntry{}
	for _, entry := range g.Entries {
		hit := all
		for _, name := range entry.Required {
			hit = hit || paths[name]
		}
		for _, name := range entry.MissingOptional {
			hit = hit || paths[name]
		}
		if hit {
			rows = append(rows, AffectedEntry{Entry: entry.Entry})
		}
	}
	return rows
}

func ValidDependencyLabel(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 4096 &&
		!path.IsAbs(name) && path.Clean(name) == name && !strings.HasPrefix(name, "../") && !strings.ContainsAny(name, "\\:\x00")
}

// DecodeDependencyGraph validates sealed graph data before inspection.
func DecodeDependencyGraph(data []byte) (DependencyGraph, error) {
	var r DependencyGraph
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("trailing dependency graph JSON")
	}
	if r.SchemaVersion != 1 || r.Entries == nil || len(r.Entries) > 256 || r.GlobalDependencies == nil || r.GlobalPrefixes == nil || len(r.GlobalDependencies)+len(r.GlobalPrefixes) > 10000 {
		return r, fmt.Errorf("invalid dependency graph")
	}
	for _, name := range append(append([]string{}, r.GlobalDependencies...), r.GlobalPrefixes...) {
		if len(name) > 4096 || strings.ContainsRune(name, 0) {
			return r, fmt.Errorf("invalid global dependency pattern")
		}
	}
	links := 0
	previous := ""
	for _, row := range r.Entries {
		if !ValidDependencyLabel(row.Entry) || row.Entry <= previous || row.Required == nil || row.MissingOptional == nil {
			return r, fmt.Errorf("invalid dependency entry")
		}
		previous = row.Entry
		links += len(row.Required) + len(row.MissingOptional)
		if links > 100000 {
			return r, fmt.Errorf("dependency graph link limit exceeded")
		}
		seen := map[string]bool{}
		for _, name := range append(append([]string{}, row.Required...), row.MissingOptional...) {
			if !ValidDependencyLabel(name) || seen[name] {
				return r, fmt.Errorf("invalid dependency edge")
			}
			seen[name] = true
		}
	}
	return r, nil
}
