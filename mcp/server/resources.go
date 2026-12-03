package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/blackwell-systems/technical-book-toolkit/internal/service"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Resource identifiers are canonical opaque labels within this binding.
// The SDK matches templates, but the handler still validates every component.
func resourceQuery(uri, operation string) (service.QueryRequest, error) {
	const prefix = "booktool://workspace/receipts/"
	if len(uri) > 512 || !strings.HasPrefix(uri, prefix) {
		return service.QueryRequest{}, service.ErrInvalidPage
	}
	parts := strings.Split(strings.TrimPrefix(uri, prefix), "/")
	if len(parts) != 3 || len(parts[0]) != 64 {
		return service.QueryRequest{}, service.ErrInvalidPage
	}
	for _, c := range parts[0] {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return service.QueryRequest{}, service.ErrInvalidPage
		}
	}
	req := service.QueryRequest{Operation: operation}
	switch operation {
	case "section":
		if parts[1] != "sections" {
			return service.QueryRequest{}, service.ErrInvalidPage
		}
		node, err := strconv.Atoi(parts[2])
		if err != nil || node < 0 || strconv.Itoa(node) != parts[2] {
			return service.QueryRequest{}, service.ErrInvalidPage
		}
		req.Snapshot, req.NodeIndex = parts[0], &node
	case "concepts":
		if parts[1] != "concepts" || len(parts[2]) > 342 {
			return service.QueryRequest{}, service.ErrInvalidPage
		}
		id, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil || len(id) == 0 || len(id) > 256 || !utf8.Valid(id) || base64.RawURLEncoding.EncodeToString(id) != parts[2] || strings.ContainsAny(string(id), "\x00\r\n") {
			return service.QueryRequest{}, service.ErrInvalidPage
		}
		req.Filter = string(id)
	default:
		return service.QueryRequest{}, service.ErrInvalidPage
	}
	return req, nil
}

func (a *adapter) registerResourceTemplate(s *mcp.Server, op operation) {
	var template string
	switch op.query {
	case "section":
		template = "booktool://workspace/receipts/{receipt}/sections/{node}"
	case "concepts":
		template = "booktool://workspace/receipts/{receipt}/concepts/{id}"
	default:
		return
	}
	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: template,
		Name:        op.name + "_resource",
		Description: "Receipt-scoped first page of recorded data; use the corresponding tool for continuation. Concept IDs use unpadded base64url UTF-8.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		if req == nil || req.Params == nil {
			return nil, errors.New(service.DescribeError(service.ErrInvalidPage).Message)
		}
		uri := req.Params.URI
		query, err := resourceQuery(uri, op.query)
		if err != nil {
			return nil, errors.New(service.DescribeError(err).Message)
		}
		result, err := a.query(ctx, query)
		if err != nil {
			return nil, errors.New(service.DescribeError(err).Message)
		}
		var envelope service.QueryResult
		if err := json.Unmarshal(result, &envelope); err != nil {
			return nil, errors.New(service.DescribeError(err).Message)
		}
		// Never return a projection under an identity belonging to another
		// receipt. Non-current data from the same receipt remains a status.
		receipt := strings.Split(strings.TrimPrefix(uri, "booktool://workspace/receipts/"), "/")[0]
		if envelope.Evidence.ReceiptSHA256 != receipt {
			return nil, errors.New(service.DescribeError(service.ErrStaleCursor).Message)
		}
		if op.query == "concepts" && envelope.Status == "current" {
			var page struct {
				Rows []json.RawMessage `json:"rows"`
			}
			if err := json.Unmarshal(envelope.Payload, &page); err != nil {
				return nil, errors.New(service.DescribeError(err).Message)
			}
			if len(page.Rows) == 0 {
				return nil, mcp.ResourceNotFoundError(uri)
			}
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "application/json", Text: string(result)}}}, nil
	})
}
