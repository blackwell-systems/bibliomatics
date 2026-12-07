package knowledge

import (
	"context"
	"encoding/json"
	"sort"
)

const MaxAtlasNodes = 32
const MaxAtlasEdges = 128

// Atlas is the bounded induced concept-only projection. Counts describe the
// whole recorded concept subgraph, not unrecorded manuscript knowledge.
type Atlas struct {
	Scope       Scope                `json:"scope"`
	GraphDigest string               `json:"graph_digest"`
	TotalNodes  int                  `json:"total_nodes"`
	TotalEdges  int                  `json:"total_edges"`
	Nodes       []ID                 `json:"nodes"`
	Edges       []Edge               `json:"edges"`
	Truncated   bool                 `json:"truncated"`
	Definitions []DefinitionPosition `json:"definitions"`
	Teaching    []TeachingRelation   `json:"teaching"`
	// Focus names the concept whose neighborhood was requested, if any.
	Focus string `json:"focus,omitempty"`
}

// ConceptAtlas selects canonical concept labels and prerequisite edges.
// Every returned edge has both endpoints present. No other predicates or
// unsupported semantic relationships are inferred. When the concept graph
// exceeds the node bound, connected concepts are selected before isolated
// ones so the projection shows recorded relationships.
func (g *Graph) ConceptAtlas(ctx context.Context, graphDigest string) (Atlas, error) {
	return g.conceptAtlas(ctx, graphDigest, "")
}

// ConceptAtlasFocus projects the bounded prerequisite neighborhood of one
// recorded concept, nearest relationships first.
func (g *Graph) ConceptAtlasFocus(ctx context.Context, graphDigest, concept string) (Atlas, error) {
	if concept == "" {
		return Atlas{}, ErrInvalid
	}
	return g.conceptAtlas(ctx, graphDigest, concept)
}

func (g *Graph) conceptAtlas(ctx context.Context, graphDigest, focus string) (Atlas, error) {
	if err := ctx.Err(); err != nil {
		return Atlas{}, err
	}
	if g == nil || g.digest == "" || graphDigest != g.digest {
		return Atlas{}, ErrInvalid
	}
	a := Atlas{Scope: g.Scope(), GraphDigest: g.digest, Nodes: []ID{}, Edges: []Edge{}, Focus: focus}
	concepts := []ID{}
	isConcept := map[ID]bool{}
	for _, n := range g.data.Nodes {
		if err := ctx.Err(); err != nil {
			return Atlas{}, err
		}
		if n.ID.Kind == Concept {
			concepts = append(concepts, n.ID)
			isConcept[n.ID] = true
		}
	}
	prerequisites := []Edge{}
	adjacent := map[ID][]ID{}
	for _, e := range g.data.Edges {
		if err := ctx.Err(); err != nil {
			return Atlas{}, err
		}
		if e.Predicate != PrerequisiteOf {
			continue
		}
		prerequisites = append(prerequisites, e)
		if isConcept[e.Source] && isConcept[e.Target] && e.Source != e.Target {
			adjacent[e.Source] = append(adjacent[e.Source], e.Target)
			adjacent[e.Target] = append(adjacent[e.Target], e.Source)
		}
	}
	for id := range adjacent {
		sort.Slice(adjacent[id], func(i, j int) bool { return idLess(adjacent[id][i], adjacent[id][j]) })
	}
	a.TotalNodes, a.TotalEdges = len(concepts), len(prerequisites)
	var order []ID
	if focus != "" {
		start := ID{Kind: Concept, Key: focus}
		if !isConcept[start] {
			return Atlas{}, ErrNotFound
		}
		order = breadthFirst(start, adjacent, nil)
	} else {
		order = connectedFirst(concepts, adjacent)
	}
	selected := map[ID]bool{}
	for _, id := range order {
		if len(selected) == MaxAtlasNodes {
			break
		}
		selected[id] = true
	}
	for _, id := range concepts {
		if selected[id] {
			a.Nodes = append(a.Nodes, id)
		}
	}
	for _, e := range prerequisites {
		if selected[e.Source] && selected[e.Target] && len(a.Edges) < MaxAtlasEdges {
			a.Edges = append(a.Edges, cloneEdge(e))
		}
	}
	a.Truncated = len(a.Nodes) != a.TotalNodes || len(a.Edges) != a.TotalEdges
	if err := g.teachingOrder(ctx, &a); err != nil {
		return Atlas{}, err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return Atlas{}, err
	}
	if len(raw) > MaxQueryBytes {
		return Atlas{}, ErrLimit
	}
	return a, ctx.Err()
}

// breadthFirst visits a connected region in deterministic nearest-first order.
func breadthFirst(start ID, adjacent map[ID][]ID, seen map[ID]bool) []ID {
	if seen == nil {
		seen = map[ID]bool{}
	}
	seen[start] = true
	order := []ID{start}
	for i := 0; i < len(order); i++ {
		for _, next := range adjacent[order[i]] {
			if !seen[next] {
				seen[next] = true
				order = append(order, next)
			}
		}
	}
	return order
}

// connectedFirst orders concepts by connected component: components with
// more prerequisite relationships first, each walked breadth-first from its
// best-connected concept, then isolated concepts in canonical order.
func connectedFirst(concepts []ID, adjacent map[ID][]ID) []ID {
	type component struct {
		nodes []ID
		links int
	}
	seen := map[ID]bool{}
	components := []component{}
	for _, id := range concepts {
		if seen[id] {
			continue
		}
		region := breadthFirst(id, adjacent, map[ID]bool{})
		start, links := region[0], 0
		for _, n := range region {
			seen[n] = true
			links += len(adjacent[n])
			if d, best := len(adjacent[n]), len(adjacent[start]); d > best || (d == best && idLess(n, start)) {
				start = n
			}
		}
		components = append(components, component{breadthFirst(start, adjacent, map[ID]bool{}), links})
	}
	sort.SliceStable(components, func(i, j int) bool {
		if components[i].links != components[j].links {
			return components[i].links > components[j].links
		}
		if len(components[i].nodes) != len(components[j].nodes) {
			return len(components[i].nodes) > len(components[j].nodes)
		}
		return false
	})
	order := make([]ID, 0, len(concepts))
	for _, c := range components {
		order = append(order, c.nodes...)
	}
	return order
}
