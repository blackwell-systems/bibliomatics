package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Each of 80 files contains a chapter with 19 subsections. Every heading
// has 19 paragraphs, each with its own source location and recorded prose.
func largeReports(t testing.TB) knowledge.ProjectionInput {
	t.Helper()
	d := document.Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "reference.adoc",
		Parser: &document.Parser{Name: "synthetic", Version: "1"}, Inline: []document.Inline{},
	}
	for i := range 80 {
		path := fmt.Sprintf("modules/instrument-%03d.adoc", i)
		d.Includes = append(d.Includes, path)
		chapter := len(d.Nodes)
		for j := range 20 {
			section := len(d.Nodes)
			id := fmt.Sprintf("instrument-%03d-setting-%02d", i, j)
			d.Catalog = append(d.Catalog, id)
			line := j*40 + 1
			heading := document.Node{Kind: "section", ID: id, Title: id, Path: path, Line: &line}
			if j > 0 {
				heading.Parent = &chapter
			}
			d.Nodes = append(d.Nodes, heading)
			for k := range 19 {
				n := line + 2*(k+1)
				prose := fmt.Sprintf("Calibration sample %d for %s. ", k, id) + strings.Repeat("Read the gauge after the indicator settles. Record the reading in the calibration table. ", 3)
				d.Nodes = append(d.Nodes, document.Node{
					Kind: "paragraph", Path: path, Line: &n, Parent: &section,
					Attributes: map[string]any{"prose_source": prose},
				})
			}
		}
	}
	report := func(v any) knowledge.ReportInput {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return graphReportInput(raw)
	}
	c := concepts.Analyze(nil, nil, concepts.Events(d, 0), true)
	deps := validation.DependencyGraph{
		SchemaVersion: 1, GlobalDependencies: []string{}, GlobalPrefixes: []string{},
		Entries: []validation.EntryDependencies{{
			Entry: d.Entry, Required: append([]string{d.Entry}, d.Includes...), MissingOptional: []string{},
		}},
	}
	return knowledge.ProjectionInput{
		Scope: knowledge.Scope{Publication: "synthetic", Edition: "large", Snapshot: strings.Repeat("a", 64)}, Release: true,
		Document: report(d), Concepts: report(c), Dependencies: report(deps),
	}
}

func largeInspection(t testing.TB, in knowledge.ProjectionInput) *Inspection {
	t.Helper()
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"document.json", "concepts.json", "dependency-graph.json"}
	plan := evidence.Plan{
		SchemaVersion: 1, Edition: "large", Inputs: names, Required: names,
		Command: []string{exe, "-test.run=^TestLargeReportProcess$", "--", "{output}"},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"plan.json": raw, "document.json": in.Document.Bytes,
		"concepts.json": in.Concepts.Bytes, "dependency-graph.json": in.Dependencies.Bytes,
	} {
		if err := os.WriteFile(filepath.Join(string(root), name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := evidence.Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	s, err := Bind(Binding{Root: string(root), Plan: "plan.json", Run: "run", Edition: "large", Capabilities: KnowledgeReadCapabilities})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLargeReportProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" {
		return
	}
	dir := os.Args[len(os.Args)-1]
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"document.json", "concepts.json", "dependency-graph.json"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func lastParagraph(digest string) knowledge.Traversal {
	return knowledge.Traversal{
		GraphDigest: digest,
		Start:       knowledge.ID{Kind: knowledge.Block, Namespace: "reference.adoc", Key: "31999"},
		Nodes:       3, Edges: 2, Direction: knowledge.Both, Hops: 1, Bytes: knowledge.MaxQueryBytes,
	}
}

func TestLargeKnowledge(t *testing.T) {
	ctx := context.Background()
	in := largeReports(t)
	if _, err := knowledge.Project(ctx, in); !errors.Is(err, knowledge.ErrLimit) {
		t.Fatal("default admission", err)
	}
	base := largeInspection(t, in)
	s := base.WithLargeKnowledge()
	if _, err := DecodeQueryRequest([]byte(`{"operation":"knowledge-overview","large_knowledge":true}`)); err == nil {
		t.Fatal("query controlled capacity")
	}
	if _, err := s.KnowledgeOverview(evidence.WithReadBudget(ctx, 1)); !errors.Is(err, evidence.ErrReadBudget) {
		t.Fatal("read budget", err)
	}
	if _, err := base.KnowledgeOverview(ctx); !errors.Is(err, evidence.ErrFileLimit) {
		t.Fatal("default binding changed", err)
	}
	if _, err := s.KnowledgeEditorial(ctx, GraphPageRequest{}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal("authority changed", err)
	}
	got, err := s.KnowledgeOverview(ctx)
	if err != nil || got.Data == nil || got.Data.Nodes != 32000+1600+81+1 || got.Data.Edges != 64000+1600+81 {
		t.Fatalf("overview %+v %s %v", got.Data, got.Status, err)
	}
	sha, g := got.Evidence.ReceiptSHA256, got.Data.GraphDigest
	req := GraphPageRequest{Snapshot: sha, GraphDigest: g, Offset: got.Data.Nodes - 2, Limit: 2}
	page, err := s.KnowledgeNodes(ctx, req)
	if err != nil || page.Data == nil || len(page.Data.IDs) != 2 || page.Data.Total != got.Data.Nodes || page.Data.NextOffset != nil {
		t.Fatal(page, err)
	}
	req.GraphDigest = strings.Repeat("0", 64)
	if _, err := s.KnowledgeNodes(ctx, req); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("graph", err)
	}
	q := lastParagraph(g)
	if _, err := s.KnowledgeNeighborhood(ctx, req.GraphDigest, q); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("receipt", err)
	}
	result, err := s.KnowledgeNeighborhood(ctx, sha, q)
	if err != nil || result.Data == nil || len(result.Data.Edges) != 2 {
		t.Fatal(result, err)
	}
	for _, e := range result.Data.Edges {
		if len(e.References) != 1 || e.References[0].Digest != in.Document.SHA256 || e.References[0].Locator != "nodes/31999" {
			t.Fatal(e)
		}
		switch e.Predicate {
		case knowledge.SourceFile:
			if e.Target.Key != "modules/instrument-079.adoc" {
				t.Fatal(e)
			}
		case knowledge.Contains:
			if e.Source.Key != "31980" {
				t.Fatal(e)
			}
		default:
			t.Fatal(e)
		}
	}
	q.Bytes++
	if _, err := s.KnowledgeNeighborhood(ctx, sha, q); !errors.Is(err, ErrResponseLimit) {
		t.Fatal("query cap", err)
	}
}

func BenchmarkLargeKnowledge(b *testing.B) {
	in := largeReports(b)
	ctx := context.Background()
	b.Run("project", func(b *testing.B) {
		var p *knowledge.Projection
		var err error
		for i := 0; i < b.N; i++ {
			p, err = knowledge.LargeCapacity().Project(ctx, in)
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		b.ReportMetric(float64(len(in.Document.Bytes)+len(in.Concepts.Bytes)+len(in.Dependencies.Bytes)), "report-B")
		b.ReportMetric(float64(len(p.Graph.CanonicalJSON())), "graph-B")
	})
	b.Run("traverse", func(b *testing.B) {
		p, err := knowledge.LargeCapacity().Project(ctx, in)
		if err != nil {
			b.Fatal(err)
		}
		q := lastParagraph(p.Graph.Digest())
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := p.Graph.Traverse(ctx, q); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("sealed", func(b *testing.B) {
		s := largeInspection(b, in).WithLargeKnowledge()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			r, err := s.Query(ctx, QueryRequest{Operation: "knowledge-overview"})
			if err != nil || r.Status != "current" {
				b.Fatal(r.Status, err)
			}
		}
	})
}
