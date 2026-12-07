// Package concepts analyzes explicit prerequisite graphs and manuscript order.
package concepts

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

type Concept struct {
	DefinedAt  string   `json:"defined_at"`
	Requires   []string `json:"requires"`
	Term       string   `json:"term,omitempty"`
	Definition string   `json:"definition,omitempty"`
}
type Event struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Where    string `json:"where"`
	Position int    `json:"position"`
	Anchor   string `json:"anchor,omitempty"`
}
type Finding struct {
	Where   string `json:"where"`
	Message string `json:"message"`
}
type Edge struct {
	Prerequisite string `json:"prerequisite"`
	Dependent    string `json:"dependent"`
}
type Vertex struct {
	ID string `json:"id"`
	Concept
	DefinitionEvent *Event `json:"definition_event,omitempty"`
	Uses            int    `json:"uses"`
}
type Report struct {
	SchemaVersion int        `json:"schema_version"`
	Vertices      []Vertex   `json:"vertices"`
	Edges         []Edge     `json:"edges"`
	Events        []Event    `json:"events"`
	Topological   []string   `json:"topological_order"`
	Layers        [][]string `json:"layers"`
	Findings      []Finding  `json:"findings"`
}

func Read(name string) (map[string]Concept, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var registry map[string]Concept
	if err = json.Unmarshal(b, &registry); err != nil {
		return nil, err
	}
	if registry == nil {
		return nil, fmt.Errorf("concept registry must be an object")
	}
	return registry, nil
}

// Events extracts declared metadata in block order. Markers on the same block
// share a position; a prerequisite must be introduced in an earlier block.
func Events(d document.Document, offset int) []Event {
	out := []Event{}
	for i, n := range d.Nodes {
		where := n.Path
		if where == "" {
			where = d.Entry
		}
		if n.Line != nil {
			where += fmt.Sprintf(":%d", *n.Line)
		}
		for _, kind := range []string{"defines", "requires"} {
			if value, exists := n.Attributes["booktool-"+kind]; exists {
				s, _ := value.(string)
				for _, id := range strings.Split(s, ",") {
					out = append(out, Event{kind, strings.TrimSpace(id), where, offset + i, n.ID})
				}
			}
			// IDs an unquoted marker lost at a comma (recorded by the parser).
			if value, exists := n.Attributes["booktool-"+kind+"-truncated"]; exists {
				s, _ := value.(string)
				for _, id := range strings.Split(s, ",") {
					if id = strings.TrimSpace(id); id != "" {
						out = append(out, Event{"truncated-" + kind, id, where, offset + i, n.ID})
					}
				}
			}
		}
	}
	return out
}

func Analyze(registry map[string]Concept, anchors map[string]string, events []Event, release bool) Report {
	r := Report{SchemaVersion: 1, Vertices: []Vertex{}, Edges: []Edge{}, Events: []Event{}, Topological: []string{}, Layers: [][]string{}, Findings: []Finding{}}
	add := func(where, message string) { r.Findings = append(r.Findings, Finding{where, message}) }
	if len(registry) > 100000 || len(events) > 1000000 {
		add("concepts", "concept vertex or event limit exceeded")
		return r
	}
	edgeCount := 0
	for _, concept := range registry {
		if len(concept.Requires) > 500000-edgeCount {
			add("concepts", "concept prerequisite limit exceeded")
			return r
		}
		edgeCount += len(concept.Requires)
	}
	r.Events = append(r.Events, events...)
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	indegree := map[string]int{}
	dependents := map[string][]string{}
	for _, id := range ids {
		c := registry[id]
		indegree[id] += 0
		if id == "" || strings.TrimSpace(id) != id || strings.ContainsAny(id, "\r\n\x00") {
			add(id, "invalid concept ID")
		}
		if c.DefinedAt == "" {
			add(id, "definition anchor required")
		} else if _, ok := anchors[c.DefinedAt]; !ok {
			add(id, "definition anchor does not exist: "+c.DefinedAt)
		}
		if c.Requires == nil {
			add(id, "requires array required")
		}
		seen := map[string]bool{}
		for _, p := range c.Requires {
			if seen[p] {
				add(id, "duplicate prerequisite "+p)
				continue
			}
			seen[p] = true
			if _, ok := registry[p]; !ok {
				add(id, "unknown prerequisite "+p)
				continue
			}
			r.Edges = append(r.Edges, Edge{p, id})
			dependents[p] = append(dependents[p], id)
			indegree[id]++
		}
	}
	sort.Slice(r.Edges, func(i, j int) bool {
		a, b := r.Edges[i], r.Edges[j]
		if a.Prerequisite == b.Prerequisite {
			return a.Dependent < b.Dependent
		}
		return a.Prerequisite < b.Prerequisite
	})
	// Layered Kahn traversal gives deterministic prerequisite-first order.
	ready := []string{}
	for _, id := range ids {
		if indegree[id] == 0 {
			ready = append(ready, id)
		}
	}
	for len(ready) > 0 {
		sort.Strings(ready)
		r.Layers = append(r.Layers, append([]string{}, ready...))
		r.Topological = append(r.Topological, ready...)
		next := []string{}
		for _, id := range ready {
			for _, dependent := range dependents[id] {
				indegree[dependent]--
				if indegree[dependent] == 0 {
					next = append(next, dependent)
				}
			}
		}
		ready = next
	}
	if len(r.Topological) != len(ids) {
		blocked := []string{}
		for _, id := range ids {
			if indegree[id] > 0 {
				blocked = append(blocked, id)
			}
		}
		add("concepts", "prerequisite cycle blocks ordering of: "+strings.Join(blocked, ", "))
		// A partial traversal must not be mistaken for a complete order.
		r.Topological = []string{}
		r.Layers = [][]string{}
	}
	defs := map[string]Event{}
	uses := map[string]int{}
	for _, e := range events {
		if kind, truncated := strings.CutPrefix(e.Kind, "truncated-"); truncated {
			add(e.Where, fmt.Sprintf("unquoted booktool-%s marker dropped %s at a comma; quote multi-ID values, for example [booktool-%s=\"a,b\"]", kind, e.ID, kind))
			continue
		}
		c, ok := registry[e.ID]
		if !ok {
			add(e.Where, "unknown concept "+e.ID)
			continue
		}
		switch e.Kind {
		case "defines":
			if _, exists := defs[e.ID]; exists {
				add(e.Where, "duplicate concept definition "+e.ID)
				continue
			}
			defs[e.ID] = e
			if e.Anchor != c.DefinedAt {
				add(e.Where, "definition metadata must be attached to anchor "+c.DefinedAt)
			}
		case "requires":
			uses[e.ID]++
		default:
			add(e.Where, "unknown concept event "+e.Kind)
		}
	}
	for _, e := range events {
		if e.Kind != "requires" {
			continue
		}
		if _, ok := registry[e.ID]; !ok {
			continue
		}
		d, ok := defs[e.ID]
		if !ok {
			add(e.Where, "missing explicit definition marker for "+e.ID)
		} else if d.Position >= e.Position {
			add(e.Where, "declared prerequisite must appear in an earlier block: "+e.ID)
		}
	}
	for _, id := range ids {
		c := registry[id]
		v := Vertex{ID: id, Concept: c, Uses: uses[id]}
		if d, ok := defs[id]; ok {
			v.DefinitionEvent = &d
			for _, p := range c.Requires {
				if prior, ok := defs[p]; !ok || prior.Position >= d.Position {
					add(id, "prerequisite not defined earlier: "+p)
				}
			}
		} else if release {
			add(id, "missing definition marker")
		}
		r.Vertices = append(r.Vertices, v)
	}
	return r
}

// DOT emits a graph of the declared prerequisite relation, not an inferred
// knowledge graph. strconv.Quote protects identifiers from DOT syntax.
func (r Report) DOT() string {
	var b strings.Builder
	b.WriteString("digraph concepts {\n  rankdir=LR;\n")
	for _, v := range r.Vertices {
		label := v.Term
		if label == "" {
			label = v.ID
		}
		fmt.Fprintf(&b, "  %s [label=%s];\n", strconv.Quote(v.ID), strconv.Quote(label))
	}
	for _, e := range r.Edges {
		fmt.Fprintf(&b, "  %s -> %s;\n", strconv.Quote(e.Prerequisite), strconv.Quote(e.Dependent))
	}
	b.WriteString("}\n")
	return b.String()
}
