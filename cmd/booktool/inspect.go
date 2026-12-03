package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/technical-book-toolkit/internal/service"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func inspectBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("inspect", flag.ContinueOnError)
	f.SetOutput(errOut)
	root := f.String("root", ".", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	dir := f.String("run-dir", "", "root-relative evidence run")
	edition := f.String("edition", "", "expected operator-selected edition")
	snapshot := f.String("snapshot", "", "receipt digest for pagination")
	offset := f.Int("offset", 0, "section offset")
	limit := f.Int("limit", 50, "page size; sections 1–100, other pages 1–50")
	operation := f.String("operation", "sections", "sections, overview, section, search, diagnostics, concepts, concept-edges, concept-layers, concept-findings, coverage, dependencies, editorial, editorial-registry, readiness")
	cursor := f.String("cursor", "", "receipt-bound continuation cursor")
	filter := f.String("filter", "", "exact report filter")
	query := f.String("query", "", "literal manuscript search")
	node := f.Int("node-index", -1, "section node index for section content")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *plan == "" || *dir == "" || *limit < 1 || *limit > service.MaxSectionPage || f.NArg() != 0 {
		fmt.Fprintln(errOut, "inspect: --plan and --run-dir required")
		return 2
	}
	var s *service.Inspection
	var err error
	if *edition != "" {
		s, err = service.Bind(service.Binding{Root: *root, Plan: *plan, Run: *dir, Edition: *edition, Capabilities: service.AllReadCapabilities})
	} else {
		var bound workspace.Root
		bound, err = workspace.Open(*root)
		if err == nil {
			s, err = service.NewInspectionWithCapabilities(bound, *plan, *dir, service.AllReadCapabilities)
		}
	}
	if err != nil {
		return fail(errOut, "inspect", err)
	}
	ctx := context.Background()
	var result any
	var status string
	rr := service.ReportRequest{Limit: *limit, Cursor: *cursor, Filter: *filter}
	switch *operation {
	case "sections":
		if *filter != "" || *query != "" || *node != -1 {
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
		r, e := s.ListSections(ctx, service.SectionRequest{Snapshot: *snapshot, Offset: *offset, Limit: *limit, Cursor: *cursor})
		result, status, err = r, r.Status, e
	case "readiness":
		if *snapshot != "" || *offset != 0 || *cursor != "" || *filter != "" || *query != "" || *node != -1 {
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
		r, e := s.ReleaseReadiness(ctx)
		result, status, err = r, r.Status, e
	case "overview":
		if *snapshot != "" || *offset != 0 || *cursor != "" || *filter != "" || *query != "" || *node != -1 {
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
		r, e := s.BookOverview(ctx)
		result, status, err = r, r.Status, e
	case "section":
		if *offset != 0 || *filter != "" || *query != "" {
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
		r, e := s.SectionContent(ctx, service.ContentRequest{Snapshot: *snapshot, NodeIndex: *node, Limit: *limit, Cursor: *cursor})
		result, status, err = r, r.Status, e
	case "search":
		if *snapshot != "" || *offset != 0 || *filter != "" || *node != -1 {
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
		r, e := s.Search(ctx, service.SearchRequest{Query: *query, Limit: *limit, Cursor: *cursor})
		result, status, err = r, r.Status, e
	default:
		if *snapshot != "" || *offset != 0 || *query != "" || *node != -1 {
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
		switch *operation {
		case "diagnostics":
			r, e := s.Diagnostics(ctx, rr)
			result, status, err = r, r.Status, e
		case "concepts":
			r, e := s.Concepts(ctx, rr)
			result, status, err = r, r.Status, e
		case "concept-edges":
			r, e := s.ConceptEdges(ctx, rr)
			result, status, err = r, r.Status, e
		case "concept-layers":
			r, e := s.ConceptLayers(ctx, rr)
			result, status, err = r, r.Status, e
		case "concept-findings":
			r, e := s.ConceptFindings(ctx, rr)
			result, status, err = r, r.Status, e
		case "editorial-registry":
			r, e := s.EditorialRegistry(ctx, rr)
			result, status, err = r, r.Status, e
		case "coverage":
			r, e := s.APICoverage(ctx, rr)
			result, status, err = r, r.Status, e
		case "dependencies":
			r, e := s.Dependencies(ctx, rr)
			result, status, err = r, r.Status, e
		case "editorial":
			r, e := s.EditorialFindings(ctx, rr)
			result, status, err = r, r.Status, e
		default:
			return fail(errOut, "inspect", service.ErrInvalidPage)
		}
	}
	if err != nil {
		return fail(errOut, "inspect", err)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(result); err != nil {
		return fail(errOut, "inspect", err)
	}
	if status != "current" {
		return 1
	}
	return 0
}
