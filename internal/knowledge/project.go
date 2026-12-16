package knowledge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strconv"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

const MaxProjectionInputBytes = 8 << 20

// ReportInput binds exact bytes to an expected digest supplied by the
// caller. Only a later service may establish that the digest came from
// a current verified receipt. Projection never reads paths.
type ReportInput struct {
	Bytes  []byte
	SHA256 string
}

// ProjectionInput supports a single document entry and its concept report.
// Dependency data may describe additional configured entries; only its
// recorded relations, not their document structure, are projected.
type ProjectionInput struct {
	Scope        Scope
	Document     ReportInput
	Concepts     ReportInput
	Dependencies ReportInput
	Release      bool
}

// Projection retains authoritative negative findings and the global matching
// rules used by dependency impact. It does not claim complete publication
// coverage. Source digest references in Graph identify exact source bytes.
type Projection struct {
	Graph                      *Graph
	Entry                      string
	ConceptFindings            []concepts.Finding
	DocumentFindings           []string
	GlobalDependencies         []string
	GlobalPrefixes             []string
	UnprojectedDefinitionIDs   []string
	UnprojectedPrerequisites   int
	UnprojectedCrossReferences int
	UnownedInline              map[string]int
	IncludeEvidenceAvailable   bool
	UnprojectedConceptEvents   int

	documentFingerprint   string
	dependencyDigest      string
	dependencyGraphDigest string
	globalDependencies    []string
	globalPrefixes        []string
}

func checkedReport(in ReportInput) error {
	if !digest(in.SHA256) || len(in.Bytes) == 0 {
		return fmt.Errorf("%w: report identity", ErrInvalid)
	}
	sum := sha256.Sum256(in.Bytes)
	if hex.EncodeToString(sum[:]) != in.SHA256 {
		return fmt.Errorf("%w: report digest mismatch", ErrInvalid)
	}
	return nil
}

func decodeConcepts(raw []byte) (concepts.Report, error) {
	var r concepts.Report
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("%w: trailing concept data", ErrInvalid)
	}
	if r.SchemaVersion != 1 || r.Vertices == nil || r.Edges == nil ||
		r.Events == nil || r.Findings == nil || r.Topological == nil || r.Layers == nil {
		return r, fmt.Errorf("%w: concept report shape", ErrInvalid)
	}
	return r, nil
}

func confirmConceptReport(d document.Document, r concepts.Report, release bool) error {
	registry := make(map[string]concepts.Concept, len(r.Vertices))
	for _, v := range r.Vertices {
		if _, exists := registry[v.ID]; exists {
			return fmt.Errorf("%w: duplicate concept vertex", ErrInvalid)
		}
		registry[v.ID] = v.Concept
	}
	anchors := map[string]string{}
	for _, a := range d.Anchors() {
		anchors[a] = d.Entry
	}
	expected := concepts.Analyze(registry, anchors, concepts.Events(d, 0), release)
	for _, finding := range d.Findings() {
		expected.Findings = append(expected.Findings, concepts.Finding{Where: d.Entry, Message: finding})
	}
	if !reflect.DeepEqual(expected, r) {
		return fmt.Errorf("%w: concept report does not match document and declared registry", ErrInvalid)
	}
	return nil
}

type builder struct {
	capacity Capacity
	nodes    map[ID][]Reference
	edges    map[edgeID][]Reference
}

func newBuilder(capacity Capacity) *builder {
	return &builder{capacity: capacity, nodes: map[ID][]Reference{}, edges: map[edgeID][]Reference{}}
}

func addReference(refs []Reference, ref Reference) ([]Reference, error) {
	for _, old := range refs {
		if old == ref {
			return refs, nil
		}
	}
	if len(refs) >= MaxReferences {
		return nil, ErrLimit
	}
	return append(refs, ref), nil
}

func (b *builder) node(id ID, ref Reference) error {
	if !validID(id) || !validReference(ref) {
		return ErrInvalid
	}
	if _, exists := b.nodes[id]; !exists && len(b.nodes) >= b.capacity.nodes {
		return ErrLimit
	}
	refs, err := addReference(b.nodes[id], ref)
	if err != nil {
		return err
	}
	b.nodes[id] = refs
	return nil
}

// ensure adds an identity reference only if absent. Detailed evidence for
// each observation belongs on its relation, not repeated on a file node.
func (b *builder) ensure(id ID, ref Reference) error {
	if _, exists := b.nodes[id]; exists {
		return nil
	}
	return b.node(id, ref)
}

func (b *builder) edge(s, t ID, p Predicate, ref Reference) error {
	key := edgeID{s, t, p}
	if _, exists := b.edges[key]; !exists && len(b.edges) >= MaxEdges {
		return ErrLimit
	}
	refs, err := addReference(b.edges[key], ref)
	if err != nil {
		return err
	}
	b.edges[key] = refs
	return nil
}

func (b *builder) finish(ctx context.Context, scope Scope) (*Graph, error) {
	nodes := make([]Node, 0, len(b.nodes))
	edges := make([]Edge, 0, len(b.edges))
	for id, refs := range b.nodes {
		nodes = append(nodes, Node{ID: id, References: refs})
	}
	for id, refs := range b.edges {
		edges = append(edges, Edge{Source: id.Source, Target: id.Target, Predicate: id.Predicate, References: refs})
	}
	return b.capacity.build(ctx, scope, nodes, edges)
}

func reportRef(artifact string, in ReportInput, locator, precision, basis string) Reference {
	return Reference{Artifact: artifact, Digest: in.SHA256, Locator: locator, Precision: precision, Basis: basis}
}

func rowLocator(name string, i int) string {
	return name + "/" + strconv.Itoa(i)
}

// Project builds a bounded single-entry view from exact report bytes.
// All report provenance is descriptive, not authenticated. The dependency
// decoder checks shape, not a sealed receipt; freshness and scope binding
// remain explicit requirements for K5.
func Project(ctx context.Context, in ProjectionInput) (*Projection, error) {
	return DefaultCapacity().Project(ctx, in)
}

// Project applies one capacity to report admission and the entire base graph.
func (capacity Capacity) Project(ctx context.Context, in ProjectionInput) (*Projection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validScope(in.Scope) {
		return nil, ErrInvalid
	}
	total := 0
	for _, input := range []ReportInput{in.Document, in.Concepts, in.Dependencies} {
		if len(input.Bytes) > capacity.projectionBytes-total {
			return nil, ErrLimit
		}
		total += len(input.Bytes)
		if err := checkedReport(input); err != nil {
			return nil, err
		}
	}
	d, err := document.Decode(in.Document.Bytes)
	if err != nil {
		return nil, err
	}
	if d.Parser == nil {
		return nil, fmt.Errorf("%w: parser identity required", ErrInvalid)
	}
	c, err := decodeConcepts(in.Concepts.Bytes)
	if err != nil {
		return nil, err
	}
	g, err := validation.DecodeDependencyGraph(in.Dependencies.Bytes)
	if err != nil {
		return nil, err
	}
	if len(d.Nodes) > capacity.nodes || len(d.Inline) > MaxEdges || len(d.Catalog) > capacity.nodes ||
		len(c.Vertices) > capacity.nodes || len(c.Edges) > MaxEdges || len(c.Events) > MaxEdges {
		return nil, ErrLimit
	}
	if err := confirmConceptReport(d, c, in.Release); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := &Projection{
		Entry: d.Entry, ConceptFindings: c.Findings, DocumentFindings: d.Findings(),
		GlobalDependencies: g.GlobalDependencies, GlobalPrefixes: g.GlobalPrefixes,
		UnprojectedDefinitionIDs: []string{}, UnownedInline: d.UnownedInline,
		IncludeEvidenceAvailable: d.IncludeEvents != nil,
	}
	b := newBuilder(capacity)
	if err := projectDocument(ctx, b, in.Document, d, p); err != nil {
		return nil, err
	}
	if err := projectIncludes(ctx, b, in.Document, d); err != nil {
		return nil, err
	}
	if err := projectConcepts(ctx, b, in.Concepts, d, c, p); err != nil {
		return nil, err
	}
	if err := projectDependencies(ctx, b, in.Dependencies, d.Entry, g); err != nil {
		return nil, err
	}
	p.Graph, err = b.finish(ctx, in.Scope)
	if err != nil {
		return nil, err
	}
	p.documentFingerprint = inventory.DocumentFingerprint(d)
	p.dependencyDigest = in.Dependencies.SHA256
	p.dependencyGraphDigest = p.Graph.Digest()
	p.globalDependencies = append([]string(nil), g.GlobalDependencies...)
	p.globalPrefixes = append([]string(nil), g.GlobalPrefixes...)
	return p, nil
}

func projectDocument(ctx context.Context, b *builder, input ReportInput, d document.Document, p *Projection) error {
	ref := func(loc, precision string) Reference {
		return reportRef("document.json", input, loc, precision, "observed")
	}
	entry := ID{Kind: Entry, Key: d.Entry}
	if err := b.node(entry, ref("entry", "record")); err != nil {
		return err
	}
	block := func(i int) ID {
		return ID{Kind: Block, Namespace: d.Entry, Key: strconv.Itoa(i)}
	}
	anchor := func(key string) ID {
		return ID{Kind: Anchor, Namespace: d.Entry, Key: key}
	}
	for i, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return err
		}
		r := ref(rowLocator("nodes", i), "block")
		k := block(i)
		if err := b.node(k, r); err != nil {
			return err
		}
		parent := entry
		if n.Parent != nil {
			parent = block(*n.Parent)
		}
		if err := b.edge(parent, k, Contains, r); err != nil {
			return err
		}
		if n.ID != "" {
			a := anchor(n.ID)
			if err := b.ensure(a, r); err != nil {
				return err
			}
			if err := b.edge(k, a, HasBlockAnchor, r); err != nil {
				return err
			}
		}
		if n.Path != "" {
			f := ID{Kind: File, Key: n.Path}
			if err := b.ensure(f, r); err != nil {
				return err
			}
			if err := b.edge(k, f, SourceFile, r); err != nil {
				return err
			}
		}
	}
	for i, key := range d.Catalog {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := b.ensure(anchor(key), ref(rowLocator("anchors", i), "record")); err != nil {
			return err
		}
	}
	planned := make(map[string]int, len(d.PlannedDestinations))
	for i, id := range d.PlannedDestinations {
		planned[id] = i
	}
	for i, event := range d.Inline {
		if err := ctx.Err(); err != nil {
			return err
		}
		if event.Kind != "xref" {
			continue
		}
		external, _ := event.Attributes["path"].(string)
		key, _ := event.Attributes["refid"].(string)
		if external != "" || key == "" {
			p.UnprojectedCrossReferences++
			continue
		}
		precision := event.SourcePrecision
		if precision != "block" {
			precision = "unknown"
		}
		r := ref(rowLocator("inline", i), precision)
		a, pred := anchor(key), ReferencesAnchor
		if _, exists := b.nodes[a]; !exists {
			a.Kind, pred = UnresolvedAnchor, UnresolvedReference
			anchorRef := r
			if i, ok := planned[key]; ok {
				a.Kind, pred = PlannedAnchor, PlannedReference
				anchorRef = reportRef("document.json", input, rowLocator("planned_destinations", i), "record", "declared")
			}
			if err := b.ensure(a, anchorRef); err != nil {
				return err
			}
		}
		if err := b.edge(block(event.Owner), a, pred, r); err != nil {
			return err
		}
	}
	return nil
}

func projectConcepts(ctx context.Context, b *builder, input ReportInput, d document.Document, c concepts.Report, p *Projection) error {
	ref := func(loc string) Reference {
		return reportRef("concepts.json", input, loc, "record", "declared")
	}
	for i, v := range c.Vertices {
		if err := ctx.Err(); err != nil {
			return err
		}
		k := ID{Kind: Concept, Key: v.ID}
		r := ref(rowLocator("vertices", i))
		if err := b.node(k, r); err != nil {
			return err
		}
		a := ID{Kind: Anchor, Namespace: d.Entry, Key: v.DefinedAt}
		if _, exists := b.nodes[a]; !exists {
			p.UnprojectedDefinitionIDs = append(p.UnprojectedDefinitionIDs, v.ID)
			if label(v.DefinedAt) {
				a.Kind = UnresolvedAnchor
				if err := b.ensure(a, r); err != nil {
					return err
				}
				if err := b.edge(k, a, DeclaresMissingDefinition, r); err != nil {
					return err
				}
			}
		} else if err := b.edge(k, a, DeclaresDefinitionAt, r); err != nil {
			return err
		}
	}
	for i, e := range c.Edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := b.edge(ID{Kind: Concept, Key: e.Prerequisite}, ID{Kind: Concept, Key: e.Dependent}, PrerequisiteOf, ref(rowLocator("edges", i))); err != nil {
			return err
		}
	}
	for i, v := range c.Vertices {
		for j, prior := range v.Requires {
			if err := ctx.Err(); err != nil {
				return err
			}
			if _, exists := b.nodes[ID{Kind: Concept, Key: prior}]; !exists {
				p.UnprojectedPrerequisites++
				if label(prior) {
					a := ID{Kind: UnresolvedConcept, Key: prior}
					r := ref(rowLocator("vertices", i) + "/" + rowLocator("requires", j))
					if err := b.ensure(a, r); err != nil {
						return err
					}
					if err := b.edge(a, ID{Kind: Concept, Key: v.ID}, DeclaresUnknownPrerequisite, r); err != nil {
						return err
					}
				}
			}
		}
	}
	return projectConceptEvents(ctx, b, input, d, c, p)
}

func projectDependencies(ctx context.Context, b *builder, input ReportInput, entry string, g validation.DependencyGraph) error {
	found := false
	ref := func(loc string) Reference {
		return reportRef("dependency-graph.json", input, loc, "record", "observed")
	}
	for i, row := range g.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		found = found || row.Entry == entry
		loc := rowLocator("entries", i)
		e := ID{Kind: Entry, Key: row.Entry}
		if err := b.ensure(e, ref(loc)); err != nil {
			return err
		}
		for _, group := range []struct {
			name  string
			pred  Predicate
			files []string
		}{
			{"required", RequiresFile, row.Required},
			{"missing_optional", MissingOptionalFile, row.MissingOptional},
		} {
			for j, name := range group.files {
				if err := ctx.Err(); err != nil {
					return err
				}
				r := ref(loc + "/" + rowLocator(group.name, j))
				f := ID{Kind: File, Key: name}
				if err := b.ensure(f, r); err != nil {
					return err
				}
				if err := b.edge(f, e, group.pred, r); err != nil {
					return err
				}
			}
		}
	}
	if !found {
		return fmt.Errorf("%w: document entry missing from dependency report", ErrInvalid)
	}
	return nil
}
