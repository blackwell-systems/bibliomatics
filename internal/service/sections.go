package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

const MaxSectionPage = 100
const maxSectionField = 4096

var ErrInvalidPage = errors.New("invalid section page request")
var ErrStaleCursor = errors.New("section cursor belongs to a different receipt")

type SectionRequest struct {
	Limit    int    `json:"limit"`
	Cursor   string `json:"cursor,omitempty"`
	Snapshot string `json:"snapshot,omitempty"`
	Offset   int    `json:"offset,omitempty"`
}

// NodeIndex is stable within the receipt, even for absent or duplicate anchors.
// SourcePath and SourceLine are reported only when the parser provides them.
type Section struct {
	NodeIndex     int    `json:"node_index"`
	Anchor        string `json:"anchor,omitempty"`
	Title         string `json:"title"`
	SourcePath    string `json:"path,omitempty"`
	SourceLine    *int   `json:"line,omitempty"`
	Precision     string `json:"source_precision"`
	Depth         int    `json:"depth"`
	ParentSection *int   `json:"parent_section,omitempty"`
}

type SectionPage struct {
	SchemaVersion int             `json:"schema_version"`
	Evidence      evidence.Result `json:"evidence"`
	Status        string          `json:"status"`
	Sections      []Section       `json:"sections"`
	NextCursor    string          `json:"next_cursor,omitempty"`
	Entry         string          `json:"entry,omitempty"`
	Total         int             `json:"total"`
	NextOffset    *int            `json:"next_offset,omitempty"`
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
		req.Limit = 50
	}
	if req.Limit < 1 || req.Limit > MaxSectionPage || req.Offset < 0 || (req.Offset > 0 && req.Snapshot == "") || (req.Cursor != "" && (req.Offset != 0 || req.Snapshot != "")) {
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
	if (sha != "" && sha != first.ReceiptSHA256) || (req.Snapshot != "" && req.Snapshot != first.ReceiptSHA256) {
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
		return SectionPage{}, ErrUnavailable
	}
	if start > 0 && (start >= len(doc.Nodes) || doc.Nodes[start].Kind != "section") {
		return SectionPage{}, ErrInvalidPage
	}
	if len(doc.Entry) > maxSectionField {
		return SectionPage{}, ErrResponseLimit
	}
	page.Entry = doc.Entry
	// Track the nearest section ancestor, including through non-section nodes.
	// Parent indices precede children in a validated document.
	ancestor := make([]int, len(doc.Nodes))
	depth := make([]int, len(doc.Nodes))
	for i := 0; i < len(doc.Nodes); i++ {
		if err := ctx.Err(); err != nil {
			return SectionPage{}, err
		}
		n := doc.Nodes[i]
		parent := -1
		if n.Parent != nil {
			parent = ancestor[*n.Parent]
		}
		ancestor[i] = parent
		if n.Kind != "section" {
			continue
		}
		ancestor[i] = i
		if parent >= 0 {
			depth[i] = depth[parent] + 1
		}
		ordinal := page.Total
		page.Total++
		if i < start || ordinal < req.Offset {
			continue
		}
		if len(page.Sections) == req.Limit {
			if page.NextCursor == "" {
				page.NextCursor = first.ReceiptSHA256 + ":" + strconv.Itoa(i)
				page.NextOffset = &ordinal
			}
			continue
		}
		if len(n.ID) > maxSectionField || len(n.Title) > maxSectionField || len(n.Path) > maxSectionField {
			return SectionPage{}, ErrResponseLimit
		}
		precision := "unknown"
		if n.Path != "" && n.Line != nil {
			precision = "block"
		}
		var parentSection *int
		if parent >= 0 {
			parentSection = &parent
		}
		page.Sections = append(page.Sections, Section{NodeIndex: i, Anchor: n.ID, Title: n.Title, SourcePath: n.Path, SourceLine: n.Line, Precision: precision, Depth: depth[i], ParentSection: parentSection})
	}
	if req.Offset > page.Total {
		return SectionPage{}, ErrInvalidPage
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
