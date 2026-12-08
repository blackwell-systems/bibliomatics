package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/quality"
	"github.com/blackwell-systems/bibliomatics/internal/readiness"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

// ErrUnknownSection and ErrAmbiguousSection are invalid section filters.
var (
	ErrUnknownSection   = fmt.Errorf("%w: no section has that anchor", ErrInvalidPage)
	ErrAmbiguousSection = fmt.Errorf("%w: more than one section has that anchor", ErrInvalidPage)
)

// SectionReadinessCapabilities are the existing read grants the projection
// joins; no new capability is introduced.
const SectionReadinessCapabilities = ReadEvidence | ReadSections | ReadCoverage | ReadDiagnostics | ReadEditorial

// SectionReadinessRequest pages sections; Filter selects one exact section
// anchor. Totals, unattributed rows and book-level facts always describe the
// whole snapshot.
type SectionReadinessRequest struct {
	Snapshot string `json:"snapshot,omitempty"`
	Filter   string `json:"filter,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
}

// SectionReadinessPage reports recorded facts per section. It is not a
// readiness score, a review or an approval.
type SectionReadinessPage struct {
	Entry        string                 `json:"entry"`
	Sources      readiness.Sources      `json:"sources"`
	Totals       readiness.Totals       `json:"totals"`
	Matching     int                    `json:"matching"`
	Sections     []readiness.Section    `json:"sections"`
	NextCursor   string                 `json:"next_cursor,omitempty"`
	Unattributed readiness.Unattributed `json:"unattributed"`
	Book         readiness.Book         `json:"book"`
	// Stages are the book-level quality stages of the same receipt, such as
	// rendered PDF evidence. They are never copied into sections.
	StagesState string          `json:"stages_state"`
	Stages      []quality.Stage `json:"stages,omitempty"`
	Notice      string          `json:"notice"`
}

// readOptional reads a sealed report, mapping an absent artifact to nil.
func readOptional[T any](ctx context.Context, s *Inspection, e evidence.Result, name string, decode func([]byte) (T, error)) (*T, error) {
	raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, name, e, maxReportBytes)
	if errors.Is(err, evidence.ErrArtifactMissing) {
		return nil, nil
	}
	if errors.Is(err, evidence.ErrReadBudget) {
		return nil, ErrResponseLimit
	}
	if err != nil {
		return nil, err
	}
	v, err := decode(raw)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func decodeCoverageReport(raw []byte) (inventory.Report, error) { return inventory.DecodeReport(raw) }

// decodeReviewReport reads a recorded `reviews status` report strictly.
func decodeReviewReport(raw []byte) (validation.ReviewReport, error) {
	var r validation.ReviewReport
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, fmt.Errorf("invalid review report: %w", err)
	}
	if r.SchemaVersion != 1 {
		return r, fmt.Errorf("unsupported review report schema version %d", r.SchemaVersion)
	}
	return r, nil
}

func decodeEditorialReport(raw []byte) (validation.EditorialReport, error) {
	if _, err := decodeEditorial(raw); err != nil {
		return validation.EditorialReport{}, err
	}
	var r validation.EditorialReport
	err := json.Unmarshal(raw, &r)
	return r, err
}

func decodeDiagnosticsReport(raw []byte) (policy.Report, error) {
	if _, err := decodeDiagnostics(raw); err != nil {
		return policy.Report{}, err
	}
	var r policy.Report
	err := json.Unmarshal(raw, &r)
	return r, err
}

// SectionReadiness projects coverage, claims, findings, diagnostics and
// pending references of the current receipt onto its sections.
func (s *Inspection) SectionReadiness(ctx context.Context, req SectionReadinessRequest) (DocumentResult[SectionReadinessPage], error) {
	if err := s.require(SectionReadinessCapabilities); err != nil {
		return DocumentResult[SectionReadinessPage]{}, err
	}
	if len(req.Filter) > 256 || strings.ContainsAny(req.Filter, "\r\n\x00") {
		return DocumentResult[SectionReadinessPage]{}, ErrInvalidPage
	}
	limit, err := pageLimit(req.Limit)
	if err != nil {
		return DocumentResult[SectionReadinessPage]{}, err
	}
	got, start, err := parseSectionCursor(req.Cursor)
	if err != nil {
		return DocumentResult[SectionReadinessPage]{}, err
	}
	result, err := documentQueryEvidence(ctx, s, SectionReadinessCapabilities, req.Snapshot, func(ctx context.Context, d document.Document, e evidence.Result) (SectionReadinessPage, error) {
		key := reportCursorKey(e.ReceiptSHA256, "section-readiness", req.Filter)
		if got != "" && got != key {
			return SectionReadinessPage{}, ErrStaleCursor
		}
		in := readiness.Input{Document: d}
		if in.Coverage, err = readOptional(ctx, s, e, "coverage.json", decodeCoverageReport); err != nil {
			return SectionReadinessPage{}, err
		}
		if in.Editorial, err = readOptional(ctx, s, e, "editorial.json", decodeEditorialReport); err != nil {
			return SectionReadinessPage{}, err
		}
		if in.Diagnostics, err = readOptional(ctx, s, e, "diagnostics.json", decodeDiagnosticsReport); err != nil {
			return SectionReadinessPage{}, err
		}
		if in.Reviews, err = readOptional(ctx, s, e, "reviews.json", decodeReviewReport); err != nil {
			return SectionReadinessPage{}, err
		}
		r, err := readiness.Project(in)
		if err != nil {
			return SectionReadinessPage{}, err
		}
		selected := r.Sections
		if req.Filter != "" {
			selected = []readiness.Section{}
			for _, sec := range r.Sections {
				if sec.Anchor == req.Filter {
					selected = append(selected, sec)
				}
			}
			switch {
			case len(selected) == 0:
				return SectionReadinessPage{}, ErrUnknownSection
			case len(selected) > 1:
				return SectionReadinessPage{}, ErrAmbiguousSection
			}
		}
		page := SectionReadinessPage{Entry: r.Entry, Sources: r.Sources, Totals: r.Totals, Matching: len(selected), Sections: []readiness.Section{}, Unattributed: r.Unattributed, Book: r.Book, StagesState: "not-requested",
			Notice: "Recorded facts per section; not a readiness score, review or approval. Facts attach to the nearest enclosing section only."}
		if start > 0 && start >= len(selected) {
			return SectionReadinessPage{}, ErrInvalidPage
		}
		for i := start; i < len(selected); i++ {
			if err := ctx.Err(); err != nil {
				return SectionReadinessPage{}, err
			}
			if len(page.Sections) == limit {
				page.NextCursor = key + ":" + strconv.Itoa(i)
				break
			}
			b, err := json.Marshal(selected[i])
			if err != nil {
				return SectionReadinessPage{}, err
			}
			if len(b) > maxRowBytes {
				return SectionReadinessPage{}, ErrResponseLimit
			}
			page.Sections = append(page.Sections, selected[i])
		}
		return page, nil
	})
	if err != nil || result.Data == nil {
		return result, err
	}
	// Book-level quality stages of the same receipt, when quality is granted.
	if s.allowed&ReadQuality != ReadQuality {
		result.Data.StagesState = "unavailable"
		return result, nil
	}
	q, err := s.QualitySummary(ctx)
	switch {
	case err != nil:
		return DocumentResult[SectionReadinessPage]{}, err
	case q.Evidence == nil || q.Evidence.ReceiptSHA256 != result.Evidence.ReceiptSHA256 || q.Evidence.Status != "current":
		result.Data.StagesState = "stale"
	default:
		result.Data.StagesState = "recorded"
		result.Data.Stages = q.Stages
	}
	return result, nil
}
