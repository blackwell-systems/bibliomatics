package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

const (
	MaxQueryNodes = 256
	MaxQueryEdges = 1024
	MaxQueryHops  = 16
	MaxQueryBytes = 1 << 20
)

type Direction string

const (
	Outgoing Direction = "outgoing"
	Incoming Direction = "incoming"
	Both     Direction = "both"
)

// Traversal requires an exact graph identity and explicit bounds. Empty
// Predicates means all supported predicates, not a semantic inference.
type Traversal struct {
	GraphDigest string
	Start       ID
	Direction   Direction
	Predicates  []Predicate
	Nodes       int
	Edges       int
	Hops        int
	Bytes       int
}

type Visit struct {
	Node  Node `json:"node"`
	Depth int  `json:"depth"`
}

type Neighborhood struct {
	Scope       Scope    `json:"scope"`
	GraphDigest string   `json:"graph_digest"`
	Nodes       []Visit  `json:"nodes"`
	Edges       []Edge   `json:"edges"`
	Truncated   bool     `json:"truncated"`
	Boundary    []string `json:"boundary"`
}

func validPredicate(p Predicate) bool {
	switch p {
	case PrerequisiteOf, DeclaresDefinitionAt, Contains, HasBlockAnchor,
		SourceFile, ReferencesAnchor, UnresolvedReference, PlannedReference, RequiresFile,
		MissingOptionalFile, DeclaresMissingDefinition, DeclaresUnknownPrerequisite,
		DefinesConcept, UsesConcept, DefinesUnknownConcept, UsesUnknownConcept,
		HasIncludeDirective, IncludeSourceFile, PresentInclude,
		MissingRequiredInclude, MissingOptionalInclude:
		return true
	}
	return false
}

func cloneNode(n Node) Node {
	n.References = append([]Reference(nil), n.References...)
	return n
}

func cloneEdge(e Edge) Edge {
	e.References = append([]Reference(nil), e.References...)
	return e
}

// Traverse returns a deterministic breadth-first walk, not an induced
// subgraph or a claim of complete publication coverage. Every returned edge
// has both endpoints in Nodes. A boundary indicates an omitted matching
// edge due to the requested hop, node, edge or byte budget. No result is
// returned for invalid identity, cancellation, or insufficient root budget.
func (g *Graph) Traverse(ctx context.Context, q Traversal) (*Neighborhood, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if g == nil || g.digest == "" || q.GraphDigest != g.digest || !validID(q.Start) {
		return nil, fmt.Errorf("%w: graph or start identity", ErrInvalid)
	}
	if q.Nodes < 1 || q.Nodes > MaxQueryNodes || q.Edges < 1 || q.Edges > MaxQueryEdges ||
		q.Hops < 0 || q.Hops > MaxQueryHops || q.Bytes < 1 || q.Bytes > MaxQueryBytes ||
		len(q.Predicates) > 32 {
		return nil, ErrLimit
	}
	if q.Direction != Outgoing && q.Direction != Incoming && q.Direction != Both {
		return nil, ErrInvalid
	}
	allowed := map[Predicate]bool{}
	for _, p := range q.Predicates {
		if !validPredicate(p) || allowed[p] {
			return nil, ErrInvalid
		}
		allowed[p] = true
	}
	nodes := make(map[ID]Node, len(g.data.Nodes))
	for _, n := range g.data.Nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		nodes[n.ID] = n
	}
	start, ok := nodes[q.Start]
	if !ok {
		return nil, fmt.Errorf("%w: unknown start", ErrInvalid)
	}
	adj := make(map[ID][]int)
	for i, e := range g.data.Edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(allowed) != 0 && !allowed[e.Predicate] {
			continue
		}
		if q.Direction != Incoming {
			adj[e.Source] = append(adj[e.Source], i)
		}
		if q.Direction != Outgoing && (q.Direction != Both || e.Source != e.Target) {
			adj[e.Target] = append(adj[e.Target], i)
		}
	}
	// Reserve the largest possible boundary metadata up front. This
	// conservative allowance bounds exact JSON bytes without repeated
	// serialization of the entire growing result.
	result := &Neighborhood{
		Scope: g.data.Scope, GraphDigest: g.digest,
		Nodes: []Visit{}, Edges: []Edge{}, Truncated: true,
		Boundary: []string{"bytes", "edges", "hops", "nodes"},
	}
	base, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	root := Visit{Node: cloneNode(start), Depth: 0}
	raw, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	used := len(base) + len(raw)
	if used > q.Bytes {
		return nil, ErrLimit
	}
	result.Nodes = append(result.Nodes, root)
	result.Boundary = []string{}
	result.Truncated = false
	omitted := map[int]string{}
	depth := map[ID]int{q.Start: 0}
	emitted := map[int]bool{}
	for head := 0; head < len(result.Nodes); head++ {
		v := result.Nodes[head]
		for _, idx := range adj[v.Node.ID] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if emitted[idx] {
				continue
			}
			e := g.data.Edges[idx]
			target := e.Target
			if target == v.Node.ID {
				target = e.Source
			}
			if v.Depth >= q.Hops {
				omitted[idx] = "hops"
				continue
			}
			_, seen := depth[target]
			if !seen && len(result.Nodes) >= q.Nodes {
				omitted[idx] = "nodes"
				continue
			}
			if len(result.Edges) >= q.Edges {
				omitted[idx] = "edges"
				continue
			}
			edge := cloneEdge(e)
			edgeRaw, err := json.Marshal(edge)
			if err != nil {
				return nil, err
			}
			cost := len(edgeRaw) + 1
			var next Visit
			if !seen {
				next = Visit{Node: cloneNode(nodes[target]), Depth: v.Depth + 1}
				nodeRaw, err := json.Marshal(next)
				if err != nil {
					return nil, err
				}
				cost += len(nodeRaw) + 1
			}
			if cost > q.Bytes-used {
				omitted[idx] = "bytes"
				continue
			}
			used += cost
			if !seen {
				depth[target] = next.Depth
				result.Nodes = append(result.Nodes, next)
			}
			result.Edges = append(result.Edges, edge)
			emitted[idx] = true
			delete(omitted, idx)
		}
	}
	limits := map[string]bool{}
	for _, reason := range omitted {
		limits[reason] = true
	}
	for reason := range limits {
		result.Boundary = append(result.Boundary, reason)
	}
	sort.Strings(result.Boundary)
	result.Truncated = len(result.Boundary) != 0
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err = json.Marshal(result)
	if err != nil {
		return nil, err
	}
	if len(raw) > q.Bytes {
		return nil, ErrLimit
	}
	return result, nil
}
