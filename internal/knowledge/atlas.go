package knowledge

import (
	"context"
	"encoding/json"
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
}

// ConceptAtlas selects canonical concept labels and prerequisite edges.
// Every returned edge has both endpoints present. No other predicates or
// unsupported semantic relationships are inferred.
func (g *Graph) ConceptAtlas(ctx context.Context, graphDigest string) (Atlas, error) {
	if err := ctx.Err(); err != nil {
		return Atlas{}, err
	}
	if g == nil || g.digest == "" || graphDigest != g.digest {
		return Atlas{}, ErrInvalid
	}
	a := Atlas{Scope: g.Scope(), GraphDigest: g.digest, Nodes: []ID{}, Edges: []Edge{}}
	selected := map[ID]bool{}
	for _, n := range g.data.Nodes {
		if err := ctx.Err(); err != nil {
			return Atlas{}, err
		}
		if n.ID.Kind != Concept {
			continue
		}
		a.TotalNodes++
		if len(a.Nodes) < MaxAtlasNodes {
			a.Nodes = append(a.Nodes, n.ID)
			selected[n.ID] = true
		}
	}
	for _, e := range g.data.Edges {
		if err := ctx.Err(); err != nil {
			return Atlas{}, err
		}
		if e.Predicate != PrerequisiteOf {
			continue
		}
		a.TotalEdges++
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
