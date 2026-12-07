package service

import (
	"context"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
)

func isGraphOperation(op string) bool {
	switch op {
	case "knowledge-overview", "knowledge-nodes", "knowledge-neighborhood", "knowledge-impact", "knowledge-atlas", "knowledge-coverage", "knowledge-editorial":
		return true
	}
	return false
}

// KnowledgeReadCapabilities is the union needed for the combined graph view.
// Operators explicitly allowing a graph tool grant these reads internally,
// not the registration of additional tools.
const KnowledgeReadCapabilities = graphReadCapabilities

func (s *Inspection) dispatchKnowledge(ctx context.Context, req QueryRequest) (any, string, error) {
	if err := s.require(KnowledgeReadCapabilities); err != nil {
		return nil, "", err
	}
	if req.NodeIndex != nil || req.Cursor != "" || req.Query != "" ||
		len(req.StartKind) > 32 || len(req.StartNamespace) > knowledge.MaxLabelBytes ||
		len(req.StartKey) > knowledge.MaxLabelBytes || len(req.GraphDigest) > 64 ||
		len(req.Direction) > 16 || len(req.Predicate) > 64 {
		return nil, "", ErrInvalidPage
	}
	traversal := req.StartKind != "" || req.StartNamespace != "" || req.StartKey != "" ||
		req.Direction != "" || req.Predicate != "" || req.MaxEdges != 0 || req.MaxHops != nil || req.MaxBytes != 0
	switch req.Operation {
	case "knowledge-overview":
		if req.Snapshot != "" || req.GraphDigest != "" || req.Offset != 0 || req.Filter != "" || traversal {
			return nil, "", ErrInvalidPage
		}
		r, err := s.KnowledgeOverview(ctx)
		return r, r.Status, err
	case "knowledge-atlas":
		// An optional focus names one recorded concept by start_kind and
		// start_key; no other traversal argument applies.
		focus := req.StartKind == "concept" && req.StartKey != "" && req.StartNamespace == "" &&
			req.Direction == "" && req.Predicate == "" && req.MaxEdges == 0 && req.MaxHops == nil && req.MaxBytes == 0
		if req.Offset != 0 || req.Filter != "" || (traversal && !focus) || req.Limit != 0 || len(req.Snapshot) != 64 || len(req.GraphDigest) != 64 {
			return nil, "", ErrInvalidPage
		}
		r, err := graphQuery(ctx, s, req.Snapshot, func(ctx context.Context, p *knowledge.Projection) (knowledge.Atlas, error) {
			if req.GraphDigest != p.Graph.Digest() {
				return knowledge.Atlas{}, ErrStaleCursor
			}
			if focus {
				a, err := p.Graph.ConceptAtlasFocus(ctx, req.GraphDigest, req.StartKey)
				return a, graphRequestError(err)
			}
			a, err := p.Graph.ConceptAtlas(ctx, req.GraphDigest)
			return a, graphRequestError(err)
		})
		return r, r.Status, err
	case "knowledge-editorial":
		if req.Filter != "" || traversal {
			return nil, "", ErrInvalidPage
		}
		limit := req.Limit
		if limit == 0 {
			limit = 50
		}
		r, err := s.KnowledgeEditorial(ctx, GraphPageRequest{Snapshot: req.Snapshot, GraphDigest: req.GraphDigest, Offset: req.Offset, Limit: limit})
		return r, r.Status, err
	case "knowledge-coverage":
		if req.Filter != "" || traversal {
			return nil, "", ErrInvalidPage
		}
		limit := req.Limit
		if limit == 0 {
			limit = 50
		}
		r, err := s.KnowledgeCoverage(ctx, GraphPageRequest{Snapshot: req.Snapshot, GraphDigest: req.GraphDigest, Offset: req.Offset, Limit: limit})
		return r, r.Status, err
	case "knowledge-nodes":
		if req.Filter != "" || traversal {
			return nil, "", ErrInvalidPage
		}
		limit := req.Limit
		if limit == 0 {
			limit = 50
		}
		r, err := s.KnowledgeNodes(ctx, GraphPageRequest{Snapshot: req.Snapshot, GraphDigest: req.GraphDigest, Offset: req.Offset, Limit: limit})
		return r, r.Status, err
	case "knowledge-neighborhood":
		if req.Offset != 0 || req.Filter != "" || req.StartKind == "" || req.StartKey == "" || req.Direction == "" {
			return nil, "", ErrInvalidPage
		}
		limit, edges, hops, size := req.Limit, req.MaxEdges, 2, req.MaxBytes
		if limit == 0 {
			limit = 50
		}
		if edges == 0 {
			edges = 128
		}
		if req.MaxHops != nil {
			hops = *req.MaxHops
		}
		if size == 0 {
			size = knowledge.MaxQueryBytes
		}
		var predicates []knowledge.Predicate
		if req.Predicate != "" {
			predicates = []knowledge.Predicate{knowledge.Predicate(req.Predicate)}
		}
		r, err := s.KnowledgeNeighborhood(ctx, req.Snapshot, knowledge.Traversal{
			GraphDigest: req.GraphDigest,
			Start:       knowledge.ID{Kind: knowledge.Kind(req.StartKind), Namespace: req.StartNamespace, Key: req.StartKey},
			Direction:   knowledge.Direction(req.Direction),
			Predicates:  predicates,
			Nodes:       limit,
			Edges:       edges,
			Hops:        hops,
			Bytes:       size,
		})
		return r, r.Status, err
	case "knowledge-impact":
		if req.Offset != 0 || traversal || req.Filter == "" || strings.ContainsAny(req.Filter, "\r\n\x00") {
			return nil, "", ErrInvalidPage
		}
		r, err := s.KnowledgeImpact(ctx, req.Snapshot, req.GraphDigest, []string{req.Filter})
		return r, r.Status, err
	}
	return nil, "", ErrInvalidPage
}
