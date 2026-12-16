package knowledge

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// The editorial reference projection must reconcile with the native graph:
// distinct target/owner pairs per class equal reference edges per predicate,
// and interdocument plus unclassified events equal the unprojected counter.
func TestReferenceProjectionReconcilesWithGraph(t *testing.T) {
	one, two := 1, 3
	d := document.Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser: &document.Parser{Name: "fixture", Version: "1"},
		Nodes: []document.Node{
			{Kind: "section", ID: "intro", Path: "book.adoc", Line: &one},
			{Kind: "paragraph", Path: "book.adoc", Line: &two, Parent: new(int)},
			{Kind: "section", ID: "details", Path: "book.adoc"},
			{Kind: "paragraph", Path: "book.adoc", Parent: &[]int{2}[0]},
		},
		Includes: []string{}, Catalog: []string{"details", "intro", "term"},
		Inline: []document.Inline{
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "details"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "details", "fragment": "x"}},
			{Kind: "xref", Owner: 3, Attributes: map[string]any{"refid": "details"}},
			{Kind: "xref", Owner: 3, Attributes: map[string]any{"refid": "term"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "later"}},
			{Kind: "xref", Owner: 3, Attributes: map[string]any{"refid": "later"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "typo"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{}},
			{Kind: "xref", Owner: 3, Attributes: map[string]any{"refid": "o#far", "path": "other.adoc", "fragment": "far"}},
			{Kind: "ref", Owner: 3, ID: "term", Attributes: map[string]any{}},
		},
		PlannedDestinations: []string{"later", "unused"},
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = document.Decode(raw); err != nil {
		t.Fatal(err)
	}
	r, err := d.References(document.ReferenceIdentity{Kind: "document", Digest: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	b := newBuilder(DefaultCapacity())
	p := &Projection{}
	if err := projectDocument(context.Background(), b, inputBytes(raw), d, p); err != nil {
		t.Fatal(err)
	}
	edges := map[Predicate]int{}
	perTarget := map[ID]int{}
	for e := range b.edges {
		switch e.Predicate {
		case ReferencesAnchor, PlannedReference, UnresolvedReference:
			edges[e.Predicate]++
			perTarget[ID{Kind: Anchor, Namespace: d.Entry, Key: e.Target.Key}]++
		}
	}
	for pred, totals := range map[Predicate]document.ReferenceClassTotals{
		ReferencesAnchor:    r.Totals.Resolved,
		PlannedReference:    r.Totals.Pending,
		UnresolvedReference: r.Totals.Unresolved,
	} {
		if edges[pred] != totals.Sources {
			t.Errorf("%s: graph edges %d, projection sources %d", pred, edges[pred], totals.Sources)
		}
	}
	for _, target := range r.Targets {
		if target.Scope != document.ReferenceLocal {
			continue
		}
		if got := perTarget[ID{Kind: Anchor, Namespace: d.Entry, Key: target.Target}]; got != target.SourceCount {
			t.Errorf("%s: graph edges %d, projection sources %d", target.Target, got, target.SourceCount)
		}
	}
	if p.UnprojectedCrossReferences != r.Totals.Interdocument.Events+r.Totals.Unclassified.Events {
		t.Errorf("unprojected %d, projection interdocument %d + unclassified %d", p.UnprojectedCrossReferences, r.Totals.Interdocument.Events, r.Totals.Unclassified.Events)
	}
	if r.Totals.Resolved.Sources == 0 || r.Totals.Pending.Sources != 2 || r.Totals.Unresolved.Sources != 1 || r.Totals.UnusedPlanned != 1 {
		t.Fatalf("fixture does not exercise every class: %+v", r.Totals)
	}
}
