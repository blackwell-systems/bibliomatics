package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

const MaxEditorialPage = 64

type RegistryState struct {
	ID        ID        `json:"id"`
	State     string    `json:"state"`
	Rows      int       `json:"rows"`
	Reference Reference `json:"reference"`
}

// EditorialRow is a snapshot-local record identity. Repeated or absent
// author IDs must never collapse into one graph node.
type EditorialRow struct {
	ID            ID        `json:"id"`
	DeclaredID    string    `json:"declared_id"`
	IdentityState string    `json:"identity_state"`
	Status        string    `json:"status"`
	Section       *ID       `json:"section,omitempty"`
	Resolution    string    `json:"resolution"`
	Reference     Reference `json:"reference"`
}

type EditorialPage struct {
	Scope        Scope           `json:"scope"`
	BaseDigest   string          `json:"base_digest"`
	GraphDigest  string          `json:"graph_digest"`
	ReportDigest string          `json:"report_digest"`
	Coverage     string          `json:"coverage"`
	Registries   []RegistryState `json:"registries"`
	Total        int             `json:"total"`
	Rows         []EditorialRow  `json:"rows"`
	NextOffset   *int            `json:"next_offset,omitempty"`
}

type EditorialProjection struct {
	Graph        *Graph
	baseDigest   string
	reportDigest string
	registries   []RegistryState
	rows         []EditorialRow
}

// Editorial connects recorded registry declarations to anchors present in
// the selected entry. Unlike inventory coverage, this report has no document
// fingerprint. The shared receipt binds the report bytes but cannot prove
// a section belongs to this entry, or that a claim is true.
func (p *Projection) Editorial(ctx context.Context, in ReportInput) (*EditorialProjection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil || p.Graph == nil {
		return nil, ErrInvalid
	}
	if len(in.Bytes) > MaxProjectionInputBytes {
		return nil, ErrLimit
	}
	if err := checkedReport(in); err != nil {
		return nil, err
	}
	var report validation.EditorialReport
	dec := json.NewDecoder(bytes.NewReader(in.Bytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&report); err != nil {
		return nil, fmt.Errorf("%w: invalid editorial report", ErrInvalid)
	}
	if err := dec.Decode(new(any)); err != io.EOF || report.SchemaVersion != 1 || len(report.Registries) != 2 {
		return nil, ErrInvalid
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
	b := newBuilder(DefaultCapacity())
	result := &EditorialProjection{baseDigest: p.Graph.Digest(), reportDigest: in.SHA256, registries: []RegistryState{}, rows: []EditorialRow{}}
	seen := map[string]bool{}
	for i, reg := range report.Registries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if seen[reg.Kind] || (reg.Kind != "claims" && reg.Kind != "findings") || reg.Rows == nil {
			return nil, ErrInvalid
		}
		seen[reg.Kind] = true
		switch reg.State {
		case "recorded":
		case "unavailable", "policy-off", "not-configured":
			if len(reg.Rows) != 0 {
				return nil, ErrInvalid
			}
		default:
			return nil, ErrInvalid
		}
		if len(reg.Rows) > MaxNodes-len(result.rows)-2 {
			return nil, ErrLimit
		}
		regID := ID{Kind: EditorialRegistry, Key: reg.Kind}
		locator := rowLocator("registries", i)
		regRef := reportRef("editorial.json", in, locator, "record", "observed")
		if err := b.node(regID, regRef); err != nil {
			return nil, err
		}
		result.registries = append(result.registries, RegistryState{ID: regID, State: reg.State, Rows: len(reg.Rows), Reference: regRef})
		counts := map[string]int{}
		for _, row := range reg.Rows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			counts[row.ID]++
		}
		for j, row := range reg.Rows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if len(row.ID) > MaxLabelBytes || len(row.Status) > MaxLabelBytes {
				return nil, ErrLimit
			}
			id := ID{Kind: EditorialRecord, Namespace: reg.Kind, Key: fmt.Sprint(j)}
			ref := reportRef("editorial.json", in, rowLocator(locator+"/rows", j), "record", "declared")
			if err := b.node(id, ref); err != nil {
				return nil, err
			}
			if err := b.edge(regID, id, RecordsEditorialEntry, ref); err != nil {
				return nil, err
			}
			state := "unique"
			if !label(row.ID) {
				state = "missing_or_invalid"
			} else if counts[row.ID] > 1 {
				state = "duplicate"
			}
			record := EditorialRow{ID: id, DeclaredID: row.ID, IdentityState: state, Status: row.Status, Resolution: "not_declared", Reference: ref}
			if row.Section != "" {
				target := ID{Kind: Anchor, Namespace: p.Entry, Key: row.Section}
				predicate := DeclaresEditorialAt
				record.Resolution = "recorded_anchor"
				if n, ok := base[target]; ok {
					for _, r := range n.References {
						if err := b.node(target, r); err != nil {
							return nil, err
						}
					}
				} else {
					target.Kind = UnresolvedAnchor
					predicate = UnresolvedEditorialAt
					record.Resolution = "not_in_selected_entry"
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
	}
	var err error
	result.Graph, err = b.finish(ctx, p.Graph.Scope())
	if err != nil {
		return nil, err
	}
	return result, ctx.Err()
}

func (p *EditorialProjection) Page(ctx context.Context, offset, limit int) (EditorialPage, error) {
	if err := ctx.Err(); err != nil {
		return EditorialPage{}, err
	}
	if p == nil || p.Graph == nil || offset < 0 || offset > len(p.rows) || limit < 1 || limit > MaxEditorialPage {
		return EditorialPage{}, ErrInvalid
	}
	end := min(offset+limit, len(p.rows))
	page := EditorialPage{Scope: p.Graph.Scope(), BaseDigest: p.baseDigest, GraphDigest: p.Graph.Digest(), ReportDigest: p.reportDigest,
		Coverage: "receipt_bound_registry_labels_in_selected_entry", Registries: append([]RegistryState{}, p.registries...), Total: len(p.rows), Rows: []EditorialRow{}}
	for _, row := range p.rows[offset:end] {
		if err := ctx.Err(); err != nil {
			return EditorialPage{}, err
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
		return EditorialPage{}, err
	}
	if len(raw) > MaxQueryBytes {
		return EditorialPage{}, ErrLimit
	}
	return page, ctx.Err()
}
