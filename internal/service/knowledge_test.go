package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/knowledge"
)

func TestKnowledgeInspection(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	got, err := s.KnowledgeOverview(ctx)
	if err != nil || got.Status != "incomplete" || got.Data != nil {
		t.Fatal(got, err)
	}
	denied, err := NewInspectionWithCapabilities(root, "plan.json", "run", ReadEvidence|ReadSections)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := denied.KnowledgeOverview(ctx); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal("graph capability bypass", err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	got, err = s.KnowledgeOverview(ctx)
	if err != nil || got.Status != "current" || got.Data == nil || got.Data.Nodes == 0 {
		t.Fatal(got, err)
	}
	sha, g := got.Evidence.ReceiptSHA256, got.Data.GraphDigest
	if got.Data.Scope.Snapshot != sha || got.Data.Scope.Edition != "light" ||
		strings.Contains(got.Data.Scope.Publication, string(root)) {
		t.Fatal("incorrect graph scope", got.Data.Scope)
	}
	page, err := s.KnowledgeNodes(ctx, GraphPageRequest{Snapshot: sha, GraphDigest: g, Limit: 1})
	if err != nil || page.Data == nil || len(page.Data.IDs) != 1 || page.Data.NextOffset == nil {
		t.Fatal(page, err)
	}
	req := knowledge.Traversal{
		GraphDigest: g, Start: knowledge.ID{Kind: knowledge.Concept, Key: "first"},
		Direction: knowledge.Outgoing, Predicates: []knowledge.Predicate{knowledge.PrerequisiteOf},
		Nodes: 8, Edges: 8, Hops: 4, Bytes: knowledge.MaxQueryBytes,
	}
	neighbors, err := s.KnowledgeNeighborhood(ctx, sha, req)
	if err != nil || neighbors.Data == nil || len(neighbors.Data.Nodes) != 2 || len(neighbors.Data.Edges) != 1 {
		t.Fatal(neighbors, err)
	}
	impact, err := s.KnowledgeImpact(ctx, sha, g, []string{"shared.adoc"})
	if err != nil || impact.Data == nil || !reflect.DeepEqual(impact.Data.Entries, []string{"book.adoc", "other.adoc"}) {
		t.Fatal(impact, err)
	}
	if _, err := s.KnowledgeNodes(ctx, GraphPageRequest{Snapshot: sha, GraphDigest: strings.Repeat("0", 64), Limit: 1}); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("wrong graph identity", err)
	}
	if _, err := s.KnowledgeNeighborhood(ctx, strings.Repeat("0", 64), req); !errors.Is(err, ErrStaleCursor) {
		t.Fatal("wrong receipt identity", err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	neighbors, err = s.KnowledgeNeighborhood(ctx, sha, req)
	if err != nil || neighbors.Status != "stale" || neighbors.Data != nil {
		t.Fatal("stale data exposed", neighbors, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if result, err := s.KnowledgeOverview(canceled); !errors.Is(err, context.Canceled) || result.Data != nil {
		t.Fatal(result, err)
	}
}

func TestPublicKnowledgeInspection(t *testing.T) {
	root := os.Getenv("BIBLIOMATICS_KNOWLEDGE_ROOT")
	if root == "" {
		t.Skip("run sealed public publishing acceptance")
	}
	s, err := Bind(Binding{
		Root: root, Plan: "examples/acceptance/evidence-plan.json", Run: "build/acceptance",
		Edition: "light-dark-repeat", Capabilities: graphReadCapabilities,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	got, err := s.KnowledgeOverview(ctx)
	if err != nil || got.Status != "current" || got.Data == nil || got.Data.Nodes < 25 || got.Data.Edges < 49 {
		t.Fatal(got, err)
	}
	sha, g := got.Evidence.ReceiptSHA256, got.Data.GraphDigest
	impact, err := s.KnowledgeImpact(ctx, sha, g, []string{"chapters/values.adoc"})
	if err != nil || impact.Data == nil || !reflect.DeepEqual(impact.Data.Entries, []string{"book.adoc"}) {
		t.Fatal(impact, err)
	}
	if _, err := s.KnowledgeCoverage(ctx, GraphPageRequest{Snapshot: sha, GraphDigest: g, Limit: 1}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal("coverage capability bypass", err)
	}
	authorized, err := Bind(Binding{
		Root: root, Plan: "examples/acceptance/evidence-plan.json", Run: "build/acceptance",
		Edition: "light-dark-repeat", Capabilities: graphReadCapabilities | ReadCoverage,
	})
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := authorized.KnowledgeCoverage(ctx, GraphPageRequest{Snapshot: sha, GraphDigest: g, Limit: 10})
	if err != nil || coverage.Data == nil || coverage.Data.Total == 0 || coverage.Data.BaseDigest != g {
		t.Fatal(coverage, err)
	}
	if _, err := s.KnowledgeEditorial(ctx, GraphPageRequest{Snapshot: sha, GraphDigest: g, Limit: 1}); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatal("editorial capability bypass", err)
	}
	editorialReader, err := Bind(Binding{
		Root: root, Plan: "examples/acceptance/evidence-plan.json", Run: "build/acceptance",
		Edition: "light-dark-repeat", Capabilities: graphReadCapabilities | ReadEditorial,
	})
	if err != nil {
		t.Fatal(err)
	}
	editorial, err := editorialReader.KnowledgeEditorial(ctx, GraphPageRequest{Snapshot: sha, GraphDigest: g, Limit: 10})
	if err != nil || editorial.Data == nil || len(editorial.Data.Registries) != 2 || editorial.Data.BaseDigest != g {
		t.Fatal(editorial, err)
	}
	t.Logf("sealed editorial overlay: %d declarations, digest %s", editorial.Data.Total, editorial.Data.GraphDigest)
	t.Logf("sealed coverage overlay: %d declarations, digest %s", coverage.Data.Total, coverage.Data.GraphDigest)
	t.Logf("sealed graph: %d nodes, %d relationships, receipt %s", got.Data.Nodes, got.Data.Edges, sha)
}

func TestKnowledgeRechecksEvidenceAfterProjection(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	result, err := graphQuery(ctx, s, "", func(_ context.Context, p *knowledge.Projection) (string, error) {
		if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed during query"), 0600); err != nil {
			return "", err
		}
		return p.Graph.Digest(), nil
	})
	if err != nil || result.Status != "stale" || result.Data != nil {
		t.Fatal("projection escaped freshness recheck", result, err)
	}
}

func TestKnowledgeDispatch(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	overview, err := s.KnowledgeOverview(ctx)
	if err != nil || overview.Data == nil {
		t.Fatal(overview, err)
	}
	sha, graph := overview.Evidence.ReceiptSHA256, overview.Data.GraphDigest
	for _, req := range []QueryRequest{
		{Operation: "knowledge-overview"},
		{Operation: "knowledge-nodes", Snapshot: sha, GraphDigest: graph},
		{Operation: "knowledge-atlas", Snapshot: sha, GraphDigest: graph},
		{Operation: "knowledge-atlas", Snapshot: sha, GraphDigest: graph, StartKind: "concept", StartKey: "first"},
		{Operation: "knowledge-neighborhood", Snapshot: sha, GraphDigest: graph, StartKind: "concept", StartKey: "first", Direction: "outgoing"},
		{Operation: "knowledge-impact", Snapshot: sha, GraphDigest: graph, Filter: "shared.adoc"},
	} {
		r, err := s.Query(ctx, req)
		if err != nil || r.Status != "current" || !reflect.DeepEqual(r.Artifacts, []string{"document.json", "concepts.json", "dependency-graph.json"}) {
			t.Fatal(req, r, err)
		}
	}
	focused, err := s.Query(ctx, QueryRequest{Operation: "knowledge-atlas", Snapshot: sha, GraphDigest: graph, StartKind: "concept", StartKey: "first"})
	if err != nil || !strings.Contains(string(focused.Payload), `"focus":"first"`) {
		t.Fatal("focused atlas", err)
	}
	for _, bad := range []QueryRequest{
		{Operation: "knowledge-atlas", Snapshot: sha, GraphDigest: graph, StartKind: "concept", StartKey: "absent"},
		{Operation: "knowledge-atlas", Snapshot: sha, GraphDigest: graph, StartKind: "concept", StartKey: "first", Direction: "outgoing"},
		{Operation: "knowledge-atlas", Snapshot: sha, GraphDigest: graph, StartKind: "anchor", StartKey: "first"},
	} {
		if _, err := s.Query(ctx, bad); !errors.Is(err, ErrInvalidPage) {
			t.Fatal("accepted invalid atlas focus", bad, err)
		}
	}
	if _, err := s.Query(ctx, QueryRequest{Operation: "overview", GraphDigest: graph}); !errors.Is(err, ErrInvalidPage) {
		t.Fatal("graph arguments accepted for unrelated operation", err)
	}
	if _, err := DecodeQueryRequest([]byte(`{"operation":"knowledge-nodes","graph_digest":"a","graph_digest":"b"}`)); !errors.Is(err, ErrInvalidPage) {
		t.Fatal("duplicate graph argument", err)
	}
}
