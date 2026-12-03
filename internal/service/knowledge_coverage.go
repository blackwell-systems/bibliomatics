package service

import (
	"context"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
)

// KnowledgeCoverage is deliberately separate from existing graph grants.
// The overlay is receipt-bound and carries its own digest; base queries
// continue to operate on the original graph identity.
func (s *Inspection) KnowledgeCoverage(ctx context.Context, req GraphPageRequest) (DocumentResult[knowledge.CoveragePage], error) {
	if err := s.require(graphReadCapabilities | ReadCoverage); err != nil {
		return DocumentResult[knowledge.CoveragePage]{}, err
	}
	if len(req.Snapshot) != 64 || len(req.GraphDigest) != 64 || req.Offset < 0 || req.Limit < 1 || req.Limit > knowledge.MaxCoveragePage {
		return DocumentResult[knowledge.CoveragePage]{}, ErrInvalidPage
	}
	return graphQuery(ctx, s, req.Snapshot, func(ctx context.Context, p *knowledge.Projection) (knowledge.CoveragePage, error) {
		if req.GraphDigest != p.Graph.Digest() {
			return knowledge.CoveragePage{}, ErrStaleCursor
		}
		current := evidence.Result{Status: "current", ReceiptSHA256: p.Graph.Scope().Snapshot}
		raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, "coverage.json", current, knowledge.MaxProjectionInputBytes)
		if err != nil {
			return knowledge.CoveragePage{}, err
		}
		overlay, err := p.Coverage(ctx, graphReportInput(raw))
		if err != nil {
			return knowledge.CoveragePage{}, graphRequestError(err)
		}
		page, err := overlay.Page(ctx, req.Offset, req.Limit)
		return page, graphRequestError(err)
	})
}
