package document

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

func localPath(name string) bool {
	return name != "" && name != "." && path.Clean(name) == name &&
		!path.IsAbs(name) && name != ".." && !strings.HasPrefix(name, "../") &&
		!strings.ContainsAny(name, "\\:\x00")
}

func (d Document) validateSemantic() error {
	if d.Parser == nil {
		if d.Includes != nil || d.MissingOptional != nil || d.Catalog != nil || d.Inline != nil || d.IncludeEvents != nil || d.UnownedInline != nil {
			return fmt.Errorf("semantic data requires parser identity")
		}
		return nil
	}
	if d.Parser.Name == "" || d.Parser.Version == "" || d.Includes == nil || d.Catalog == nil || d.Inline == nil {
		return fmt.Errorf("incomplete semantic parser snapshot")
	}
	if !localPath(d.Entry) {
		return fmt.Errorf("invalid semantic entry %q", d.Entry)
	}
	seen := map[string]bool{}
	for _, name := range d.Includes {
		if !localPath(name) || seen[name] {
			return fmt.Errorf("invalid or duplicate include path %q", name)
		}
		seen[name] = true
	}
	for _, name := range d.MissingOptional {
		if !localPath(name) || seen[name] || name == d.Entry {
			return fmt.Errorf("invalid or conflicting missing optional include %q", name)
		}
		seen[name] = true
	}
	// Every claimed source location must belong to the observed source set.
	sources := map[string]bool{d.Entry: true}
	for _, name := range d.Includes {
		sources[name] = true
	}
	missing := map[string]bool{}
	for _, name := range d.MissingOptional {
		missing[name] = true
	}
	for i, n := range d.Nodes {
		if n.Path != "" && (!localPath(n.Path) || !sources[n.Path]) {
			return fmt.Errorf("node %d: source path not in consumed sources: %q", i, n.Path)
		}
	}
	clear(seen)
	for _, id := range d.Catalog {
		if id == "" || seen[id] {
			return fmt.Errorf("invalid or duplicate catalog anchor %q", id)
		}
		seen[id] = true
	}
	for _, e := range d.IncludeEvents {
		if !localPath(e.Path) || (e.FromPath != "" && (!localPath(e.FromPath) || !sources[e.FromPath])) || (e.FromLine != nil && *e.FromLine < 1) || e.Selection == nil {
			return fmt.Errorf("invalid include provenance for %q", e.Path)
		}
		switch e.State {
		case "present":
			if missing[e.Path] {
				return fmt.Errorf("present include conflicts with missing optional: %q", e.Path)
			}
		case "missing_optional":
			if !missing[e.Path] {
				return fmt.Errorf("missing optional include lacks dependency record: %q", e.Path)
			}
		case "missing_required":
			if sources[e.Path] {
				return fmt.Errorf("missing required include conflicts with consumed source: %q", e.Path)
			}
		default:
			return fmt.Errorf("invalid include state %q", e.State)
		}
	}
	for k, n := range d.UnownedInline {
		if k == "" || n <= 0 {
			return fmt.Errorf("invalid unowned inline count")
		}
	}
	for i, n := range d.Inline {
		if n.Owner < 0 || n.Owner >= len(d.Nodes) || n.Attributes == nil {
			return fmt.Errorf("inline event %d: invalid owner or attributes", i)
		}
		if n.SourcePath != "" && (!localPath(n.SourcePath) || !sources[n.SourcePath] || n.SourcePath != d.Nodes[n.Owner].Path) {
			return fmt.Errorf("inline event %d: invalid source path", i)
		}
		if n.SourceLine != nil && (*n.SourceLine < 1 || d.Nodes[n.Owner].Line == nil || *n.SourceLine != *d.Nodes[n.Owner].Line) {
			return fmt.Errorf("inline event %d: invalid source line", i)
		}
		if n.SourcePrecision != "" {
			owner := d.Nodes[n.Owner]
			switch n.SourcePrecision {
			case "block":
				if !localPath(n.SourcePath) || n.SourcePath != owner.Path || n.SourceLine == nil || owner.Line == nil || *n.SourceLine != *owner.Line {
					return fmt.Errorf("inline event %d: inconsistent block provenance", i)
				}
			case "unknown":
				if n.SourceLine != nil && *n.SourceLine < 1 {
					return fmt.Errorf("inline event %d: invalid source line", i)
				}
			default:
				return fmt.Errorf("inline event %d: unsupported source precision", i)
			}
		}
		switch n.Kind {
		case "xref", "ref", "link", "bibref", "image", "indexterm", "footnote":
		default:
			return fmt.Errorf("inline event %d: unsupported kind %q", i, n.Kind)
		}
	}
	return nil
}

func (d Document) inlineFindings() []string {
	anchors := map[string]bool{}
	for _, id := range d.Anchors() {
		anchors[id] = true
	}
	planned := make(map[string]bool, len(d.PlannedDestinations))
	for _, id := range d.PlannedDestinations {
		planned[id] = true
	}
	out := []string{}
	// Conversion callbacks may repeat, so detect only distinct-owner anchor
	// collisions here. Native parser warnings and duplicate block IDs remain
	// separate findings. Same-owner callback counts are not occurrence counts.
	owners := map[string]int{}
	for i, node := range d.Nodes {
		if node.ID != "" {
			owners[node.ID] = i
		}
	}
	for _, n := range d.Inline {
		owner := d.Nodes[n.Owner]
		where := owner.Path
		if where == "" {
			where = d.Entry
		}
		if owner.Line != nil {
			where += fmt.Sprintf(":%d", *owner.Line)
		}
		switch n.Kind {
		case "ref", "bibref":
			if n.ID != "" {
				if prior, ok := owners[n.ID]; ok && prior != n.Owner {
					out = append(out, where+": duplicate inline anchor "+n.ID)
				} else {
					owners[n.ID] = n.Owner
				}
			}
		case "xref":
			ref, _ := n.Attributes["refid"].(string)
			external, _ := n.Attributes["path"].(string)
			if external == "" && ref != "" && !anchors[ref] && !planned[ref] {
				out = append(out, where+": unresolved inline cross-reference "+ref)
			}
		case "image":
			alt, _ := n.Attributes["alt"].(string)
			if strings.TrimSpace(alt) == "" {
				out = append(out, where+": missing inline image alt text")
			}
		case "footnote":
			kind, _ := n.Attributes["type"].(string)
			if kind == "xref" && n.Attributes["index"] == nil {
				out = append(out, where+": unresolved footnote reference")
			}
		}
	}
	return out
}

// IncludePaths returns the entry and successfully consumed local includes.
// It deliberately excludes image assets, optional missing includes, renderer
// inputs and any dependencies not observed by the parser.
func (d Document) IncludePaths() ([]string, error) {
	if d.Parser == nil || d.Includes == nil {
		return nil, fmt.Errorf("parser include provenance is unavailable")
	}
	seen := map[string]bool{d.Entry: true}
	for _, p := range d.Includes {
		seen[p] = true
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
