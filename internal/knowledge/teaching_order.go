package knowledge

import (
	"context"
	"strconv"
)

// DefinitionPosition is a unique explicit marker attached to its declared
// anchor, not a guessed chapter, line number or semantic definition.
type DefinitionPosition struct {
	Concept    ID          `json:"concept"`
	State      string      `json:"state"`
	BlockIndex *int        `json:"block_index"`
	Anchor     string      `json:"anchor,omitempty"`
	References []Reference `json:"references"`
}

type TeachingRelation struct {
	Source ID     `json:"source"`
	Target ID     `json:"target"`
	State  string `json:"state"`
}

func (g *Graph) teachingOrder(ctx context.Context, a *Atlas) error {
	defs := map[ID][]Edge{}
	declared := map[ID][]ID{}
	anchors := map[ID][]ID{}
	wanted := map[ID]bool{}
	for _, id := range a.Nodes {
		wanted[id] = true
	}
	for _, e := range g.data.Edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch e.Predicate {
		case DefinesConcept:
			if wanted[e.Target] {
				defs[e.Target] = append(defs[e.Target], e)
			}
		case DeclaresDefinitionAt:
			if wanted[e.Source] {
				declared[e.Source] = append(declared[e.Source], e.Target)
			}
		case HasBlockAnchor:
			anchors[e.Source] = append(anchors[e.Source], e.Target)
		}
	}
	positions := map[ID]int{}
	a.Definitions = []DefinitionPosition{}
	a.Teaching = []TeachingRelation{}
	for _, id := range a.Nodes {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := DefinitionPosition{Concept: id, State: "missing_marker", References: []Reference{}}
		events := defs[id]
		if len(events) > 0 {
			p.State = "ambiguous_marker"
			if len(events) == 1 && len(events[0].References) == 1 {
				e := events[0]
				p.References = append(p.References, e.References...)
				p.State = "anchor_mismatch"
				if len(declared[id]) == 1 && len(anchors[e.Source]) == 1 && declared[id][0] == anchors[e.Source][0] {
					i, err := strconv.Atoi(e.Source.Key)
					if err != nil {
						return ErrInvalid
					}
					p.State, p.BlockIndex, p.Anchor = "recorded", &i, declared[id][0].Key
					positions[id] = i
				}
			}
		}
		a.Definitions = append(a.Definitions, p)
	}
	for _, e := range a.Edges {
		prior, pOK := positions[e.Source]
		next, nOK := positions[e.Target]
		state := "unknown"
		if pOK && nOK {
			state = "earlier"
			if prior >= next {
				state = "not_earlier"
			}
		}
		a.Teaching = append(a.Teaching, TeachingRelation{Source: e.Source, Target: e.Target, State: state})
	}
	return ctx.Err()
}
