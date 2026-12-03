package knowledge

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
)

const MaxCompareChanges = 256

type CompareRequest struct {
	BeforeDigest string
	AfterDigest  string
	Changes      int
	Bytes        int
}

type ChangeKind string

const (
	BeforeOnly      ChangeKind = "before_only"
	AfterOnly       ChangeKind = "after_only"
	EvidenceChanged ChangeKind = "evidence_changed"
)

// Change compares typed labels and exact provenance, not semantic entity
// identity or manuscript validity. Missing graph coverage is not deletion.
type Change struct {
	Kind      ChangeKind `json:"kind"`
	Node      *ID        `json:"node,omitempty"`
	Source    *ID        `json:"source,omitempty"`
	Target    *ID        `json:"target,omitempty"`
	Predicate Predicate  `json:"predicate,omitempty"`
}

type ExcludedRecords struct {
	Nodes int `json:"nodes"`
	Edges int `json:"edges"`
}

type Comparison struct {
	Before          Scope           `json:"before"`
	After           Scope           `json:"after"`
	BeforeDigest    string          `json:"before_digest"`
	AfterDigest     string          `json:"after_digest"`
	Coverage        string          `json:"coverage"`
	BeforeLocal     ExcludedRecords `json:"before_local"`
	AfterLocal      ExcludedRecords `json:"after_local"`
	BeforeOnly      int             `json:"before_only"`
	AfterOnly       int             `json:"after_only"`
	EvidenceChanges int             `json:"evidence_changes"`
	Changes         []Change        `json:"changes"`
	Truncated       bool            `json:"truncated"`
}

func localIdentity(id ID) bool {
	return id.Kind == Block || id.Kind == IncludeDirective || id.Kind == EditorialRecord
}

func edgeLess(a, b edgeID) bool {
	if a.Source != b.Source {
		return idLess(a.Source, b.Source)
	}
	if a.Target != b.Target {
		return idLess(a.Target, b.Target)
	}
	return a.Predicate < b.Predicate
}

// Compare examines exact graph records from the same publication and edition.
// Stable-looking labels are compared syntactically; it never infers a rename,
// a durable block match, a changed concept meaning or complete coverage.
// Different graph contents under an identical snapshot identity are rejected.
func Compare(ctx context.Context, before, after *Graph, q CompareRequest) (*Comparison, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if before == nil || after == nil || before.digest == "" || after.digest == "" ||
		before.digest != q.BeforeDigest || after.digest != q.AfterDigest ||
		before.data.Scope.Publication != after.data.Scope.Publication ||
		before.data.Scope.Edition != after.data.Scope.Edition ||
		(before.data.Scope.Snapshot == after.data.Scope.Snapshot && before.digest != after.digest) {
		return nil, ErrInvalid
	}
	if q.Changes < 1 || q.Changes > MaxCompareChanges || q.Bytes < 1 || q.Bytes > MaxQueryBytes {
		return nil, ErrLimit
	}
	result := &Comparison{
		Before: before.Scope(), After: after.Scope(),
		BeforeDigest: before.digest, AfterDigest: after.digest,
		Coverage: "projected_labels_only", Changes: []Change{},
	}
	nodes := [2]map[ID][]Reference{{}, {}}
	edges := [2]map[edgeID][]Reference{{}, {}}
	nodeKeys := map[ID]bool{}
	edgeKeys := map[edgeID]bool{}
	for i, g := range []*Graph{before, after} {
		excluded := &result.BeforeLocal
		if i == 1 {
			excluded = &result.AfterLocal
		}
		for _, n := range g.data.Nodes {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if localIdentity(n.ID) {
				excluded.Nodes++
				continue
			}
			nodes[i][n.ID] = n.References
			nodeKeys[n.ID] = true
		}
		for _, e := range g.data.Edges {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if localIdentity(e.Source) || localIdentity(e.Target) {
				excluded.Edges++
				continue
			}
			key := edgeID{e.Source, e.Target, e.Predicate}
			edges[i][key] = e.References
			edgeKeys[key] = true
		}
	}
	appendChange := func(c Change, a, b []Reference) {
		switch {
		case a == nil:
			c.Kind = AfterOnly
			result.AfterOnly++
		case b == nil:
			c.Kind = BeforeOnly
			result.BeforeOnly++
		case !reflect.DeepEqual(a, b):
			c.Kind = EvidenceChanged
			result.EvidenceChanges++
		default:
			return
		}
		if len(result.Changes) < q.Changes {
			result.Changes = append(result.Changes, c)
		} else {
			result.Truncated = true
		}
	}
	orderedNodes := make([]ID, 0, len(nodeKeys))
	for key := range nodeKeys {
		orderedNodes = append(orderedNodes, key)
	}
	sort.Slice(orderedNodes, func(i, j int) bool { return idLess(orderedNodes[i], orderedNodes[j]) })
	for _, id := range orderedNodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := id
		appendChange(Change{Node: &key}, nodes[0][key], nodes[1][key])
	}
	orderedEdges := make([]edgeID, 0, len(edgeKeys))
	for key := range edgeKeys {
		orderedEdges = append(orderedEdges, key)
	}
	sort.Slice(orderedEdges, func(i, j int) bool { return edgeLess(orderedEdges[i], orderedEdges[j]) })
	for _, key := range orderedEdges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, t := key.Source, key.Target
		appendChange(Change{Source: &s, Target: &t, Predicate: key.Predicate}, edges[0][key], edges[1][key])
	}
	// Bound the exact output, retaining total counts and the deterministic
	// prefix. At most MaxCompareChanges records can enter this stage.
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		if len(raw) <= q.Bytes {
			return result, nil
		}
		if len(result.Changes) == 0 {
			return nil, ErrLimit
		}
		result.Changes = result.Changes[:len(result.Changes)/2]
		result.Truncated = true
	}
}
