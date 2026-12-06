package service

import (
	"context"
	"errors"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

// DocumentResult carries snapshot identity and suppresses data when unavailable
// or non-current. Data is a query projection, never a new verification result.
type DocumentResult[T any] struct {
	SchemaVersion int             `json:"schema_version"`
	Evidence      evidence.Result `json:"evidence"`
	Status        string          `json:"status"`
	Data          *T              `json:"data,omitempty"`
}

func documentQuery[T any](ctx context.Context, s *Inspection, cap Capability, snapshot string, project func(context.Context, document.Document, string) (T, error)) (result DocumentResult[T], err error) {
	return documentQueryEvidence(ctx, s, cap, snapshot, func(ctx context.Context, d document.Document, e evidence.Result) (T, error) {
		return project(ctx, d, e.ReceiptSHA256)
	})
}

// documentQueryEvidence is documentQuery for projections that also need the
// verified receipt identity, such as its edition.
func documentQueryEvidence[T any](ctx context.Context, s *Inspection, cap Capability, snapshot string, project func(context.Context, document.Document, evidence.Result) (T, error)) (result DocumentResult[T], err error) {
	if err := s.require(cap); err != nil {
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
	raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, "document.json", first, document.MaxSnapshotBytes)
	if errors.Is(err, evidence.ErrArtifactMissing) {
		result.Status = "unavailable"
		return result, nil
	}
	if err != nil {
		return DocumentResult[T]{}, err
	}
	doc, err := document.Decode(raw)
	if err != nil {
		return DocumentResult[T]{}, err
	}
	if doc.Parser == nil {
		return DocumentResult[T]{}, ErrUnavailable
	}
	data, err := project(ctx, doc, first)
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
			second.Findings = append(second.Findings, "receipt changed while inspecting document")
		}
		return DocumentResult[T]{SchemaVersion: 1, Evidence: second, Status: second.Status}, nil
	}
	result.Data = &data
	return result, nil
}

type Overview struct {
	Entry           string          `json:"entry"`
	Format          string          `json:"format"`
	Parser          document.Parser `json:"parser"`
	Nodes           int             `json:"nodes"`
	Sections        int             `json:"sections"`
	Includes        int             `json:"includes"`
	MissingOptional int             `json:"missing_optional"`
	Capabilities    []string        `json:"capabilities"`
}

// BookOverview reports only the fixed, receipt-bound entry. The evidence
// envelope reports the declared plan edition, not an inferred edition list.
func (s *Inspection) BookOverview(ctx context.Context) (DocumentResult[Overview], error) {
	return documentQuery(ctx, s, ReadOverview, "", func(ctx context.Context, d document.Document, _ string) (Overview, error) {
		for _, field := range []string{d.Entry, d.Format, d.Parser.Name, d.Parser.Version} {
			if len(field) > maxSectionField {
				return Overview{}, ErrResponseLimit
			}
		}
		r := Overview{
			Entry:           d.Entry,
			Format:          d.Format,
			Parser:          *d.Parser,
			Nodes:           len(d.Nodes),
			Includes:        len(d.Includes),
			MissingOptional: len(d.MissingOptional),
			Capabilities:    []string{},
		}
		for _, n := range d.Nodes {
			if err := ctx.Err(); err != nil {
				return Overview{}, err
			}
			if n.Kind == "section" {
				r.Sections++
			}
		}
		for _, cap := range []struct {
			flag Capability
			name string
		}{
			{ReadEvidence, "read_evidence"},
			{ReadQuality, "read_quality"},
			{ReadSections, "read_sections"},
			{ReadDiagnostics, "read_diagnostics"},
			{ReadConcepts, "read_concepts"},
			{ReadCoverage, "read_coverage"},
			{ReadOverview, "read_overview"},
			{ReadContent, "read_content"},
			{ReadSearch, "read_search"},
			{ReadDependencies, "read_dependencies"},
			{ReadConceptGraph, "read_concept_graph"},
			{ReadEditorial, "read_editorial"},
			{ReadRendered, "read_rendered"},
			{ReadRasterPreview, "read_raster_preview"},
		} {
			if s.allowed&cap.flag != 0 {
				r.Capabilities = append(r.Capabilities, cap.name)
			}
		}
		return r, nil
	})
}
