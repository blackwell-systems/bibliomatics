package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
)

const maxExcerptBytes = 2048

type ContentRequest struct {
	Snapshot  string `json:"snapshot"`
	NodeIndex int    `json:"node_index"`
	Limit     int    `json:"limit"`
	Cursor    string `json:"cursor,omitempty"`
}

type SearchRequest struct {
	Query  string `json:"query"`
	Limit  int    `json:"limit"`
	Cursor string `json:"cursor,omitempty"`
}

// BlockText is recorded parser-source metadata, not a rendered or sanitized
// document. Adapters must treat all text as untrusted, inert data.
type BlockText struct {
	NodeIndex  int    `json:"node_index"`
	Kind       string `json:"kind"`
	Anchor     string `json:"anchor,omitempty"`
	SourcePath string `json:"path,omitempty"`
	SourceLine *int   `json:"line,omitempty"`
	Precision  string `json:"source_precision"`
	Field      string `json:"field"`
	Text       string `json:"text"`
	Truncated  bool   `json:"truncated"`
}

type ContentPage struct {
	Blocks     []BlockText `json:"blocks"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

func pageLimit(limit int) (int, error) {
	if limit == 0 {
		limit = MaxReportPage
	}
	if limit < 1 || limit > MaxReportPage {
		return 0, ErrInvalidPage
	}
	return limit, nil
}

func textFields(n document.Node) []struct{ name, value string } {
	fields := []struct{ name, value string }{}
	title, _ := n.Attributes["title_source"].(string)
	if title == "" {
		title = n.Title
	}
	for _, field := range []struct{ name, value string }{{"title", title}, {"prose_source", ""}, {"source", ""}} {
		if field.name != "title" {
			field.value, _ = n.Attributes[field.name].(string)
		}
		if field.value != "" {
			fields = append(fields, field)
		}
	}
	return fields
}

func excerpt(text string, match int) (string, bool) {
	if len(text) <= maxExcerptBytes {
		return text, false
	}
	start := max(0, match-maxExcerptBytes/4)
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	end := min(len(text), start+maxExcerptBytes)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[start:end], true
}

// findText maps the Unicode-lowercased match back to a byte offset in the
// original string. Matching is literal; it performs no semantic inference.
func findText(text, needle string) int {
	lower := strings.ToLower(text)
	pos := strings.Index(lower, needle)
	if pos < 0 {
		return -1
	}
	runes := utf8.RuneCountInString(lower[:pos])
	for i := range text {
		if runes == 0 {
			return i
		}
		runes--
	}
	return -1
}

func projectText(i int, n document.Node, field, value string, match int) (BlockText, error) {
	for _, v := range []string{n.Kind, n.ID, n.Path} {
		if len(v) > maxSectionField {
			return BlockText{}, fmt.Errorf("block metadata exceeds field limit")
		}
	}
	text, truncated := excerpt(value, match)
	precision := "unknown"
	if n.Path != "" && n.Line != nil {
		precision = "block"
	}
	return BlockText{NodeIndex: i, Kind: n.Kind, Anchor: n.ID, SourcePath: n.Path, SourceLine: n.Line, Precision: precision, Field: field, Text: text, Truncated: truncated}, nil
}

// SectionContent projects title/prose/listing source fields from the selected
// section and its descendants, including nested sections, in parser node order.
// It returns at most one text field per node (prose/listing preferred).
func (s *Inspection) SectionContent(ctx context.Context, req ContentRequest) (DocumentResult[ContentPage], error) {
	if err := s.require(ReadContent); err != nil {
		return DocumentResult[ContentPage]{}, err
	}
	if req.Snapshot == "" || req.NodeIndex < 0 {
		return DocumentResult[ContentPage]{}, ErrInvalidPage
	}
	limit, err := pageLimit(req.Limit)
	if err != nil {
		return DocumentResult[ContentPage]{}, err
	}
	return documentQuery(ctx, s, ReadContent, req.Snapshot, func(ctx context.Context, d document.Document, receipt string) (ContentPage, error) {
		if req.NodeIndex >= len(d.Nodes) || d.Nodes[req.NodeIndex].Kind != "section" {
			return ContentPage{}, ErrUnavailable
		}
		key := reportCursorKey(receipt, "section-content", strconv.Itoa(req.NodeIndex))
		return textPage(ctx, d, limit, key, req.Cursor, func(i int, n document.Node) (string, string, int) {
			fields := textFields(n)
			if len(fields) == 0 {
				return "", "", -1
			}
			field := fields[len(fields)-1]
			return field.name, field.value, 0
		}, sectionMembership(d, req.NodeIndex))
	})
}

func sectionMembership(d document.Document, node int) []bool {
	member := make([]bool, len(d.Nodes))
	member[node] = true
	for i := node + 1; i < len(d.Nodes); i++ {
		if p := d.Nodes[i].Parent; p != nil {
			member[i] = member[*p]
		}
	}
	return member
}

// Search performs case-insensitive literal matching over recorded title,
// prose_source and source fields; one result per matching node.
func (s *Inspection) Search(ctx context.Context, req SearchRequest) (DocumentResult[ContentPage], error) {
	if err := s.require(ReadSearch); err != nil {
		return DocumentResult[ContentPage]{}, err
	}
	query := strings.TrimSpace(req.Query)
	if query == "" || len(query) > 256 || strings.ContainsRune(query, 0) {
		return DocumentResult[ContentPage]{}, ErrInvalidPage
	}
	limit, err := pageLimit(req.Limit)
	if err != nil {
		return DocumentResult[ContentPage]{}, err
	}
	query = strings.ToLower(query)
	return documentQuery(ctx, s, ReadSearch, "", func(ctx context.Context, d document.Document, receipt string) (ContentPage, error) {
		key := reportCursorKey(receipt, "search", query)
		return textPage(ctx, d, limit, key, req.Cursor, func(i int, n document.Node) (string, string, int) {
			for _, field := range textFields(n) {
				if pos := findText(field.value, query); pos >= 0 {
					return field.name, field.value, pos
				}
			}
			return "", "", -1
		}, nil)
	})
}

func textPage(ctx context.Context, d document.Document, limit int, key, cursor string, selectText func(int, document.Node) (string, string, int), members []bool) (ContentPage, error) {
	got, start, err := parseSectionCursor(cursor)
	if err != nil {
		return ContentPage{}, err
	}
	if got != "" && got != key {
		return ContentPage{}, ErrStaleCursor
	}
	if start >= len(d.Nodes) && cursor != "" {
		return ContentPage{}, ErrInvalidPage
	}
	page := ContentPage{Blocks: []BlockText{}}
	for i := start; i < len(d.Nodes); i++ {
		if err := ctx.Err(); err != nil {
			return ContentPage{}, err
		}
		if members != nil && !members[i] {
			if i == start && cursor != "" {
				return ContentPage{}, ErrInvalidPage
			}
			continue
		}
		field, value, pos := selectText(i, d.Nodes[i])
		if pos < 0 {
			if i == start && cursor != "" {
				return ContentPage{}, ErrInvalidPage
			}
			continue
		}
		if len(page.Blocks) == limit {
			page.NextCursor = key + ":" + strconv.Itoa(i)
			break
		}
		block, err := projectText(i, d.Nodes[i], field, value, pos)
		if err != nil {
			return ContentPage{}, err
		}
		encoded, err := json.Marshal(block)
		if err != nil {
			return ContentPage{}, err
		}
		if len(encoded) > maxRowBytes {
			return ContentPage{}, fmt.Errorf("block exceeds response byte limit")
		}
		page.Blocks = append(page.Blocks, block)
	}
	return page, nil
}
