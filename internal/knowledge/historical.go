package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

// HistoricalInput is an operator-supplied archive, not an agent-selected
// path. Publication and edition must come from a trusted binding. The
// expected receipt digest must be pinned independently of the archive.
type HistoricalInput struct {
	Publication  string
	Edition      string
	Receipt      ReportInput
	Plan         ReportInput
	Document     ReportInput
	Concepts     ReportInput
	Dependencies ReportInput
}

// HistoricalProjection only establishes integrity of the supplied reports
// against the pinned receipt and plan. It does not re-read historical inputs,
// check other artifacts, establish authenticity or assert current evidence.
type HistoricalProjection struct {
	graph      *Graph
	planDigest string
}

func (h *HistoricalProjection) GraphDigest() string { return h.graph.Digest() }

func decodeArchive[T any](in ReportInput, limit int) (T, error) {
	var result T
	if len(in.Bytes) > limit {
		return result, ErrLimit
	}
	if err := checkedReport(in); err != nil {
		return result, err
	}
	d := json.NewDecoder(bytes.NewReader(in.Bytes))
	d.DisallowUnknownFields()
	if err := d.Decode(&result); err != nil {
		return result, fmt.Errorf("%w: archive JSON", ErrInvalid)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return result, ErrInvalid
	}
	return result, nil
}

func ProjectHistorical(ctx context.Context, in HistoricalInput) (*HistoricalProjection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	scope := Scope{Publication: in.Publication, Edition: in.Edition, Snapshot: in.Receipt.SHA256}
	if !validScope(scope) {
		return nil, ErrInvalid
	}
	receipt, err := decodeArchive[evidence.Receipt](in.Receipt, 8<<20)
	if err != nil {
		return nil, err
	}
	plan, err := decodeArchive[evidence.Plan](in.Plan, 1<<20)
	if err != nil {
		return nil, err
	}
	if receipt.SchemaVersion != 1 || plan.SchemaVersion != 1 ||
		receipt.Edition != in.Edition || plan.Edition != in.Edition ||
		receipt.PlanSHA256 != in.Plan.SHA256 || receipt.ExitCode == nil ||
		*receipt.ExitCode != 0 || receipt.Failure != "" ||
		receipt.Inputs == nil || receipt.Artifacts == nil ||
		len(plan.Inputs) == 0 || len(plan.Required) == 0 || len(plan.Command) == 0 ||
		!reflect.DeepEqual(plan.Command, receipt.Command) {
		return nil, ErrInvalid
	}
	if len(receipt.Inputs) > 100000 || len(receipt.Artifacts) > 100000 {
		return nil, ErrLimit
	}
	for _, entries := range []map[string]string{receipt.Inputs, receipt.Artifacts} {
		for name, sha := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !validation.ValidDependencyLabel(name) || (!digest(sha) && sha != "directory" && sha != "absent") {
				return nil, ErrInvalid
			}
		}
	}
	seen := map[string]bool{}
	for _, name := range append(append([]string{}, plan.Inputs...), plan.Optional...) {
		if seen[name] || !validation.ValidDependencyLabel(name) || receipt.Inputs[name] == "" {
			return nil, ErrInvalid
		}
		seen[name] = true
	}
	for _, name := range plan.Inputs {
		if receipt.Inputs[name] == "absent" {
			return nil, ErrInvalid
		}
	}
	for _, name := range plan.Required {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !validation.ValidDependencyLabel(name) || !digest(receipt.Artifacts[name]) ||
			receipt.Artifacts[name] == "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
			return nil, ErrInvalid
		}
	}
	for name, report := range map[string]ReportInput{
		"document.json": in.Document, "concepts.json": in.Concepts, "dependency-graph.json": in.Dependencies,
	} {
		if receipt.Artifacts[name] != report.SHA256 {
			return nil, fmt.Errorf("%w: archived report identity", ErrInvalid)
		}
	}
	projection := ProjectionInput{Scope: scope, Document: in.Document, Concepts: in.Concepts, Dependencies: in.Dependencies, Release: true}
	p, err := Project(ctx, projection)
	if errors.Is(err, ErrInvalid) {
		projection.Release = false
		p, err = Project(ctx, projection)
	}
	if err != nil {
		return nil, err
	}
	return &HistoricalProjection{graph: p.Graph, planDigest: in.Plan.SHA256}, ctx.Err()
}

type HistoricalComparison struct {
	Status     string      `json:"status"`
	BeforePlan string      `json:"before_plan_sha256"`
	AfterPlan  string      `json:"after_plan_sha256"`
	Comparison *Comparison `json:"comparison"`
}

// CompareHistorical is deliberately not a current-evidence query. It is
// limited to base projections from two independently pinned archives.
func CompareHistorical(ctx context.Context, before, after *HistoricalProjection, q CompareRequest) (*HistoricalComparison, error) {
	if before == nil || after == nil || before.graph == nil || after.graph == nil {
		return nil, ErrInvalid
	}
	c, err := Compare(ctx, before.graph, after.graph, q)
	if err != nil {
		return nil, err
	}
	r := &HistoricalComparison{Status: "historical_reports_only", BeforePlan: before.planDigest, AfterPlan: after.planDigest, Comparison: c}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if len(raw) > q.Bytes {
		return nil, ErrLimit
	}
	return r, ctx.Err()
}
