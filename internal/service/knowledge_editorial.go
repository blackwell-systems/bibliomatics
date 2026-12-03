package service

import (
	"context"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
)

// KnowledgeEditorial is deliberately separate from existing graph grants.
// The overlay is receipt-bound and carries its own digest; base queries
// continue to operate on the original graph identity.
func (s *Inspection) KnowledgeEditorial(ctx context.Context, req GraphPageRequest) (DocumentResult[knowledge.EditorialPage], error) {
	if err := s.require(graphReadCapabilities | ReadEditorial); err != nil {
		return DocumentResult[knowledge.EditorialPage]{}, err
	}
	if len(req.Snapshot) != 64 || len(req.GraphDigest) != 64 || req.Offset < 0 || req.Limit < 1 || req.Limit > knowledge.MaxEditorialPage {
		return DocumentResult[knowledge.EditorialPage]{}, ErrInvalidPage
	}
	return graphQuery(ctx, s, req.Snapshot, func(ctx context.Context, p *knowledge.Projection) (knowledge.EditorialPage, error) {
		if req.GraphDigest != p.Graph.Digest() {
			return knowledge.EditorialPage{}, ErrStaleCursor
		}
		current := evidence.Result{Status: "current", ReceiptSHA256: p.Graph.Scope().Snapshot}
		raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, "editorial.json", current, knowledge.MaxProjectionInputBytes)
		if err != nil {
			return knowledge.EditorialPage{}, err
		}
		overlay, err := p.Editorial(ctx, graphReportInput(raw))
		if err != nil {
			return knowledge.EditorialPage{}, graphRequestError(err)
		}
		page, err := overlay.Page(ctx, req.Offset, req.Limit)
		return page, graphRequestError(err)
	})
}
