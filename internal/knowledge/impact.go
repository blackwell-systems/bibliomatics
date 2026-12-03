package knowledge

import (
	"context"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

const MaxChangedFiles = 256

type Impact struct {
	Scope       Scope    `json:"scope"`
	GraphDigest string   `json:"graph_digest"`
	Entries     []string `json:"entries"`
	GlobalMatch bool     `json:"global_match"`
}

// AffectedEntries answers only the configured dependency report's file
// impact relation. Global prefix rules retain literal prefix matching.
// A successful result is not a claim about renderer inputs or all effects.
func (p *Projection) AffectedEntries(ctx context.Context, graphDigest string, changed []string) (*Impact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil || p.Graph == nil || p.Graph.digest == "" || graphDigest != p.Graph.digest ||
		p.dependencyDigest == "" || p.dependencyGraphDigest != graphDigest {
		return nil, ErrInvalid
	}
	if len(changed) > MaxChangedFiles {
		return nil, ErrLimit
	}
	files := map[string]bool{}
	for _, name := range changed {
		if !validation.ValidDependencyLabel(name) {
			return nil, ErrInvalid
		}
		files[name] = true
	}
	result := &Impact{Scope: p.Graph.Scope(), GraphDigest: graphDigest, Entries: []string{}}
	for name := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, global := range p.globalDependencies {
			if name == global {
				result.GlobalMatch = true
			}
		}
		for _, prefix := range p.globalPrefixes {
			if strings.HasPrefix(name, prefix) {
				result.GlobalMatch = true
			}
		}
	}
	entries := map[string]bool{}
	if result.GlobalMatch {
		for _, n := range p.Graph.data.Nodes {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if n.ID.Kind == Entry {
				entries[n.ID.Key] = true
			}
		}
	} else {
		for _, e := range p.Graph.data.Edges {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if (e.Predicate == RequiresFile || e.Predicate == MissingOptionalFile) && files[e.Source.Key] {
				entries[e.Target.Key] = true
			}
		}
	}
	for entry := range entries {
		result.Entries = append(result.Entries, entry)
	}
	sort.Strings(result.Entries)
	return result, ctx.Err()
}
