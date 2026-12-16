package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/blackwell-systems/bibliomatics/internal/inventory"
)

const MaxCoveragePage = 64

// CoverageRow is a recorded inventory disposition, not a claim that an
// API is correctly documented or that a review is independently verified.
type CoverageRow struct {
	ID         ID        `json:"id"`
	State      string    `json:"state"`
	Section    *ID       `json:"section,omitempty"`
	Resolution string    `json:"resolution"`
	Reference  Reference `json:"reference"`
}

type CoveragePage struct {
	Scope        Scope           `json:"scope"`
	Inventory    inventory.Scope `json:"inventory"`
	BaseDigest   string          `json:"base_digest"`
	GraphDigest  string          `json:"graph_digest"`
	ReportDigest string          `json:"report_digest"`
	Total        int             `json:"total"`
	Rows         []CoverageRow   `json:"rows"`
	NextOffset   *int            `json:"next_offset,omitempty"`
}

// CoverageProjection is a separate typed overlay, not an alteration to the
// base graph or its digest. The service must authorize the additional report.
type CoverageProjection struct {
	Graph        *Graph
	baseDigest   string
	reportDigest string
	scope        inventory.Scope
	rows         []CoverageRow
}

func (p *Projection) Coverage(ctx context.Context, in ReportInput) (*CoverageProjection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil || p.Graph == nil || !digest(p.documentFingerprint) {
		return nil, ErrInvalid
	}
	if len(in.Bytes) > MaxProjectionInputBytes {
		return nil, ErrLimit
	}
	if err := checkedReport(in); err != nil {
		return nil, err
	}
	report, err := inventory.DecodeReport(in.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid coverage report", ErrInvalid)
	}
	if report.DocumentFingerprint != p.documentFingerprint {
		return nil, fmt.Errorf("%w: coverage document mismatch", ErrInvalid)
	}
	if len(report.Rows) > MaxNodes {
		return nil, ErrLimit
	}
	base := map[ID]Node{}
	for _, n := range p.Graph.data.Nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if n.ID.Kind == Anchor {
			base[n.ID] = n
		}
	}
	namespace := inventory.Fingerprint(report.Scope, inventory.Symbol{})
	b := newBuilder(DefaultCapacity())
	result := &CoverageProjection{baseDigest: p.Graph.Digest(), reportDigest: in.SHA256, scope: report.Scope, rows: []CoverageRow{}}
	for i, row := range report.Rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := ID{Kind: APIDeclaration, Namespace: namespace, Key: row.ID}
		ref := reportRef("coverage.json", in, rowLocator("rows", i), "record", "declared")
		if err := b.node(id, ref); err != nil {
			return nil, err
		}
		record := CoverageRow{ID: id, State: row.Status, Resolution: "not_declared", Reference: ref}
		if row.Section != "" {
			target := ID{Kind: Anchor, Namespace: p.Entry, Key: row.Section}
			predicate := DeclaresCoverageAt
			record.Resolution = "recorded_anchor"
			if n, ok := base[target]; ok {
				for _, r := range n.References {
					if err := b.node(target, r); err != nil {
						return nil, err
					}
				}
			} else {
				target.Kind = UnresolvedAnchor
				predicate = UnresolvedCoverageAt
				record.Resolution = "unresolved_anchor"
				if err := b.ensure(target, ref); err != nil {
					return nil, err
				}
			}
			if err := b.edge(id, target, predicate, ref); err != nil {
				return nil, err
			}
			record.Section = &target
		}
		result.rows = append(result.rows, record)
	}
	sort.Slice(result.rows, func(i, j int) bool { return idLess(result.rows[i].ID, result.rows[j].ID) })
	result.Graph, err = b.finish(ctx, p.Graph.Scope())
	if err != nil {
		return nil, err
	}
	return result, ctx.Err()
}

func (p *CoverageProjection) Page(ctx context.Context, offset, limit int) (CoveragePage, error) {
	if err := ctx.Err(); err != nil {
		return CoveragePage{}, err
	}
	if p == nil || p.Graph == nil || offset < 0 || offset > len(p.rows) || limit < 1 || limit > MaxCoveragePage {
		return CoveragePage{}, ErrInvalid
	}
	end := min(offset+limit, len(p.rows))
	page := CoveragePage{Scope: p.Graph.Scope(), Inventory: p.scope, BaseDigest: p.baseDigest,
		GraphDigest: p.Graph.Digest(), ReportDigest: p.reportDigest, Total: len(p.rows), Rows: []CoverageRow{}}
	for _, row := range p.rows[offset:end] {
		if err := ctx.Err(); err != nil {
			return CoveragePage{}, err
		}
		if row.Section != nil {
			id := *row.Section
			row.Section = &id
		}
		page.Rows = append(page.Rows, row)
	}
	if end < len(p.rows) {
		page.NextOffset = &end
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return CoveragePage{}, err
	}
	if len(raw) > MaxQueryBytes {
		return CoveragePage{}, ErrLimit
	}
	return page, ctx.Err()
}
