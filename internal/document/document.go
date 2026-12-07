// Package document defines the format-independent parser contract.
package document

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type Node struct {
	Kind       string         `json:"kind"`
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Path       string         `json:"path"`
	Line       *int           `json:"line"`
	Parent     *int           `json:"parent"`
	Attributes map[string]any `json:"attributes"`
}
type Diagnostic struct {
	Severity string  `json:"severity"`
	Message  *string `json:"message"`
}

// Parser identifies the implementation that produced the semantic snapshot.
type Parser struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// IncludeEvent describes the actual parser-resolved include directive, not a source range.
type IncludeEvent struct {
	Path      string         `json:"path"`
	FromPath  string         `json:"from_path"`
	FromLine  *int           `json:"from_line"`
	State     string         `json:"state"`
	Selection map[string]any `json:"selection"`
}

// Inline is a semantic conversion event associated with the nearest indexed block.
// It is not a byte range or a unique occurrence count.
type Inline struct {
	Kind            string         `json:"kind"`
	Owner           int            `json:"owner"`
	SourcePath      string         `json:"source_path,omitempty"`
	SourceLine      *int           `json:"source_line,omitempty"`
	SourcePrecision string         `json:"source_precision,omitempty"`
	ID              string         `json:"id"`
	Target          string         `json:"target"`
	Attributes      map[string]any `json:"attributes"`
}

type Document struct {
	SchemaVersion       int            `json:"schema_version"`
	Format              string         `json:"format"`
	Entry               string         `json:"entry"`
	Nodes               []Node         `json:"nodes"`
	Diagnostics         []Diagnostic   `json:"diagnostics"`
	Parser              *Parser        `json:"parser"`
	Includes            []string       `json:"includes"`
	MissingOptional     []string       `json:"missing_optional_includes"`
	Catalog             []string       `json:"anchors"`
	Inline              []Inline       `json:"inline"`
	IncludeEvents       []IncludeEvent `json:"include_events,omitempty"`
	UnownedInline       map[string]int `json:"unowned_inline,omitempty"`
	PlannedDestinations []string       `json:"planned_destinations,omitempty"`
	// PlannedOwners records the applied plan's owner labels for this entry.
	PlannedOwners map[string]PlannedOwner `json:"planned_owners,omitempty"`
	decodedBytes  int
}
type RegistryRow struct {
	ID      string  `json:"id"`
	Section *string `json:"section"`
}
type Report struct {
	Format            string             `json:"format"`
	Entry             string             `json:"entry"`
	Nodes             int                `json:"nodes"`
	Anchors           []string           `json:"anchors"`
	Findings          []string           `json:"findings"`
	PendingReferences []PlannedReference `json:"pending_references,omitempty"`
}

const MaxSnapshotBytes = 64 << 20
const maxNodes = 250000
const maxSemanticEvents = 1000000

func Decode(data []byte) (Document, error) {
	var d Document
	if len(data) > MaxSnapshotBytes {
		return d, fmt.Errorf("document exceeds 64 MiB snapshot limit")
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return d, err
	}
	if d.SchemaVersion != 1 {
		return d, fmt.Errorf("unsupported document schema %d", d.SchemaVersion)
	}
	if d.Format == "" || d.Entry == "" || d.Nodes == nil {
		return d, fmt.Errorf("document format, entry and node array required")
	}
	if len(d.Nodes) > maxNodes || len(d.Inline) > maxSemanticEvents || len(d.IncludeEvents) > maxSemanticEvents || len(d.Catalog) > maxSemanticEvents || len(d.Diagnostics) > maxSemanticEvents || len(d.Includes) > maxSemanticEvents || len(d.MissingOptional) > maxSemanticEvents {
		return d, fmt.Errorf("document exceeds structural limits")
	}
	for i, n := range d.Nodes {
		if n.Kind == "" {
			return d, fmt.Errorf("node %d: kind required", i)
		}
		if n.Line != nil && *n.Line < 1 {
			return d, fmt.Errorf("node %d: invalid source line", i)
		}
		if n.Parent != nil && (*n.Parent < 0 || *n.Parent >= i) {
			return d, fmt.Errorf("node %d: invalid parent", i)
		}
	}
	if err := validatePlanned(d.PlannedDestinations); err != nil {
		return d, err
	}
	if len(d.PlannedDestinations) > 0 && d.Parser == nil {
		return d, fmt.Errorf("planned destinations require parser identity")
	}
	if err := validateOwners(d.PlannedOwners, d.PlannedDestinations); err != nil {
		return d, err
	}
	if err := d.validateSemantic(); err != nil {
		return d, err
	}
	for _, v := range d.Diagnostics {
		switch v.Severity {
		case "DEBUG", "INFO", "WARN", "ERROR", "FATAL":
		default:
			return d, fmt.Errorf("invalid parser diagnostic severity %q", v.Severity)
		}
		if v.Message == nil {
			return d, fmt.Errorf("parser diagnostic message required")
		}
	}
	d.decodedBytes = len(data)
	return d, nil
}

// DecodedBytes reports the input size of a successfully decoded snapshot.
// It is not serialized or part of the semantic identity.
func (d Document) DecodedBytes() int { return d.decodedBytes }

func Read(path string) (Document, error) {
	f, e := os.Open(path)
	if e != nil {
		return Document{}, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	if e != nil {
		return Document{}, e
	}
	return Decode(b)
}
func (d Document) Anchors() []string {
	seen := map[string]bool{}
	a := []string{}
	for _, n := range d.Nodes {
		if n.ID != "" && !seen[n.ID] {
			seen[n.ID] = true
			a = append(a, n.ID)
		}
	}
	for _, id := range d.Catalog {
		if !seen[id] {
			seen[id] = true
			a = append(a, id)
		}
	}
	sort.Strings(a)
	return a
}
func (d Document) Findings() []string {
	out := []string{}
	seen := map[string]bool{}
	for _, n := range d.Nodes {
		path := n.Path
		if path == "" {
			path = d.Entry
		}
		line := "?"
		if n.Line != nil {
			line = fmt.Sprint(*n.Line)
		}
		where := path + ":" + line
		if n.ID != "" {
			if seen[n.ID] {
				out = append(out, where+": duplicate document ID "+n.ID)
			}
			seen[n.ID] = true
		}
		if n.Kind == "image" {
			alt, _ := n.Attributes["alt"].(string)
			if strings.TrimSpace(alt) == "" {
				out = append(out, where+": missing image alt text")
			}
		}
	}
	out = append(out, d.inlineFindings()...)
	for _, v := range d.Diagnostics {
		switch v.Severity {
		case "WARN", "ERROR", "FATAL":
			if v.Message != nil {
				out = append(out, "parser "+v.Severity+": "+*v.Message)
			}
		}
	}
	return out
}
func (d Document) Validate(rows []RegistryRow) Report {
	anchors := d.Anchors()
	seen := map[string]bool{}
	for _, a := range anchors {
		seen[a] = true
	}
	findings := d.Findings()
	for _, r := range rows {
		if r.Section != nil && !seen[*r.Section] {
			id := r.ID
			if id == "" {
				id = "?"
			}
			findings = append(findings, id+": unknown AST anchor "+*r.Section)
		}
	}
	return Report{Format: d.Format, Entry: d.Entry, Nodes: len(d.Nodes), Anchors: anchors, Findings: findings, PendingReferences: d.PendingReferences()}
}
