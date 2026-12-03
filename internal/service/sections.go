package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

const MaxSectionPage = 50
const maxSectionField = 4096

var ErrInvalidPage = errors.New("invalid section page request")
var ErrStaleCursor = errors.New("section cursor belongs to a different receipt")

type SectionRequest struct {
	Limit  int    `json:"limit"`
	Cursor string `json:"cursor,omitempty"`
}

// NodeIndex is stable within the receipt, even for absent or duplicate anchors.
// SourcePath and SourceLine are reported only when the parser provides them.
type Section struct {
	NodeIndex  int    `json:"node_index"`
	Anchor     string `json:"anchor,omitempty"`
	Title      string `json:"title"`
	SourcePath string `json:"source_path,omitempty"`
	SourceLine *int   `json:"source_line,omitempty"`
}

type SectionPage struct {
	SchemaVersion int             `json:"schema_version"`
	Evidence      evidence.Result `json:"evidence"`
	Status        string          `json:"status"`
	Sections      []Section       `json:"sections"`
	NextCursor    string          `json:"next_cursor,omitempty"`
}

func parseSectionCursor(cursor string) (string, int, error) {
	if cursor == "" {
		return "", 0, nil
	}
	if len(cursor) > 80 {
		return "", 0, ErrInvalidPage
	}
	sha, raw, ok := strings.Cut(cursor, ":")
	if !ok || len(sha) != 64 {
		return "", 0, ErrInvalidPage
	}
	for _, c := range sha {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return "", 0, ErrInvalidPage
		}
	}
	i, err := strconv.Atoi(raw)
	if err != nil || i <= 0 || strconv.Itoa(i) != raw {
		return "", 0, ErrInvalidPage
	}
	return sha, i, nil
}

// ListSections returns parser-order metadata from the fixed document.json
// artifact. It never parses a manuscript or returns raw manuscript content.
func (s *Inspection) ListSections(ctx context.Context, req SectionRequest) (page SectionPage, err error) {
	if err := s.require(ReadSections); err != nil {
		return SectionPage{}, err
	}
	ctx = evidence.WithReadBudget(ctx, MaxInspectionBytes)
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			page, err = SectionPage{}, canceled
		}
	}()
	if req.Limit == 0 {
		req.Limit = MaxSectionPage
	}
	if req.Limit < 1 || req.Limit > MaxSectionPage {
		return SectionPage{}, ErrInvalidPage
	}
	sha, start, err := parseSectionCursor(req.Cursor)
	if err != nil {
		return SectionPage{}, err
	}
	first, err := s.EvidenceStatus(ctx)
	if err != nil {
		return SectionPage{}, err
	}
	page = SectionPage{SchemaVersion: 1, Evidence: first, Status: first.Status, Sections: []Section{}}
	if first.Status != "current" {
		return page, nil
	}
	if sha != "" && sha != first.ReceiptSHA256 {
		return SectionPage{}, ErrStaleCursor
	}
	raw, err := evidence.ReadVerifiedArtifact(ctx, s.root, s.run, "document.json", first, document.MaxSnapshotBytes)
	if errors.Is(err, evidence.ErrArtifactMissing) {
		page.Status = "unavailable"
		return page, nil
	}
	if err != nil {
		return SectionPage{}, err
	}
	doc, err := document.Decode(raw)
	if err != nil {
		return SectionPage{}, err
	}
	if doc.Parser == nil {
		return SectionPage{}, fmt.Errorf("section inspection requires semantic parser identity")
	}
	if start > 0 && (start >= len(doc.Nodes) || doc.Nodes[start].Kind != "section") {
		return SectionPage{}, ErrInvalidPage
	}
	for i := start; i < len(doc.Nodes); i++ {
		if err := ctx.Err(); err != nil {
			return SectionPage{}, err
		}
		n := doc.Nodes[i]
		if n.Kind != "section" {
			continue
		}
		if len(page.Sections) == req.Limit {
			page.NextCursor = first.ReceiptSHA256 + ":" + strconv.Itoa(i)
			break
		}
		if len(n.ID) > maxSectionField || len(n.Title) > maxSectionField || len(n.Path) > maxSectionField {
			return SectionPage{}, fmt.Errorf("section metadata exceeds field limit")
		}
		page.Sections = append(page.Sections, Section{NodeIndex: i, Anchor: n.ID, Title: n.Title, SourcePath: n.Path, SourceLine: n.Line})
	}
	second, err := s.EvidenceStatus(ctx)
	if err != nil {
		return SectionPage{}, err
	}
	if second.Status != "current" || second.ReceiptSHA256 != first.ReceiptSHA256 {
		if second.Status == "current" {
			second.Status = "stale"
			second.Findings = append(second.Findings, "receipt changed while inspecting sections")
		}
		return SectionPage{SchemaVersion: 1, Evidence: second, Status: second.Status, Sections: []Section{}}, nil
	}
	return page, nil
}
