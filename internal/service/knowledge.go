package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
)

// Graph reads combine the existing document, concept and dependency read
// capabilities. They do not broaden an operator's allowlist.
const graphReadCapabilities = ReadEvidence | ReadSections | ReadConcepts | ReadConceptGraph | ReadDependencies

type GraphOverview struct {
	Scope                    knowledge.Scope `json:"scope"`
	GraphDigest              string          `json:"graph_digest"`
	Entry                    string          `json:"entry"`
	Nodes                    int             `json:"nodes"`
	Edges                    int             `json:"edges"`
	Coverage                 string          `json:"coverage"`
	ConceptFindings          int             `json:"concept_findings"`
	DocumentFindings         int             `json:"document_findings"`
	IncludeEvidenceAvailable bool            `json:"include_evidence_available"`
	UnresolvedDefinitions    int             `json:"unresolved_definitions"`
	UnresolvedPrerequisites  int             `json:"unresolved_prerequisites"`
	UnprojectedReferences    int             `json:"unprojected_references"`
	UnprojectedConceptEvents int             `json:"unprojected_concept_events"`
}

type GraphPageRequest struct {
	Snapshot    string
	GraphDigest string
	Offset      int
	Limit       int
}

func graphReportInput(raw []byte) knowledge.ReportInput {
	sum := sha256.Sum256(raw)
	return knowledge.ReportInput{Bytes: raw, SHA256: hex.EncodeToString(sum[:])}
}

// graphQuery is internal typed service infrastructure, not a transport
// endpoint. The receipt is checked before and after interpretation. Graph
// scope is a local binding identifier, not a globally durable publication ID.
func graphQuery[T any](ctx context.Context, s *Inspection, snapshot string, project func(context.Context, *knowledge.Projection) (T, error)) (result DocumentResult[T], err error) {
	if err := s.require(graphReadCapabilities); err != nil {
		return result, err
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = DocumentResult[T]{}, canceled
		}
	}()
	first, err := s.EvidenceStatus(ctx)
	if err != nil {
		return result, err
	}
	result = DocumentResult[T]{SchemaVersion: 1, Evidence: first, Status: first.Status}
	if first.Status != "current" {
		return result, nil
	}
	if snapshot != "" && snapshot != first.ReceiptSHA256 {
		return DocumentResult[T]{}, ErrStaleCursor
	}
	binding := sha256.Sum256([]byte(string(s.root) + "\x00" + s.plan))
	in := knowledge.ProjectionInput{
		Scope: knowledge.Scope{
			Publication: hex.EncodeToString(binding[:]), Edition: first.Edition, Snapshot: first.ReceiptSHA256,
		},
		Release: true,
	}
	remaining := int64(knowledge.MaxProjectionInputBytes)
	for _, item := range []struct {
		name string
		dst  *knowledge.ReportInput
	}{
		{"document.json", &in.Document},
		{"concepts.json", &in.Concepts},
		{"dependency-graph.json", &in.Dependencies},
	} {
		if remaining <= 0 {
			return DocumentResult[T]{}, ErrResponseLimit
		}
		raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, item.name, first, remaining)
		if errors.Is(err, evidence.ErrArtifactMissing) {
			result.Status = "unavailable"
			return result, nil
		}
		if err != nil {
			return DocumentResult[T]{}, err
		}
		remaining -= int64(len(raw))
		*item.dst = graphReportInput(raw)
	}
	p, err := knowledge.Project(ctx, in)
	// Existing standalone concept reports may have been produced without
	// --release. Require exact analyzer replay under one of those modes,
	// never infer release approval from the accepted mode.
	if errors.Is(err, knowledge.ErrInvalid) {
		in.Release = false
		p, err = knowledge.Project(ctx, in)
	}
	if errors.Is(err, knowledge.ErrLimit) {
		return DocumentResult[T]{}, ErrResponseLimit
	}
	if err != nil {
		return DocumentResult[T]{}, fmt.Errorf("graph projection: %w", err)
	}
	data, err := project(ctx, p)
	if err != nil {
		return DocumentResult[T]{}, err
	}
	second, err := s.EvidenceStatus(ctx)
	if err != nil {
		return DocumentResult[T]{}, err
	}
	if second.Status != "current" || second.ReceiptSHA256 != first.ReceiptSHA256 {
		if second.Status == "current" {
			second.Status = "stale"
			second.Findings = append(second.Findings, "receipt changed while inspecting knowledge graph")
		}
		return DocumentResult[T]{SchemaVersion: 1, Evidence: second, Status: second.Status}, nil
	}
	result.Data = &data
	raw, err := json.Marshal(result)
	if err != nil {
		return DocumentResult[T]{}, err
	}
	if len(raw) > MaxQueryResponseBytes {
		return DocumentResult[T]{}, ErrResponseLimit
	}
	return result, nil
}

func graphRequestError(err error) error {
	switch {
	case errors.Is(err, knowledge.ErrLimit):
		return ErrResponseLimit
	case errors.Is(err, knowledge.ErrInvalid), errors.Is(err, knowledge.ErrNotFound):
		return ErrInvalidPage
	default:
		return err
	}
}

func (s *Inspection) KnowledgeOverview(ctx context.Context) (DocumentResult[GraphOverview], error) {
	return graphQuery(ctx, s, "", func(_ context.Context, p *knowledge.Projection) (GraphOverview, error) {
		n, e := p.Graph.Counts()
		return GraphOverview{
			Scope: p.Graph.Scope(), GraphDigest: p.Graph.Digest(), Entry: p.Entry, Nodes: n, Edges: e,
			Coverage:        "single_entry_projection_with_configured_dependencies",
			ConceptFindings: len(p.ConceptFindings), DocumentFindings: len(p.DocumentFindings),
			IncludeEvidenceAvailable: p.IncludeEvidenceAvailable, UnresolvedDefinitions: len(p.UnprojectedDefinitionIDs),
			UnresolvedPrerequisites: p.UnprojectedPrerequisites, UnprojectedReferences: p.UnprojectedCrossReferences,
			UnprojectedConceptEvents: p.UnprojectedConceptEvents,
		}, nil
	})
}

func (s *Inspection) KnowledgeNodes(ctx context.Context, req GraphPageRequest) (DocumentResult[knowledge.NodeIDPage], error) {
	if err := s.require(graphReadCapabilities); err != nil {
		return DocumentResult[knowledge.NodeIDPage]{}, err
	}
	if len(req.Snapshot) != 64 || len(req.GraphDigest) != 64 || req.Offset < 0 || req.Limit < 1 || req.Limit > knowledge.MaxNodeIDPage {
		return DocumentResult[knowledge.NodeIDPage]{}, ErrInvalidPage
	}
	return graphQuery(ctx, s, req.Snapshot, func(ctx context.Context, p *knowledge.Projection) (knowledge.NodeIDPage, error) {
		if req.GraphDigest != p.Graph.Digest() {
			return knowledge.NodeIDPage{}, ErrStaleCursor
		}
		data, err := p.Graph.PageNodeIDs(ctx, req.GraphDigest, req.Offset, req.Limit)
		return data, graphRequestError(err)
	})
}

func (s *Inspection) KnowledgeNeighborhood(ctx context.Context, snapshot string, req knowledge.Traversal) (DocumentResult[knowledge.Neighborhood], error) {
	if err := s.require(graphReadCapabilities); err != nil {
		return DocumentResult[knowledge.Neighborhood]{}, err
	}
	if len(snapshot) != 64 || len(req.GraphDigest) != 64 {
		return DocumentResult[knowledge.Neighborhood]{}, ErrInvalidPage
	}
	return graphQuery(ctx, s, snapshot, func(ctx context.Context, p *knowledge.Projection) (knowledge.Neighborhood, error) {
		if req.GraphDigest != p.Graph.Digest() {
			return knowledge.Neighborhood{}, ErrStaleCursor
		}
		data, err := p.Graph.Traverse(ctx, req)
		if err != nil {
			return knowledge.Neighborhood{}, graphRequestError(err)
		}
		return *data, nil
	})
}

func (s *Inspection) KnowledgeImpact(ctx context.Context, snapshot, graphDigest string, changed []string) (DocumentResult[knowledge.Impact], error) {
	if err := s.require(graphReadCapabilities); err != nil {
		return DocumentResult[knowledge.Impact]{}, err
	}
	if len(snapshot) != 64 || len(graphDigest) != 64 || len(changed) > knowledge.MaxChangedFiles {
		return DocumentResult[knowledge.Impact]{}, ErrInvalidPage
	}
	return graphQuery(ctx, s, snapshot, func(ctx context.Context, p *knowledge.Projection) (knowledge.Impact, error) {
		if graphDigest != p.Graph.Digest() {
			return knowledge.Impact{}, ErrStaleCursor
		}
		data, err := p.AffectedEntries(ctx, graphDigest, changed)
		if err != nil {
			return knowledge.Impact{}, graphRequestError(err)
		}
		return *data, nil
	})
}
