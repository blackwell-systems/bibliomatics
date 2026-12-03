package service

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

type Dependency struct {
	Path  string `json:"path"`
	State string `json:"state"`
}

func decodeDependencies(data []byte) ([]Dependency, error) {
	var manifest struct {
		Required        []string `json:"required"`
		MissingOptional []string `json:"missing_optional"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	if manifest.Required == nil || manifest.MissingOptional == nil || len(manifest.Required)+len(manifest.MissingOptional) > 100000 {
		return nil, fmt.Errorf("invalid dependency manifest")
	}
	rows := []Dependency{}
	seen := map[string]bool{}
	for _, group := range []struct {
		state string
		paths []string
	}{{"required", manifest.Required}, {"missing_optional", manifest.MissingOptional}} {
		for _, name := range group.paths {
			if name == "" || name == "." || name == ".." || path.IsAbs(name) || path.Clean(name) != name || strings.HasPrefix(name, "../") || strings.ContainsAny(name, "\\:\x00") || seen[name] {
				return nil, fmt.Errorf("invalid dependency path")
			}
			seen[name] = true
			rows = append(rows, Dependency{Path: name, State: group.state})
		}
	}
	return rows, nil
}

// Dependencies lists the sealed dependency manifest. Paths are labels only;
// they cannot be used as file-read authority.
func (s *Inspection) Dependencies(ctx context.Context, req ReportRequest) (ReportPage[Dependency], error) {
	if err := s.require(ReadDependencies); err != nil {
		return ReportPage[Dependency]{}, err
	}
	switch req.Filter {
	case "", "required", "missing_optional":
	default:
		return ReportPage[Dependency]{}, ErrInvalidPage
	}
	return reportPage(ctx, s, req, "dependencies.json", decodeDependencies, func(row Dependency) bool {
		return req.Filter == "" || row.State == req.Filter
	})
}
