package knowledge

import (
	"context"
	"encoding/json"
)

const MaxNodeIDPage = 64

type NodeIDPage struct {
	GraphDigest string `json:"graph_digest"`
	Total       int    `json:"total"`
	IDs         []ID   `json:"ids"`
	NextOffset  *int   `json:"next_offset"`
}

// PageNodeIDs pages the canonical node label order within one exact graph.
// No graph records or evidence slices are returned by reference.
func (g *Graph) PageNodeIDs(ctx context.Context, graphDigest string, offset, limit int) (NodeIDPage, error) {
	if err := ctx.Err(); err != nil {
		return NodeIDPage{}, err
	}
	if g == nil || g.digest == "" || graphDigest != g.digest || offset < 0 || offset > len(g.data.Nodes) {
		return NodeIDPage{}, ErrInvalid
	}
	if limit < 1 || limit > MaxNodeIDPage {
		return NodeIDPage{}, ErrLimit
	}
	r := NodeIDPage{GraphDigest: graphDigest, Total: len(g.data.Nodes), IDs: []ID{}}
	for i := offset; i < len(g.data.Nodes) && len(r.IDs) < limit; i++ {
		if err := ctx.Err(); err != nil {
			return NodeIDPage{}, err
		}
		r.IDs = append(r.IDs, g.data.Nodes[i].ID)
	}
	next := offset + len(r.IDs)
	if next < r.Total {
		r.NextOffset = &next
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return NodeIDPage{}, err
	}
	if len(raw) > MaxQueryBytes {
		return NodeIDPage{}, ErrLimit
	}
	return r, ctx.Err()
}
