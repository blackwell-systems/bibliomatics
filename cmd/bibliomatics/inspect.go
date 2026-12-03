package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/service"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func inspectBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("inspect", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindInspectFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	root := opts.root
	plan := opts.plan
	dir := opts.dir
	edition := opts.edition
	snapshot := opts.snapshot
	offset := opts.offset
	limit := opts.limit
	operation := opts.operation
	envelope := opts.envelope
	cursor := opts.cursor
	filter := opts.filter
	query := opts.query
	node := opts.node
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
	req := service.QueryRequest{Operation: *operation, Snapshot: *snapshot, Offset: *offset, Limit: *limit, Cursor: *cursor, Filter: *filter, Query: *query}
	if *node != -1 {
		req.NodeIndex = node
	}
	r, err := s.Query(context.Background(), req)
	if err != nil {
		return fail(errOut, "inspect", err)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	var output any = r.Payload
	if *envelope {
		output = r
	}
	if err = enc.Encode(output); err != nil {
		return fail(errOut, "inspect", err)
	}
	if r.Status != "current" {
		return 1
	}
	return 0
}

type cliInspectOptions struct {
	root      *string
	plan      *string
	dir       *string
	edition   *string
	snapshot  *string
	offset    *int
	limit     *int
	operation *string
	envelope  *bool
	cursor    *string
	filter    *string
	query     *string
	node      *int
}

func bindInspectFlags(f *flag.FlagSet) cliInspectOptions {
	root := f.String("root", ".", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	dir := f.String("run-dir", "", "root-relative evidence run")
	edition := f.String("edition", "", "expected operator-selected edition")
	snapshot := f.String("snapshot", "", "receipt digest for pagination or reference resolution")
	offset := f.Int("offset", 0, "section offset")
	limit := f.Int("limit", 50, "page size; sections 1–100, other pages 1–50")
	operation := f.String("operation", "sections", "sections, overview, section, section-reference, search, diagnostics, concepts, concept-edges, concept-layers, concept-findings, coverage, coverage-search, dependencies, dependency-impact, dependency-edges, editorial, editorial-registry, pdf-index, pdf-destinations, pdf-comparison, pdf-preview, readiness, evidence, quality")
	envelope := f.Bool("envelope", false, "emit versioned shared service envelope")
	cursor := f.String("cursor", "", "receipt-bound continuation cursor")
	filter := f.String("filter", "", "exact report filter")
	query := f.String("query", "", "literal manuscript search")
	node := f.Int("node-index", -1, "section node index, or physical page for pdf-preview")
	return cliInspectOptions{
		root:      root,
		plan:      plan,
		dir:       dir,
		edition:   edition,
		snapshot:  snapshot,
		offset:    offset,
		limit:     limit,
		operation: operation,
		envelope:  envelope,
		cursor:    cursor,
		filter:    filter,
		query:     query,
		node:      node,
	}
}
