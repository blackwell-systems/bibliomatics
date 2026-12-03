package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/blackwell-systems/technical-book-toolkit/internal/concepts"
	"github.com/blackwell-systems/technical-book-toolkit/internal/inventory"
	"github.com/blackwell-systems/technical-book-toolkit/internal/policy"
)

// Diagnostic excludes the potentially large source excerpt from policy.Row.
// The original finding message and fingerprint retain their report meaning.
type Diagnostic struct {
	Rule        string          `json:"rule"`
	Severity    policy.Severity `json:"severity"`
	Where       string          `json:"where"`
	Message     string          `json:"message"`
	Anchor      string          `json:"anchor"`
	Fingerprint string          `json:"fingerprint"`
	Disposition string          `json:"disposition"`
}

func decodeDiagnostics(data []byte) ([]Diagnostic, error) {
	var r policy.Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	if r.SchemaVersion != 1 || r.Profile == "" || r.PolicySignature == "" || r.CheckScope == nil || r.Diagnostics == nil || r.StaleBaseline == nil {
		return nil, fmt.Errorf("invalid diagnostic report")
	}
	rows := make([]Diagnostic, 0, len(r.Diagnostics))
	blocking := len(r.StaleBaseline)
	for _, row := range r.Diagnostics {
		if row.Rule == "" || row.Fingerprint != row.Diagnostic.Fingerprint() || (row.Severity != policy.Error && row.Severity != policy.Warning) {
			return nil, fmt.Errorf("invalid diagnostic row")
		}
		switch row.Disposition {
		case "blocking":
			blocking++
		case "warning", "baseline":
		default:
			return nil, fmt.Errorf("invalid diagnostic disposition")
		}
		rows = append(rows, Diagnostic{Rule: row.Rule, Severity: row.Severity, Where: row.Where, Message: row.Message, Anchor: row.Anchor, Fingerprint: row.Fingerprint, Disposition: row.Disposition})
	}
	if blocking != r.Blocking {
		return nil, fmt.Errorf("inconsistent diagnostic accounting")
	}
	return rows, nil
}

// Diagnostics filters by exact disposition. Stale baseline entries are not
// diagnostic rows; the quality summary accounts for those separately.
func (s *Inspection) Diagnostics(ctx context.Context, req ReportRequest) (ReportPage[Diagnostic], error) {
	if err := s.require(ReadDiagnostics); err != nil {
		return ReportPage[Diagnostic]{}, err
	}
	switch req.Filter {
	case "", "blocking", "warning", "baseline":
	default:
		return ReportPage[Diagnostic]{}, ErrInvalidPage
	}
	return reportPage(ctx, s, req, "diagnostics.json", decodeDiagnostics, func(row Diagnostic) bool {
		return req.Filter == "" || row.Disposition == req.Filter
	})
}

func decodeCoverage(data []byte) ([]inventory.Row, error) {
	r, err := inventory.DecodeReport(data)
	if err != nil {
		return nil, err
	}
	return r.Rows, nil
}

// APICoverage filters existing declarations by exact coverage status.
// A current receipt says nothing about whether coverage is complete.
func (s *Inspection) APICoverage(ctx context.Context, req ReportRequest) (ReportPage[inventory.Row], error) {
	if err := s.require(ReadCoverage); err != nil {
		return ReportPage[inventory.Row]{}, err
	}
	switch req.Filter {
	case "", "unplanned", "planned", "drafted", "reviewed", "complete", "excluded", "invalid":
	default:
		return ReportPage[inventory.Row]{}, ErrInvalidPage
	}
	return reportPage(ctx, s, req, "coverage.json", decodeCoverage, func(row inventory.Row) bool {
		return req.Filter == "" || row.Status == req.Filter
	})
}

func decodeConceptReport(data []byte) (concepts.Report, error) {
	var r concepts.Report
	if err := json.Unmarshal(data, &r); err != nil {
		return concepts.Report{}, err
	}
	if r.SchemaVersion != 1 || r.Vertices == nil || r.Edges == nil || r.Events == nil || r.Findings == nil || r.Layers == nil || r.Topological == nil {
		return concepts.Report{}, fmt.Errorf("invalid concept report")
	}
	if len(r.Vertices) > 100000 || len(r.Edges) > 500000 || len(r.Events) > 1000000 {
		return concepts.Report{}, fmt.Errorf("concept report exceeds structural limits")
	}
	return r, nil
}

func decodeConcepts(data []byte) ([]concepts.Vertex, error) {
	r, err := decodeConceptReport(data)
	return r.Vertices, err
}

// Concepts filters vertices by exact concept ID or lists all vertices.
// This is inspection of the recorded graph, not a fresh graph validation.
func (s *Inspection) Concepts(ctx context.Context, req ReportRequest) (ReportPage[concepts.Vertex], error) {
	if err := s.require(ReadConcepts); err != nil {
		return ReportPage[concepts.Vertex]{}, err
	}
	return reportPage(ctx, s, req, "concepts.json", decodeConcepts, func(row concepts.Vertex) bool {
		return req.Filter == "" || row.ID == req.Filter
	})
}

// ConceptEdges lists recorded directed prerequisite edges. A nonempty filter
// selects edges incident to that exact concept ID, not transitive closure.
func (s *Inspection) ConceptEdges(ctx context.Context, req ReportRequest) (ReportPage[concepts.Edge], error) {
	if err := s.require(ReadConceptGraph); err != nil {
		return ReportPage[concepts.Edge]{}, err
	}
	return reportPageFor(ctx, s, req, "concepts.json", "concept-edges", func(data []byte) ([]concepts.Edge, error) {
		r, err := decodeConceptReport(data)
		return r.Edges, err
	}, func(row concepts.Edge) bool {
		return req.Filter == "" || row.Prerequisite == req.Filter || row.Dependent == req.Filter
	})
}

// EditorialFindings selects recorded claims/findings rule diagnostics; it
// does not claim to enumerate raw editorial registry entries or approvals.
func (s *Inspection) EditorialFindings(ctx context.Context, req ReportRequest) (ReportPage[Diagnostic], error) {
	if err := s.require(ReadEditorial); err != nil {
		return ReportPage[Diagnostic]{}, err
	}
	switch req.Filter {
	case "", "claims", "findings":
	default:
		return ReportPage[Diagnostic]{}, ErrInvalidPage
	}
	return reportPageFor(ctx, s, req, "diagnostics.json", "editorial-findings", decodeDiagnostics, func(row Diagnostic) bool {
		return (row.Rule == "claims" || row.Rule == "findings") && (req.Filter == "" || row.Rule == req.Filter)
	})
}
