package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/readiness"
)

// QueryRequest is the shared read-only dispatch contract. It contains no
// workspace roots, file paths, commands, environment or write parameters.
type QueryRequest struct {
	Operation      string `json:"operation"`
	Snapshot       string `json:"snapshot,omitempty"`
	Offset         int    `json:"offset,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Cursor         string `json:"cursor,omitempty"`
	Filter         string `json:"filter,omitempty"`
	Query          string `json:"query,omitempty"`
	NodeIndex      *int   `json:"node_index,omitempty"`
	GraphDigest    string `json:"graph_digest,omitempty"`
	StartKind      string `json:"start_kind,omitempty"`
	StartNamespace string `json:"start_namespace,omitempty"`
	StartKey       string `json:"start_key,omitempty"`
	Direction      string `json:"direction,omitempty"`
	Predicate      string `json:"predicate,omitempty"`
	MaxEdges       int    `json:"max_edges,omitempty"`
	MaxHops        *int   `json:"max_hops,omitempty"`
	MaxBytes       int    `json:"max_bytes,omitempty"`
}

const MaxQueryResponseBytes = 8 << 20
const MaxQueryRequestBytes = 8 << 10

// DecodeQueryRequest rejects unknown/duplicate fields, null values, trailing JSON and oversized
// requests before they reach the shared dispatcher.
func DecodeQueryRequest(data []byte) (QueryRequest, error) {
	var req QueryRequest
	if len(data) > MaxQueryRequestBytes {
		return req, ErrRequestLimit
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return QueryRequest{}, ErrInvalidPage
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] != nil {
			return QueryRequest{}, ErrInvalidPage
		}
		switch key {
		case "operation", "snapshot", "offset", "limit", "cursor", "filter", "query", "node_index", "graph_digest", "start_kind", "start_namespace", "start_key", "direction", "predicate", "max_edges", "max_hops", "max_bytes":
		default:
			return QueryRequest{}, ErrInvalidPage
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return QueryRequest{}, ErrInvalidPage
		}
		fields[key] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return QueryRequest{}, ErrInvalidPage
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return QueryRequest{}, ErrInvalidPage
	}
	if err := json.Unmarshal(data, &req); err != nil || req.Operation == "" {
		return QueryRequest{}, ErrInvalidPage
	}
	return req, nil
}

// QueryResult wraps the same typed projections consumed by the CLI.
// Payload is JSON data, not an instruction or an arbitrary file response.
type QueryResult struct {
	SchemaVersion int             `json:"schema_version"`
	Operation     string          `json:"operation"`
	Status        string          `json:"status"`
	Evidence      evidence.Result `json:"evidence"`
	Artifacts     []string        `json:"artifacts"`
	Payload       json.RawMessage `json:"payload"`
}

// Query dispatches only the registered read operations and centralizes their
// argument rules. The CLI preserves its existing payload-only output.
func (s *Inspection) Query(ctx context.Context, req QueryRequest) (QueryResult, error) {
	if err := ctx.Err(); err != nil {
		return QueryResult{}, err
	}
	if len(req.Operation) > 32 || len(req.Snapshot) > 64 || len(req.Cursor) > 80 || len(req.Filter) > 256 || len(req.Query) > 256 || req.Limit < 0 || req.Limit > MaxSectionPage {
		return QueryResult{}, ErrInvalidPage
	}
	node := -1
	if req.NodeIndex != nil {
		node = *req.NodeIndex
		if node < 0 {
			return QueryResult{}, ErrInvalidPage
		}
	}
	graphArgs := req.GraphDigest != "" || req.StartKind != "" || req.StartNamespace != "" || req.StartKey != "" || req.Direction != "" || req.Predicate != "" || req.MaxEdges != 0 || req.MaxHops != nil || req.MaxBytes != 0
	if graphArgs && !isGraphOperation(req.Operation) {
		return QueryResult{}, ErrInvalidPage
	}
	var err error
	var result any
	var status string
	rr := ReportRequest{Limit: req.Limit, Cursor: req.Cursor, Filter: req.Filter}
	switch req.Operation {
	case "knowledge-overview", "knowledge-nodes", "knowledge-neighborhood", "knowledge-impact", "knowledge-atlas", "knowledge-coverage", "knowledge-editorial":
		result, status, err = s.dispatchKnowledge(ctx, req)
	case "evidence":
		if req.Snapshot != "" || req.Offset != 0 || req.Cursor != "" || req.Filter != "" || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.EvidenceStatus(ctx)
		result, status, err = r, r.Status, e
	case "quality":
		if req.Snapshot != "" || req.Offset != 0 || req.Cursor != "" || req.Filter != "" || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.QualitySummary(ctx)
		if r.Evidence != nil {
			status = r.Evidence.Status
		}
		result, err = r, e
	case "sections":
		if req.Filter != "" || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.ListSections(ctx, SectionRequest{Snapshot: req.Snapshot, Offset: req.Offset, Limit: req.Limit, Cursor: req.Cursor})
		result, status, err = r, r.Status, e
	case "readiness":
		if req.Snapshot != "" || req.Offset != 0 || req.Cursor != "" || req.Filter != "" || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.ReleaseReadiness(ctx)
		result, status, err = r, r.Status, e
	case "overview":
		if req.Snapshot != "" || req.Offset != 0 || req.Cursor != "" || req.Filter != "" || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.BookOverview(ctx)
		result, status, err = r, r.Status, e
	case "section":
		if req.Offset != 0 || req.Filter != "" || req.Query != "" {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.SectionContent(ctx, ContentRequest{Snapshot: req.Snapshot, NodeIndex: node, Limit: req.Limit, Cursor: req.Cursor})
		result, status, err = r, r.Status, e
	case "pdf-preview":
		if req.Offset != 0 || req.Query != "" || req.Cursor != "" || node < 1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.ReadPreview(ctx, req.Snapshot, req.Filter, node)
		result, status, err = r, r.Status, e
	case "section-reference":
		if req.Offset != 0 || req.Query != "" || req.Cursor != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.ResolveSection(ctx, req.Snapshot, req.Filter)
		result, status, err = r, r.Status, e
	case "section-readiness":
		if req.Offset != 0 || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.SectionReadiness(ctx, SectionReadinessRequest{Snapshot: req.Snapshot, Filter: req.Filter, Limit: req.Limit, Cursor: req.Cursor})
		result, status, err = r, r.Status, e
	case "references":
		if req.Offset != 0 || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.References(ctx, ReferenceRequest{Snapshot: req.Snapshot, Filter: req.Filter, Limit: req.Limit, Cursor: req.Cursor})
		result, status, err = r, r.Status, e
	case "search":
		if req.Snapshot != "" || req.Offset != 0 || req.Filter != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		r, e := s.Search(ctx, SearchRequest{Query: req.Query, Limit: req.Limit, Cursor: req.Cursor})
		result, status, err = r, r.Status, e
	default:
		if req.Snapshot != "" || req.Offset != 0 || req.Query != "" || node != -1 {
			return QueryResult{}, ErrInvalidPage
		}
		switch req.Operation {
		case "pdf-index":
			r, e := s.PrintIndex(ctx, rr)
			result, status, err = r, r.Status, e
		case "pdf-destinations":
			r, e := s.PDFDestinations(ctx, rr)
			result, status, err = r, r.Status, e
		case "pdf-comparison":
			r, e := s.EditionPages(ctx, rr)
			result, status, err = r, r.Status, e
		case "diagnostics":
			r, e := s.Diagnostics(ctx, rr)
			result, status, err = r, r.Status, e
		case "concepts":
			r, e := s.Concepts(ctx, rr)
			result, status, err = r, r.Status, e
		case "concept-edges":
			r, e := s.ConceptEdges(ctx, rr)
			result, status, err = r, r.Status, e
		case "concept-layers":
			r, e := s.ConceptLayers(ctx, rr)
			result, status, err = r, r.Status, e
		case "concept-findings":
			r, e := s.ConceptFindings(ctx, rr)
			result, status, err = r, r.Status, e
		case "editorial-registry":
			r, e := s.EditorialRegistry(ctx, rr)
			result, status, err = r, r.Status, e
		case "coverage-search":
			r, e := s.SearchCoverage(ctx, rr)
			result, status, err = r, r.Status, e
		case "dependency-edges":
			r, e := s.DependencyEdges(ctx, rr)
			result, status, err = r, r.Status, e
		case "coverage":
			r, e := s.APICoverage(ctx, rr)
			result, status, err = r, r.Status, e
		case "dependency-impact":
			r, e := s.DependencyImpact(ctx, rr)
			result, status, err = r, r.Status, e
		case "dependencies":
			r, e := s.Dependencies(ctx, rr)
			result, status, err = r, r.Status, e
		case "editorial":
			r, e := s.EditorialFindings(ctx, rr)
			result, status, err = r, r.Status, e
		default:
			return QueryResult{}, ErrInvalidPage
		}
	}
	if err != nil {
		return QueryResult{}, err
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return QueryResult{}, err
	}
	if len(payload) > MaxQueryResponseBytes {
		return QueryResult{}, ErrResponseLimit
	}
	var metadata struct {
		Evidence *evidence.Result `json:"evidence"`
	}
	if req.Operation == "evidence" {
		e := result.(evidence.Result)
		metadata.Evidence = &e
	} else if err := json.Unmarshal(payload, &metadata); err != nil {
		return QueryResult{}, err
	}
	if metadata.Evidence == nil {
		return QueryResult{}, ErrUnavailable
	}
	r := QueryResult{SchemaVersion: 1, Operation: req.Operation, Status: status, Evidence: *metadata.Evidence, Artifacts: []string{}, Payload: payload}
	if status == "current" {
		switch req.Operation {
		case "knowledge-editorial":
			r.Artifacts = append(r.Artifacts, "document.json", "concepts.json", "dependency-graph.json", "editorial.json")
		case "knowledge-coverage":
			r.Artifacts = append(r.Artifacts, "document.json", "concepts.json", "dependency-graph.json", "coverage.json")
		case "knowledge-overview", "knowledge-nodes", "knowledge-neighborhood", "knowledge-impact", "knowledge-atlas":
			r.Artifacts = append(r.Artifacts, "document.json", "concepts.json", "dependency-graph.json")
		case "sections", "overview", "section", "search", "section-reference", "references":
			r.Artifacts = append(r.Artifacts, "document.json")
		case "section-readiness":
			// Optional reports are listed only when the receipt recorded them.
			r.Artifacts = append(r.Artifacts, "document.json")
			if p, ok := result.(DocumentResult[SectionReadinessPage]); ok && p.Data != nil {
				if p.Data.Sources.Coverage != readiness.NotRun {
					r.Artifacts = append(r.Artifacts, "coverage.json")
				}
				if p.Data.Sources.Claims != readiness.NotRun {
					r.Artifacts = append(r.Artifacts, "editorial.json")
				}
				if p.Data.Sources.Diagnostics != readiness.NotRun {
					r.Artifacts = append(r.Artifacts, "diagnostics.json")
				}
				if p.Data.Sources.Reviews != "" {
					r.Artifacts = append(r.Artifacts, "reviews.json")
				}
			}
		case "pdf-preview":
			editions := []string{req.Filter}
			if req.Filter == "both" {
				editions = []string{"light", "dark"}
			}
			for _, edition := range editions {
				r.Artifacts = append(r.Artifacts, "pdf-"+edition+".json", edition+"/book.pdf", edition+"/preview.json", fmt.Sprintf("%s/preview/page-%d.png", edition, node))
			}
		case "pdf-index", "pdf-destinations":
			r.Artifacts = append(r.Artifacts, "pdf-"+req.Filter+".json", req.Filter+"/book.pdf")
		case "pdf-comparison":
			r.Artifacts = append(r.Artifacts, "edition-comparison.json", "light/book.pdf", "dark/book.pdf")
		case "diagnostics", "editorial":
			r.Artifacts = append(r.Artifacts, "diagnostics.json")
		case "concepts", "concept-edges", "concept-layers", "concept-findings":
			r.Artifacts = append(r.Artifacts, "concepts.json")
		case "coverage", "coverage-search":
			r.Artifacts = append(r.Artifacts, "coverage.json")
		case "dependencies":
			r.Artifacts = append(r.Artifacts, "dependencies.json")
		case "dependency-impact", "dependency-edges":
			r.Artifacts = append(r.Artifacts, "dependency-graph.json")
		case "editorial-registry":
			r.Artifacts = append(r.Artifacts, "editorial.json")
		}
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		return QueryResult{}, err
	}
	if len(encoded) > MaxQueryResponseBytes {
		return QueryResult{}, ErrResponseLimit
	}
	if err := ctx.Err(); err != nil {
		return QueryResult{}, err
	}
	return r, nil
}
