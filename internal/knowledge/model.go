// Package knowledge defines a bounded internal publication graph projection.
// It does not read artifacts, establish evidence freshness or grant authority.
package knowledge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	SchemaVersion = 1
	MaxNodes      = 30000
	MaxEdges      = 150000
	MaxReferences = 16
	MaxLabelBytes = 4096
	MaxInputBytes = 4 << 20
	MaxGraphBytes = 8 << 20
)

var (
	ErrInvalid = errors.New("invalid knowledge graph")
	// ErrNotFound reports a requested node absent from the recorded graph.
	ErrNotFound = errors.New("knowledge graph node not found")
	ErrLimit    = errors.New("knowledge graph limit exceeded")
)

// Scope must come from a trusted caller. Snapshot is the lowercase hex
// SHA-256 identity of the enclosing snapshot, not an authorization token.
type Scope struct {
	Publication string `json:"publication"`
	Edition     string `json:"edition"`
	Snapshot    string `json:"snapshot"`
}

type Kind string

const (
	Concept           Kind = "concept"
	Anchor            Kind = "anchor"
	Block             Kind = "block"
	Entry             Kind = "entry"
	File              Kind = "file"
	UnresolvedAnchor  Kind = "unresolved_anchor"
	PlannedAnchor     Kind = "planned_anchor"
	UnresolvedConcept Kind = "unresolved_concept"
	IncludeDirective  Kind = "include_directive"
	APIDeclaration    Kind = "api_declaration"
	EditorialRegistry Kind = "editorial_registry"
	EditorialRecord   Kind = "editorial_record"
)

// ID is meaningful only within its graph Scope. Anchor/block namespaces
// identify an entry; a block key is a snapshot-local decimal node index.
type ID struct {
	Kind      Kind   `json:"kind"`
	Namespace string `json:"namespace"`
	Key       string `json:"key"`
}

type Predicate string

const (
	PrerequisiteOf              Predicate = "prerequisite_of"
	DeclaresDefinitionAt        Predicate = "declares_definition_at"
	Contains                    Predicate = "contains"
	HasBlockAnchor              Predicate = "has_block_anchor"
	SourceFile                  Predicate = "source_file"
	ReferencesAnchor            Predicate = "references_anchor"
	UnresolvedReference         Predicate = "unresolved_reference"
	PlannedReference            Predicate = "planned_reference"
	RequiresFile                Predicate = "requires_file"
	MissingOptionalFile         Predicate = "missing_optional_file"
	DeclaresMissingDefinition   Predicate = "declares_missing_definition"
	DeclaresUnknownPrerequisite Predicate = "declares_unknown_prerequisite"
	DefinesConcept              Predicate = "defines_concept"
	UsesConcept                 Predicate = "uses_concept"
	DefinesUnknownConcept       Predicate = "defines_unknown_concept"
	UsesUnknownConcept          Predicate = "uses_unknown_concept"
	HasIncludeDirective         Predicate = "has_include_directive"
	IncludeSourceFile           Predicate = "include_source_file"
	PresentInclude              Predicate = "present_include"
	MissingRequiredInclude      Predicate = "missing_required_include"
	MissingOptionalInclude      Predicate = "missing_optional_include"
	DeclaresCoverageAt          Predicate = "declares_coverage_at"
	UnresolvedCoverageAt        Predicate = "unresolved_coverage_at"
	RecordsEditorialEntry       Predicate = "records_editorial_entry"
	DeclaresEditorialAt         Predicate = "declares_editorial_at"
	UnresolvedEditorialAt       Predicate = "unresolved_editorial_at"
)

// Reference records a source claim, not a proof of source authenticity.
// Artifact is a relative report label, never file-read authority.
type Reference struct {
	Artifact  string `json:"artifact"`
	Digest    string `json:"sha256"`
	Locator   string `json:"locator"`
	Precision string `json:"precision"`
	Basis     string `json:"basis"`
}

type Node struct {
	ID         ID          `json:"id"`
	References []Reference `json:"references"`
}

type Edge struct {
	Source     ID          `json:"source"`
	Target     ID          `json:"target"`
	Predicate  Predicate   `json:"predicate"`
	References []Reference `json:"references"`
}

type records struct {
	SchemaVersion int    `json:"schema_version"`
	Scope         Scope  `json:"scope"`
	Nodes         []Node `json:"nodes"`
	Edges         []Edge `json:"edges"`
}

// Graph owns its canonical records. Only the constructor can establish a
// valid graph. A zero Graph is not a valid snapshot.
type Graph struct {
	data      records
	canonical []byte
	digest    string
}

func (g *Graph) Scope() Scope {
	return g.data.Scope
}

func (g *Graph) Digest() string {
	return g.digest
}

func (g *Graph) Counts() (int, int) {
	return len(g.data.Nodes), len(g.data.Edges)
}

func (g *Graph) CanonicalJSON() []byte {
	return bytes.Clone(g.canonical)
}

func label(s string) bool {
	return s != "" && len(s) <= MaxLabelBytes && utf8.ValidString(s) &&
		strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) == -1
}

func digest(s string) bool {
	if len(s) != sha256.Size*2 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func validScope(s Scope) bool {
	return label(s.Publication) && label(s.Edition) && digest(s.Snapshot)
}

func validID(id ID) bool {
	if !label(id.Key) {
		return false
	}
	switch id.Kind {
	case Concept, UnresolvedConcept, Entry, File:
		return id.Namespace == ""
	case Anchor, UnresolvedAnchor, PlannedAnchor:
		return label(id.Namespace)
	case APIDeclaration:
		return digest(id.Namespace)
	case EditorialRegistry:
		return id.Namespace == "" && (id.Key == "claims" || id.Key == "findings")
	case EditorialRecord:
		n, err := strconv.ParseUint(id.Key, 10, 32)
		return (id.Namespace == "claims" || id.Namespace == "findings") && err == nil && strconv.FormatUint(n, 10) == id.Key
	case Block, IncludeDirective:
		n, err := strconv.ParseUint(id.Key, 10, 32)
		return label(id.Namespace) && err == nil && strconv.FormatUint(n, 10) == id.Key
	default:
		return false
	}
}

func idLess(a, b ID) bool {
	if a.Kind != b.Kind {
		return a.Kind < b.Kind
	}
	if a.Namespace != b.Namespace {
		return a.Namespace < b.Namespace
	}
	return a.Key < b.Key
}

func validRelation(e Edge) bool {
	s, t := e.Source, e.Target
	sameEntry := s.Namespace == t.Namespace
	switch e.Predicate {
	case PrerequisiteOf:
		return s.Kind == Concept && t.Kind == Concept
	case RecordsEditorialEntry:
		return s.Kind == EditorialRegistry && t.Kind == EditorialRecord && s.Key == t.Namespace
	case DeclaresEditorialAt:
		return s.Kind == EditorialRecord && t.Kind == Anchor
	case UnresolvedEditorialAt:
		return s.Kind == EditorialRecord && t.Kind == UnresolvedAnchor
	case DeclaresCoverageAt:
		return s.Kind == APIDeclaration && t.Kind == Anchor
	case UnresolvedCoverageAt:
		return s.Kind == APIDeclaration && t.Kind == UnresolvedAnchor
	case DeclaresDefinitionAt:
		return s.Kind == Concept && t.Kind == Anchor
	case DeclaresMissingDefinition:
		return s.Kind == Concept && t.Kind == UnresolvedAnchor
	case DeclaresUnknownPrerequisite:
		return s.Kind == UnresolvedConcept && t.Kind == Concept
	case DefinesConcept, UsesConcept:
		return s.Kind == Block && t.Kind == Concept
	case DefinesUnknownConcept, UsesUnknownConcept:
		return s.Kind == Block && t.Kind == UnresolvedConcept
	case HasIncludeDirective:
		return s.Kind == Entry && t.Kind == IncludeDirective && s.Key == t.Namespace
	case IncludeSourceFile, PresentInclude, MissingRequiredInclude, MissingOptionalInclude:
		return s.Kind == IncludeDirective && t.Kind == File
	case Contains:
		return t.Kind == Block && ((s.Kind == Entry && s.Key == t.Namespace) ||
			(s.Kind == Block && sameEntry && s != t))
	case HasBlockAnchor, ReferencesAnchor:
		return s.Kind == Block && t.Kind == Anchor && sameEntry
	case UnresolvedReference:
		return s.Kind == Block && t.Kind == UnresolvedAnchor && sameEntry
	case PlannedReference:
		return s.Kind == Block && t.Kind == PlannedAnchor && sameEntry
	case SourceFile:
		return s.Kind == Block && t.Kind == File
	case RequiresFile, MissingOptionalFile:
		return s.Kind == File && t.Kind == Entry
	default:
		return false
	}
}

func validReference(r Reference) bool {
	if !label(r.Artifact) || path.Clean(r.Artifact) != r.Artifact ||
		path.IsAbs(r.Artifact) || r.Artifact == "." || r.Artifact == ".." ||
		strings.HasPrefix(r.Artifact, "../") || strings.ContainsAny(r.Artifact, "\\:") ||
		!digest(r.Digest) || !label(r.Locator) {
		return false
	}
	switch r.Precision {
	case "record", "block", "unknown":
	default:
		return false
	}
	return r.Basis == "declared" || r.Basis == "observed"
}

func referenceLess(a, b Reference) bool {
	if a.Artifact != b.Artifact {
		return a.Artifact < b.Artifact
	}
	if a.Digest != b.Digest {
		return a.Digest < b.Digest
	}
	if a.Locator != b.Locator {
		return a.Locator < b.Locator
	}
	if a.Precision != b.Precision {
		return a.Precision < b.Precision
	}
	return a.Basis < b.Basis
}

// Capacity is selected by a trusted operator, never decoded from a report
// or query. The two presets share edge, label, reference and query limits.
type Capacity struct {
	projectionBytes, inputBytes, graphBytes, nodes int
}

func DefaultCapacity() Capacity {
	return Capacity{
		projectionBytes: MaxProjectionInputBytes, inputBytes: MaxInputBytes,
		graphBytes: MaxGraphBytes, nodes: MaxNodes,
	}
}

func LargeCapacity() Capacity {
	return Capacity{
		projectionBytes: 32 << 20, inputBytes: 32 << 20,
		graphBytes: 64 << 20, nodes: 60_000,
	}
}

// ProjectionBytes caps the combined verified reads before decoding.
func (c Capacity) ProjectionBytes() int64 { return int64(c.projectionBytes) }

type budget struct {
	limit int
	used  int
}

func (b *budget) add(n int) error {
	if n > b.limit-b.used {
		return ErrLimit
	}
	b.used += n
	return nil
}

func (b *budget) id(id ID) error {
	if !validID(id) {
		return ErrInvalid
	}
	return b.add(len(id.Kind) + len(id.Namespace) + len(id.Key))
}

func (b *budget) references(refs []Reference) ([]Reference, error) {
	if len(refs) == 0 {
		return nil, ErrInvalid
	}
	if len(refs) > MaxReferences {
		return nil, ErrLimit
	}
	seen := make(map[Reference]bool, len(refs))
	for _, r := range refs {
		if !validReference(r) || seen[r] {
			return nil, ErrInvalid
		}
		seen[r] = true
		if err := b.add(len(r.Artifact) + len(r.Digest) + len(r.Locator) + len(r.Precision) + len(r.Basis)); err != nil {
			return nil, err
		}
	}
	out := append([]Reference(nil), refs...)
	sort.Slice(out, func(i, j int) bool { return referenceLess(out[i], out[j]) })
	return out, nil
}

type edgeID struct {
	Source    ID
	Target    ID
	Predicate Predicate
}

// New validates typed identity, endpoint closure and structural provenance,
// owns copies of input slices and produces stable JSON and a content digest.
// It is not an artifact decoder or a freshness/semantic validator. Callers
// must supply a single verified scope and source reports. Cycles are allowed:
// existing concept validators, not this graph, determine manuscript validity.
func New(ctx context.Context, scope Scope, nodes []Node, edges []Edge) (*Graph, error) {
	return DefaultCapacity().build(ctx, scope, nodes, edges)
}

func (c Capacity) build(ctx context.Context, scope Scope, nodes []Node, edges []Edge) (*Graph, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validScope(scope) {
		return nil, fmt.Errorf("%w: scope", ErrInvalid)
	}
	if len(nodes) > c.nodes || len(edges) > MaxEdges {
		return nil, ErrLimit
	}
	b := budget{limit: c.inputBytes}
	if err := b.add(len(scope.Publication) + len(scope.Edition) + len(scope.Snapshot)); err != nil {
		return nil, err
	}
	data := records{SchemaVersion: SchemaVersion, Scope: scope, Nodes: make([]Node, 0, len(nodes)), Edges: make([]Edge, 0, len(edges))}
	nodeIDs := make(map[ID]bool, len(nodes))
	for _, n := range nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := b.id(n.ID); err != nil {
			return nil, err
		}
		if nodeIDs[n.ID] {
			return nil, fmt.Errorf("%w: duplicate node", ErrInvalid)
		}
		nodeIDs[n.ID] = true
		refs, err := b.references(n.References)
		if err != nil {
			return nil, err
		}
		data.Nodes = append(data.Nodes, Node{ID: n.ID, References: refs})
	}
	edgeIDs := make(map[edgeID]bool, len(edges))
	for _, e := range edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := edgeID{e.Source, e.Target, e.Predicate}
		if !nodeIDs[e.Source] || !nodeIDs[e.Target] || !validRelation(e) || edgeIDs[key] {
			return nil, fmt.Errorf("%w: invalid or duplicate edge", ErrInvalid)
		}
		edgeIDs[key] = true
		for _, id := range []ID{e.Source, e.Target} {
			if err := b.id(id); err != nil {
				return nil, err
			}
		}
		if err := b.add(len(e.Predicate)); err != nil {
			return nil, err
		}
		refs, err := b.references(e.References)
		if err != nil {
			return nil, err
		}
		data.Edges = append(data.Edges, Edge{Source: e.Source, Target: e.Target, Predicate: e.Predicate, References: refs})
	}
	sort.Slice(data.Nodes, func(i, j int) bool {
		return idLess(data.Nodes[i].ID, data.Nodes[j].ID)
	})
	sort.Slice(data.Edges, func(i, j int) bool {
		a, b := data.Edges[i], data.Edges[j]
		if a.Source != b.Source {
			return idLess(a.Source, b.Source)
		}
		if a.Target != b.Target {
			return idLess(a.Target, b.Target)
		}
		return a.Predicate < b.Predicate
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	if len(raw) > c.graphBytes {
		return nil, ErrLimit
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return &Graph{data: data, canonical: raw, digest: hex.EncodeToString(sum[:])}, nil
}
