package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

const MaxReportPage = 50
const maxReportBytes = 32 << 20
const maxRowBytes = 16 << 10

// ReportRequest filters a fixed report, never a filesystem path.
type ReportRequest struct {
	Limit  int    `json:"limit"`
	Cursor string `json:"cursor,omitempty"`
	Filter string `json:"filter,omitempty"`
}

type ReportPage[T any] struct {
	SchemaVersion int             `json:"schema_version"`
	Evidence      evidence.Result `json:"evidence"`
	Status        string          `json:"status"`
	Rows          []T             `json:"rows"`
	NextCursor    string          `json:"next_cursor,omitempty"`
}

// The cursor is bound to the report, filter and receipt, not to a page size.
// It is not a secret or an authorization credential.
func reportCursorKey(receipt, kind, filter string) string {
	sum := sha256.Sum256([]byte(receipt + "\x00" + kind + "\x00" + filter))
	return hex.EncodeToString(sum[:])
}

func reportPage[T any](ctx context.Context, s *Inspection, req ReportRequest, artifact string, decode func([]byte) ([]T, error), match func(T) bool) (ReportPage[T], error) {
	return reportPageFor(ctx, s, req, artifact, artifact, decode, match)
}

func reportPageFor[T any](ctx context.Context, s *Inspection, req ReportRequest, artifact, operation string, decode func([]byte) ([]T, error), match func(T) bool) (ReportPage[T], error) {
	return reportPageVerified(ctx, s, req, artifact, operation, func(_ context.Context, _ evidence.Result, raw []byte) ([]T, error) {
		return decode(raw)
	}, match)
}

// reportPageVerified permits fixed cross-artifact identity checks during
// projection, under the same receipt, budget and final freshness check.
func reportPageVerified[T any](ctx context.Context, s *Inspection, req ReportRequest, artifact, operation string, decode func(context.Context, evidence.Result, []byte) ([]T, error), match func(T) bool) (page ReportPage[T], err error) {
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			page, err = ReportPage[T]{}, canceled
		}
	}()
	if req.Limit == 0 {
		req.Limit = MaxReportPage
	}
	if req.Limit < 1 || req.Limit > MaxReportPage || len(req.Filter) > 256 {
		return page, ErrInvalidPage
	}
	key, start, err := parseSectionCursor(req.Cursor)
	if err != nil {
		return page, err
	}
	first, err := s.EvidenceStatus(ctx)
	if err != nil {
		return page, err
	}
	page = ReportPage[T]{SchemaVersion: 1, Evidence: first, Status: first.Status, Rows: []T{}}
	if first.Status != "current" {
		return page, nil
	}
	want := reportCursorKey(first.ReceiptSHA256, operation, req.Filter)
	if key != "" && key != want {
		return ReportPage[T]{}, ErrStaleCursor
	}
	raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, artifact, first, maxReportBytes)
	if errors.Is(err, evidence.ErrArtifactMissing) {
		page.Status = "unavailable"
		return page, nil
	}
	if err != nil {
		return ReportPage[T]{}, err
	}
	rows, err := decode(ctx, first, raw)
	if errors.Is(err, evidence.ErrArtifactMissing) {
		page.Status = "unavailable"
		return page, nil
	}
	if err != nil {
		return ReportPage[T]{}, err
	}
	if start > 0 && (start >= len(rows) || !match(rows[start])) {
		return ReportPage[T]{}, ErrInvalidPage
	}
	for i := start; i < len(rows); i++ {
		if err := ctx.Err(); err != nil {
			return ReportPage[T]{}, err
		}
		if !match(rows[i]) {
			continue
		}
		if len(page.Rows) == req.Limit {
			page.NextCursor = want + ":" + strconv.Itoa(i)
			break
		}
		b, err := json.Marshal(rows[i])
		if err != nil {
			return ReportPage[T]{}, err
		}
		if len(b) > maxRowBytes {
			return ReportPage[T]{}, ErrResponseLimit
		}
		page.Rows = append(page.Rows, rows[i])
	}
	second, err := s.EvidenceStatus(ctx)
	if err != nil {
		return ReportPage[T]{}, err
	}
	if second.Status != "current" || second.ReceiptSHA256 != first.ReceiptSHA256 {
		if second.Status == "current" {
			second.Status = "stale"
			second.Findings = append(second.Findings, "receipt changed while inspecting report")
		}
		return ReportPage[T]{SchemaVersion: 1, Evidence: second, Status: second.Status, Rows: []T{}}, nil
	}
	return page, nil
}
