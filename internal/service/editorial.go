package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/blackwell-systems/technical-book-toolkit/internal/validation"
)

type EditorialRecord struct {
	Registry string                     `json:"registry"`
	State    string                     `json:"state"`
	Entry    *validation.EditorialEntry `json:"entry,omitempty"`
}

func decodeEditorial(data []byte) ([]EditorialRecord, error) {
	var r validation.EditorialReport
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	if r.SchemaVersion != 1 || len(r.Registries) != 2 {
		return nil, fmt.Errorf("invalid editorial report")
	}
	seen := map[string]bool{}
	out := []EditorialRecord{}
	for _, reg := range r.Registries {
		if (reg.Kind != "claims" && reg.Kind != "findings") || seen[reg.Kind] || reg.Rows == nil {
			return nil, fmt.Errorf("invalid editorial registry")
		}
		seen[reg.Kind] = true
		switch reg.State {
		case "recorded":
		case "unavailable", "policy-off", "not-configured":
			if len(reg.Rows) != 0 {
				return nil, fmt.Errorf("non-recorded editorial registry contains rows")
			}
		default:
			return nil, fmt.Errorf("invalid editorial registry state")
		}
		if len(reg.Rows) > 100000-len(out)-1 {
			return nil, fmt.Errorf("editorial row limit exceeded")
		}
		// Emit a registry state row even for an empty or disabled registry.
		out = append(out, EditorialRecord{Registry: reg.Kind, State: reg.State})
		for _, row := range reg.Rows {
			entry := row
			out = append(out, EditorialRecord{Registry: reg.Kind, State: reg.State, Entry: &entry})
		}
	}
	return out, nil
}

// EditorialRegistry reads the sealed projection emitted by check, not live
// manuscript files. Registry status is explicit even when no entries exist.
func (s *Inspection) EditorialRegistry(ctx context.Context, req ReportRequest) (ReportPage[EditorialRecord], error) {
	if err := s.require(ReadEditorial); err != nil {
		return ReportPage[EditorialRecord]{}, err
	}
	switch req.Filter {
	case "", "claims", "findings":
	default:
		return ReportPage[EditorialRecord]{}, ErrInvalidPage
	}
	return reportPage(ctx, s, req, "editorial.json", decodeEditorial, func(row EditorialRecord) bool {
		return req.Filter == "" || row.Registry == req.Filter
	})
}
