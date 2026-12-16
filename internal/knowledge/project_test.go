package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

func inputBytes(raw []byte) ReportInput {
	sum := sha256.Sum256(raw)
	return ReportInput{Bytes: raw, SHA256: hex.EncodeToString(sum[:])}
}

func inputJSON(t *testing.T, value any) ReportInput {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return inputBytes(raw)
}

func projectionFixture(t *testing.T, reversed bool) ProjectionInput {
	t.Helper()
	d := document.Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser: &document.Parser{Name: "fixture", Version: "1"},
		Nodes: []document.Node{
			{Kind: "section", ID: "base", Path: "book.adoc", Attributes: map[string]any{"booktool-defines": "base"}},
			{Kind: "section", ID: "dependent", Path: "book.adoc", Attributes: map[string]any{"booktool-defines": "dependent"}},
		},
		Includes: []string{}, Catalog: []string{"base", "dependent"},
		Inline: []document.Inline{{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "missing"}}},
	}
	if reversed {
		d.Nodes[0], d.Nodes[1] = d.Nodes[1], d.Nodes[0]
	}
	registry := map[string]concepts.Concept{
		"base":      {DefinedAt: "base", Requires: []string{}},
		"dependent": {DefinedAt: "dependent", Requires: []string{"base"}},
	}
	c := concepts.Analyze(registry, map[string]string{"base": d.Entry, "dependent": d.Entry}, concepts.Events(d, 0), true)
	for _, finding := range d.Findings() {
		c.Findings = append(c.Findings, concepts.Finding{Where: d.Entry, Message: finding})
	}
	g := validation.DependencyGraph{
		SchemaVersion: 1,
		Entries: []validation.EntryDependencies{
			{Entry: "book.adoc", Required: []string{"book.adoc"}, MissingOptional: []string{"optional.adoc"}},
		},
		GlobalDependencies: []string{"config.json"}, GlobalPrefixes: []string{"assets/"},
	}
	return ProjectionInput{
		Scope:        Scope{"fixture", "light", strings.Repeat("a", 64)},
		Document:     inputJSON(t, d),
		Concepts:     inputJSON(t, c),
		Dependencies: inputJSON(t, g),
		Release:      true,
	}
}

func TestProjectionAndNegativeEvidence(t *testing.T) {
	ctx := context.Background()
	in := projectionFixture(t, false)
	a, err := Project(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Project(ctx, in)
	if err != nil || a.Graph.Digest() != b.Graph.Digest() {
		t.Fatal("nondeterministic projection", err)
	}
	counts := map[Predicate]int{}
	for _, e := range a.Graph.data.Edges {
		counts[e.Predicate]++
		if len(e.References) == 0 {
			t.Fatal("missing provenance")
		}
	}
	if counts[PrerequisiteOf] != 1 || counts[DeclaresDefinitionAt] != 2 ||
		counts[MissingOptionalFile] != 1 || counts[UnresolvedReference] != 1 ||
		counts[Contains] != 2 || len(a.DocumentFindings) == 0 || len(a.GlobalPrefixes) != 1 {
		t.Fatal(counts, a.DocumentFindings, a.GlobalPrefixes)
	}
	reversed := projectionFixture(t, true)
	bad, err := Project(ctx, reversed)
	if err != nil || len(bad.ConceptFindings) <= len(a.ConceptFindings) {
		t.Fatal("negative evidence lost", err)
	}
	in.Concepts = reversed.Concepts
	if _, err := Project(ctx, in); !errors.Is(err, ErrInvalid) {
		t.Fatal("mixed concept report accepted", err)
	}
	in = projectionFixture(t, false)
	in.Document.SHA256 = strings.Repeat("f", 64)
	if _, err := Project(ctx, in); !errors.Is(err, ErrInvalid) {
		t.Fatal("digest mismatch accepted", err)
	}
}

func TestPublicProjection(t *testing.T) {
	dir := os.Getenv("BIBLIOMATICS_KNOWLEDGE_FIXTURE")
	if dir == "" {
		t.Skip("run dedicated public parser acceptance")
	}
	read := func(name string) ReportInput {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return inputBytes(raw)
	}
	in := ProjectionInput{
		Scope:        Scope{"public-acceptance", "default", strings.Repeat("a", 64)},
		Document:     read("document.json"),
		Concepts:     read("concepts.json"),
		Dependencies: read("dependency-graph.json"),
		Release:      true,
	}
	p, err := Project(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[Predicate]int{}
	for _, e := range p.Graph.data.Edges {
		counts[e.Predicate]++
	}
	if counts[PrerequisiteOf] != 1 || counts[ReferencesAnchor] < 2 ||
		counts[RequiresFile] < 1 || len(p.ConceptFindings) != 0 {
		t.Fatal(counts, p.ConceptFindings)
	}
	n, e := p.Graph.Counts()
	t.Logf("public projection: nodes=%d edges=%d canonical_bytes=%d", n, e, len(p.Graph.CanonicalJSON()))
}

func TestPlannedReferenceProjection(t *testing.T) {
	in := projectionFixture(t, false)
	d, err := document.Decode(in.Document.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	d.PlannedDestinations = []string{"missing"}
	b := newBuilder(DefaultCapacity())
	p := &Projection{}
	if err := projectDocument(context.Background(), b, inputJSON(t, d), d, p); err != nil {
		t.Fatal(err)
	}
	target := ID{Kind: PlannedAnchor, Namespace: d.Entry, Key: "missing"}
	if refs := b.nodes[target]; len(refs) != 1 || refs[0].Basis != "declared" {
		t.Fatal(refs)
	}
	found := false
	for edge := range b.edges {
		if edge.Target == target && edge.Predicate == PlannedReference {
			found = true
		}
	}
	if !found {
		t.Fatal("no incoming planned-reference edge")
	}
	g, err := b.finish(context.Background(), in.Scope)
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.Traverse(context.Background(), Traversal{
		GraphDigest: g.Digest(), Start: target, Direction: Incoming,
		Predicates: []Predicate{PlannedReference}, Nodes: 8, Edges: 8, Hops: 1, Bytes: MaxQueryBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Edges) != 1 || len(got.Nodes) != 2 || got.Edges[0].Target != target || got.Edges[0].Predicate != PlannedReference {
		t.Fatalf("unexpected incoming traversal: %+v", got)
	}
}

// Truncated concept marker events are reported by the analyzer and never
// projected as declared relationships (#18).
func TestTruncatedConceptMarkersAreNotProjected(t *testing.T) {
	d := document.Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser: &document.Parser{Name: "fixture", Version: "1"},
		Nodes: []document.Node{
			{Kind: "section", ID: "base", Path: "book.adoc", Attributes: map[string]any{"booktool-defines": "base", "booktool-defines-truncated": "dependent"}},
		},
		Includes: []string{}, Catalog: []string{"base"}, Inline: []document.Inline{},
	}
	registry := map[string]concepts.Concept{
		"base":      {DefinedAt: "base", Requires: []string{}},
		"dependent": {DefinedAt: "base", Requires: []string{}},
	}
	c := concepts.Analyze(registry, map[string]string{"base": d.Entry, "dependent": d.Entry}, concepts.Events(d, 0), false)
	g := validation.DependencyGraph{SchemaVersion: 1, Entries: []validation.EntryDependencies{{Entry: "book.adoc", Required: []string{"book.adoc"}, MissingOptional: []string{}}}, GlobalDependencies: []string{}, GlobalPrefixes: []string{}}
	p, err := Project(context.Background(), ProjectionInput{
		Scope:        Scope{"fixture", "light", strings.Repeat("a", 64)},
		Document:     inputJSON(t, d),
		Concepts:     inputJSON(t, c),
		Dependencies: inputJSON(t, g),
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.UnprojectedConceptEvents != 1 {
		t.Fatalf("unprojected concept events %d", p.UnprojectedConceptEvents)
	}
}
