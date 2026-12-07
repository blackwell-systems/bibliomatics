package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
)

// ReferenceRequest pages the reference projection of the sealed snapshot.
// Filter selects one exact target ID; totals always cover the snapshot.
type ReferenceRequest struct {
	Snapshot string `json:"snapshot,omitempty"`
	Filter   string `json:"filter,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
}

// ReferencePage is a receipt-bound page of reference targets. It reports
// recorded parser events and declarations, not editorial completeness.
type ReferencePage struct {
	Entry    string                     `json:"entry"`
	Parser   document.Parser            `json:"parser"`
	Identity document.ReferenceIdentity `json:"identity"`
	Totals   document.ReferenceTotals   `json:"totals"`
	// PendingByOwner is present when the snapshot records owner labels.
	PendingByOwner []document.OwnerGroup      `json:"pending_by_owner,omitempty"`
	Matching       int                        `json:"matching"`
	Targets        []document.ReferenceTarget `json:"targets"`
	NextCursor     string                     `json:"next_cursor,omitempty"`
}

// References projects classified cross-reference events per destination from
// the current sealed document snapshot, using the planned destinations that
// snapshot records.
func (s *Inspection) References(ctx context.Context, req ReferenceRequest) (DocumentResult[ReferencePage], error) {
	if err := s.require(ReadSections); err != nil {
		return DocumentResult[ReferencePage]{}, err
	}
	if len(req.Filter) > 256 || strings.ContainsAny(req.Filter, "\r\n\x00") {
		return DocumentResult[ReferencePage]{}, ErrInvalidPage
	}
	limit, err := pageLimit(req.Limit)
	if err != nil {
		return DocumentResult[ReferencePage]{}, err
	}
	got, start, err := parseSectionCursor(req.Cursor)
	if err != nil {
		return DocumentResult[ReferencePage]{}, err
	}
	return documentQueryEvidence(ctx, s, ReadSections, req.Snapshot, func(ctx context.Context, d document.Document, e evidence.Result) (ReferencePage, error) {
		key := reportCursorKey(e.ReceiptSHA256, "references", req.Filter)
		if got != "" && got != key {
			return ReferencePage{}, ErrStaleCursor
		}
		report, err := d.References(document.ReferenceIdentity{Kind: "receipt", Digest: e.ReceiptSHA256, Edition: e.Edition})
		if err != nil {
			return ReferencePage{}, err
		}
		if report, err = report.Select(document.ReferenceFilter{Target: req.Filter}); err != nil {
			return ReferencePage{}, err
		}
		page := ReferencePage{Entry: report.Entry, Parser: report.Parser, Identity: report.Identity, Totals: report.Totals, PendingByOwner: report.PendingByOwner, Matching: len(report.Targets), Targets: []document.ReferenceTarget{}}
		if start > 0 && start >= len(report.Targets) {
			return ReferencePage{}, ErrInvalidPage
		}
		for i := start; i < len(report.Targets); i++ {
			if err := ctx.Err(); err != nil {
				return ReferencePage{}, err
			}
			if len(page.Targets) == limit {
				page.NextCursor = key + ":" + strconv.Itoa(i)
				break
			}
			b, err := json.Marshal(report.Targets[i])
			if err != nil {
				return ReferencePage{}, err
			}
			if len(b) > maxRowBytes {
				return ReferencePage{}, ErrResponseLimit
			}
			page.Targets = append(page.Targets, report.Targets[i])
		}
		return page, nil
	})
}
