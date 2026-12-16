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
	if *opts.largeKnowledge {
		s = s.WithLargeKnowledge()
	}
	req := service.QueryRequest{Operation: *operation, Snapshot: *snapshot, Offset: *offset, Limit: *limit, Cursor: *cursor, Filter: *filter, Query: *query}
	req.GraphDigest, req.StartKind, req.StartNamespace, req.StartKey = *opts.graphDigest, *opts.startKind, *opts.startNamespace, *opts.startKey
	req.Direction, req.Predicate, req.MaxEdges, req.MaxBytes = *opts.direction, *opts.predicate, *opts.maxEdges, *opts.maxBytes
	f.Visit(func(v *flag.Flag) {
		if v.Name == "max-hops" {
			req.MaxHops = opts.maxHops
		}
	})
	if req.Operation == "knowledge-atlas" {
		limitSet := false
		f.Visit(func(v *flag.Flag) { limitSet = limitSet || v.Name == "limit" })
		if limitSet {
			fmt.Fprintln(errOut, "inspect: knowledge-atlas has fixed projection limits")
			return 2
		}
		req.Limit = 0
	}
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
	largeKnowledge *bool
	root           *string
	plan           *string
	dir            *string
	edition        *string
	snapshot       *string
	offset         *int
	limit          *int
	operation      *string
	envelope       *bool
	cursor         *string
	filter         *string
	query          *string
	node           *int
	graphDigest    *string
	startKind      *string
	startNamespace *string
	startKey       *string
	direction      *string
	predicate      *string
	maxEdges       *int
	maxHops        *int
	maxBytes       *int
}

func bindInspectFlags(f *flag.FlagSet) cliInspectOptions {
	largeKnowledge := f.Bool("large-knowledge", false, "use bounded large-document knowledge projection (higher memory use)")
	root := f.String("root", ".", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	dir := f.String("run-dir", "", "root-relative evidence run")
	edition := f.String("edition", "", "expected operator-selected edition")
	snapshot := f.String("snapshot", "", "receipt digest for pagination or reference resolution")
	offset := f.Int("offset", 0, "section offset")
	limit := f.Int("limit", 50, "page size; sections 1–100, other pages 1–50")
	operation := f.String("operation", "sections", "sections, overview, section, section-reference, references, section-readiness, search, diagnostics, concepts, concept-edges, concept-layers, concept-findings, coverage, coverage-search, dependencies, dependency-impact, dependency-edges, editorial, editorial-registry, pdf-index, pdf-destinations, pdf-comparison, pdf-preview, readiness, evidence, quality, knowledge-overview, knowledge-nodes, knowledge-neighborhood, knowledge-impact, knowledge-atlas, knowledge-coverage, knowledge-editorial")
	envelope := f.Bool("envelope", false, "emit versioned shared service envelope")
	cursor := f.String("cursor", "", "receipt-bound continuation cursor")
	filter := f.String("filter", "", "exact report filter")
	query := f.String("query", "", "literal manuscript search")
	node := f.Int("node-index", -1, "section node index, or physical page for pdf-preview")
	graphDigest := f.String("graph-digest", "", "exact knowledge graph digest")
	startKind := f.String("start-kind", "", "knowledge node kind")
	startNamespace := f.String("start-namespace", "", "entry namespace for scoped graph nodes")
	startKey := f.String("start-key", "", "exact graph node key")
	direction := f.String("direction", "", "outgoing, incoming or both")
	predicate := f.String("predicate", "", "exact graph relationship type")
	maxEdges := f.Int("max-edges", 0, "graph traversal edge budget (default 128)")
	maxHops := f.Int("max-hops", 2, "graph traversal depth, 0–16")
	maxBytes := f.Int("max-bytes", 0, "graph traversal response byte budget")
	return cliInspectOptions{
		largeKnowledge: largeKnowledge,
		root:           root,
		plan:           plan,
		dir:            dir,
		edition:        edition,
		snapshot:       snapshot,
		offset:         offset,
		limit:          limit,
		operation:      operation,
		envelope:       envelope,
		cursor:         cursor,
		filter:         filter,
		query:          query,
		node:           node,
		graphDigest:    graphDigest,
		startKind:      startKind,
		startNamespace: startNamespace,
		startKey:       startKey,
		direction:      direction,
		predicate:      predicate,
		maxEdges:       maxEdges,
		maxHops:        maxHops,
		maxBytes:       maxBytes,
	}
}
