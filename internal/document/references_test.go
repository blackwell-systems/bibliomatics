package document

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

var fixtureDigest = strings.Repeat("a", 64)

func line(n int) *int   { return &n }
func parent(n int) *int { return &n }

// referenceFixture is an independently invented synthetic publication:
//
//	0 section "intro"          (book.adoc:3)
//	1   paragraph              (book.adoc:5)   xrefs: details x2 events, later, typo, "" , other.adoc#far
//	2   paragraph              (book.adoc:7)   xrefs: details, inline-term, shadowed
//	3 section "details"        (chapters/details.adoc:1)
//	4   paragraph              (chapters/details.adoc:3)  defines inline anchor "inline-term"
//	5 paragraph outside        (book.adoc:1)   id "preface-note"
//
// Planned: later, shadowed (also an actual catalog anchor), unused.
func referenceFixture(t *testing.T) Document {
	t.Helper()
	d := Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser: &Parser{Name: "fixture", Version: "1"},
		Nodes: []Node{
			{Kind: "section", ID: "intro", Title: "Intro", Path: "book.adoc", Line: line(3)},
			{Kind: "paragraph", Path: "book.adoc", Line: line(5), Parent: parent(0)},
			{Kind: "paragraph", Path: "book.adoc", Line: line(7), Parent: parent(0)},
			{Kind: "section", ID: "details", Title: "Details", Path: "chapters/details.adoc", Line: line(1)},
			{Kind: "paragraph", Path: "chapters/details.adoc", Line: line(3), Parent: parent(3)},
			{Kind: "paragraph", ID: "preface-note", Path: "book.adoc", Line: line(1)},
		},
		Includes: []string{"chapters/details.adoc"},
		Catalog:  []string{"catalog-only", "details", "inline-term", "intro", "preface-note", "shadowed"},
		Inline: []Inline{
			{Kind: "xref", Owner: 1, SourcePath: "book.adoc", SourceLine: line(5), SourcePrecision: "block", Attributes: map[string]any{"refid": "details"}},
			{Kind: "xref", Owner: 1, SourcePath: "book.adoc", SourceLine: line(5), SourcePrecision: "block", Attributes: map[string]any{"refid": "details", "fragment": "x"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "later"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "typo"}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{}},
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "other#far", "path": "other.adoc", "fragment": "far"}},
			{Kind: "xref", Owner: 2, Attributes: map[string]any{"refid": "details"}},
			{Kind: "xref", Owner: 2, Attributes: map[string]any{"refid": "inline-term"}},
			{Kind: "xref", Owner: 2, Attributes: map[string]any{"refid": "shadowed"}},
			{Kind: "xref", Owner: 2, Attributes: map[string]any{"refid": "preface-note"}},
			{Kind: "xref", Owner: 2, Attributes: map[string]any{"refid": "catalog-only"}},
			{Kind: "ref", Owner: 4, ID: "inline-term", Attributes: map[string]any{}},
			{Kind: "link", Owner: 2, Target: "https://example.invalid", Attributes: map[string]any{}},
		},
		PlannedDestinations: []string{"later", "shadowed", "unused"},
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = Decode(raw); err != nil {
		t.Fatal(err)
	}
	return d
}

func target(t *testing.T, r ReferenceReport, scope, name string) ReferenceTarget {
	t.Helper()
	for _, x := range r.Targets {
		if x.Scope == scope && x.Target == name {
			return x
		}
	}
	t.Fatalf("missing %s target %q in %+v", scope, name, r.Targets)
	return ReferenceTarget{}
}

func TestReferenceProjection(t *testing.T) {
	d := referenceFixture(t)
	r, err := d.References(ReferenceIdentity{Kind: "document", Digest: fixtureDigest})
	if err != nil {
		t.Fatal(err)
	}
	// Two identical-target events in one block are two events but one source.
	details := target(t, r, ReferenceLocal, "details")
	if details.Class != ReferenceResolved || details.Events != 3 || details.SourceCount != 2 || details.Declared ||
		details.OwnerState != "located" || details.Owner == nil || details.Owner.Anchor != "details" || details.Owner.NodeIndex != 3 {
		t.Fatalf("details: %+v", details)
	}
	if s := details.Sources[0]; s.Owner != 1 || s.Path != "book.adoc" || *s.Line != 5 || s.Precision != "block" || s.Section == nil || s.Section.Anchor != "intro" {
		t.Fatalf("details source: %+v", s)
	}
	if s := details.Sources[1]; s.Owner != 2 || s.Precision != "unknown" {
		t.Fatalf("details second source: %+v", s)
	}
	if x := target(t, r, ReferenceLocal, "inline-term"); x.Class != ReferenceResolved || x.Owner == nil || x.Owner.Anchor != "details" {
		t.Fatalf("inline anchor located in its enclosing section: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "preface-note"); x.OwnerState != "outside-section" || x.Owner != nil {
		t.Fatalf("outside-section anchor: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "catalog-only"); x.OwnerState != "unlocated" {
		t.Fatalf("catalog-only anchor: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "shadowed"); x.Class != ReferenceResolved || !x.Declared {
		t.Fatalf("actual anchor must win over planned declaration: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "later"); x.Class != ReferencePending || !x.Declared || x.OwnerState != "undeclared" || x.Owner != nil || x.Events != 1 {
		t.Fatalf("pending: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "unused"); x.Class != ReferencePending || x.Events != 0 || len(x.Sources) != 0 {
		t.Fatalf("unused planned: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "typo"); x.Class != ReferenceUnresolved || x.Declared || x.OwnerState != "unknown" {
		t.Fatalf("unresolved: %+v", x)
	}
	if x := target(t, r, ReferenceInterdocument, "far"); x.Path != "other.adoc" || x.Events != 1 || x.Declared {
		t.Fatalf("interdocument: %+v", x)
	}
	if x := target(t, r, ReferenceUnclassified, ""); x.Events != 1 || x.SourceCount != 1 {
		t.Fatalf("unclassified: %+v", x)
	}
	want := ReferenceTotals{
		Resolved:      ReferenceClassTotals{Targets: 5, Events: 7, Sources: 6},
		Pending:       ReferenceClassTotals{Targets: 2, Events: 1, Sources: 1},
		Unresolved:    ReferenceClassTotals{Targets: 1, Events: 1, Sources: 1},
		Interdocument: ReferenceClassTotals{Targets: 1, Events: 1, Sources: 1},
		Unclassified:  ReferenceClassTotals{Targets: 1, Events: 1, Sources: 1},
		Declared:      3, UnusedPlanned: 1,
	}
	if r.Totals != want {
		t.Fatalf("totals\n got %+v\nwant %+v", r.Totals, want)
	}
	// Local pending totals reconcile with the existing pending reference list.
	if len(d.PendingReferences()) != r.Totals.Pending.Events {
		t.Fatalf("pending events %d, PendingReferences %d", r.Totals.Pending.Events, len(d.PendingReferences()))
	}
	again, _ := d.References(ReferenceIdentity{Kind: "document", Digest: fixtureDigest})
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatal("projection is not deterministic")
	}
	decoded, err := DecodeReferenceReport(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompareReferences(decoded, r); err != nil {
		t.Fatal("decoded report differs from projection:", err)
	}
}

func TestReferenceProjectionRequiresParser(t *testing.T) {
	d := Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc", Nodes: []Node{}}
	if _, err := d.References(ReferenceIdentity{Kind: "document", Digest: fixtureDigest}); err == nil {
		t.Fatal("projected a snapshot without parser identity")
	}
	d = referenceFixture(t)
	for _, id := range []ReferenceIdentity{{}, {Kind: "document", Digest: "short"}, {Kind: "receipt", Digest: fixtureDigest}, {Kind: "document", Digest: fixtureDigest, Edition: "light"}, {Kind: "document", Digest: strings.Repeat("A", 64)}} {
		if _, err := d.References(id); err == nil {
			t.Errorf("accepted identity %+v", id)
		}
	}
}

func TestReferenceSourceTruncation(t *testing.T) {
	d := referenceFixture(t)
	nodes := []Node{{Kind: "section", ID: "intro", Path: "book.adoc", Line: line(1)}}
	inline := []Inline{}
	for i := 1; i <= MaxReferenceSources+5; i++ {
		nodes = append(nodes, Node{Kind: "paragraph", Path: "book.adoc", Line: line(i + 1), Parent: parent(0)})
		inline = append(inline, Inline{Kind: "xref", Owner: i, Attributes: map[string]any{"refid": "intro"}})
	}
	d.Nodes, d.Inline, d.Catalog, d.Includes, d.PlannedDestinations = nodes, inline, []string{"intro"}, []string{}, nil
	r, err := d.References(ReferenceIdentity{Kind: "document", Digest: fixtureDigest})
	if err != nil {
		t.Fatal(err)
	}
	x := target(t, r, ReferenceLocal, "intro")
	if !x.Truncated || len(x.Sources) != MaxReferenceSources || x.SourceCount != MaxReferenceSources+5 || x.Events != MaxReferenceSources+5 || *x.Sources[0].Line != 2 {
		t.Fatalf("%+v", x)
	}
	if _, err := DecodeReferenceReport(must(json.Marshal(r))); err != nil {
		t.Fatal(err)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestReferenceSelect(t *testing.T) {
	r, _ := referenceFixture(t).References(ReferenceIdentity{Kind: "document", Digest: fixtureDigest})
	pending, err := r.Select(ReferenceFilter{Class: ReferencePending})
	if err != nil || len(pending.Targets) != 2 || pending.Totals != r.Totals || pending.Filter == nil {
		t.Fatal(pending, err)
	}
	one, err := r.Select(ReferenceFilter{Target: "later"})
	if err != nil || len(one.Targets) != 1 {
		t.Fatal(one, err)
	}
	if _, err := DecodeReferenceReport(must(json.Marshal(one))); err != nil {
		t.Fatal("filtered report must decode:", err)
	}
	if _, err := r.Select(ReferenceFilter{Class: "bogus"}); err == nil {
		t.Fatal("accepted unknown class")
	}
	if same, _ := r.Select(ReferenceFilter{}); same.Filter != nil {
		t.Fatal("empty selection recorded a filter")
	}
	if _, err := CompareReferences(one, r); err == nil {
		t.Fatal("compared a filtered report")
	}
}

func TestDecodeReferenceReportRejectsInconsistency(t *testing.T) {
	r, _ := referenceFixture(t).References(ReferenceIdentity{Kind: "document", Digest: fixtureDigest})
	good := string(must(json.Marshal(r)))
	mutate := func(f func(*ReferenceReport)) string {
		c, err := DecodeReferenceReport([]byte(good))
		if err != nil {
			t.Fatal(err)
		}
		f(&c)
		return string(must(json.Marshal(c)))
	}
	cases := map[string]string{
		"trailing":       good + "{}",
		"unknown field":  strings.Replace(good, `"schema_version":1`, `"schema_version":1,"extra":1`, 1),
		"schema":         strings.Replace(good, `"schema_version":1`, `"schema_version":2`, 1),
		"totals":         mutate(func(c *ReferenceReport) { c.Totals.Resolved.Events++ }),
		"order":          mutate(func(c *ReferenceReport) { c.Targets[0], c.Targets[1] = c.Targets[1], c.Targets[0] }),
		"duplicate":      mutate(func(c *ReferenceReport) { c.Targets = append(c.Targets[:1], c.Targets...) }),
		"class":          mutate(func(c *ReferenceReport) { c.Targets[0].Class = "maybe" }),
		"pending undecl": mutate(func(c *ReferenceReport) { c.Targets[5].Declared = false }),
		"truncation":     mutate(func(c *ReferenceReport) { c.Targets[0].Truncated = true }),
		"source count":   mutate(func(c *ReferenceReport) { c.Targets[0].SourceCount = 0 }),
		"identity":       mutate(func(c *ReferenceReport) { c.Identity.Kind = "git" }),
		"empty filter":   mutate(func(c *ReferenceReport) { c.Filter = &ReferenceFilter{} }),
	}
	if r.Targets[5].Class != ReferencePending {
		t.Fatalf("fixture order changed: %+v", r.Targets[5])
	}
	for name, raw := range cases {
		if _, err := DecodeReferenceReport([]byte(raw)); err == nil {
			t.Errorf("%s: accepted inconsistent report", name)
		}
	}
}

func project(t *testing.T, d Document, digest string) ReferenceReport {
	t.Helper()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = Decode(raw); err != nil {
		t.Fatal(err)
	}
	r, err := d.References(ReferenceIdentity{Kind: "document", Digest: digest})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCompareReferences(t *testing.T) {
	before := referenceFixture(t)
	b := project(t, before, strings.Repeat("1", 64))

	after := referenceFixture(t)
	// "later" is now written: true resolution, reference retained.
	after.Catalog = append(after.Catalog, "later")
	// "typo" reference deleted: removed, not resolved.
	// "inline-term" anchor deleted: regressed to unresolved.
	// "shadowed" anchor deleted while still declared: regressed to pending.
	// New unresolved reference "fresh"; "unused" declaration dropped.
	after.Catalog = remove(after.Catalog, "inline-term", "shadowed")
	after.Inline = remove(after.Inline, after.Inline[3], after.Inline[11])
	after.Inline = append(after.Inline, Inline{Kind: "xref", Owner: 2, Attributes: map[string]any{"refid": "fresh"}})
	after.PlannedDestinations = []string{"later", "shadowed"}
	a := project(t, after, strings.Repeat("2", 64))

	c, err := CompareReferences(b, a)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, ch := range c.Changes {
		got[ch.Target] = ch.Transition
	}
	want := map[string]string{
		"later":       TransitionNewlyResolved,
		"typo":        TransitionRemoved,
		"inline-term": TransitionRegressed,
		"shadowed":    TransitionRegressed,
		"fresh":       TransitionNew,
		"unused":      TransitionChanged,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("changes\n got %v\nwant %v", got, want)
	}
	if c.Transitions[TransitionUnchanged] == 0 || c.Transitions[TransitionRegressed] != 2 {
		t.Fatal(c.Transitions)
	}
	for _, ch := range c.Changes {
		if ch.Target == "shadowed" && (ch.AfterClass != ReferencePending || !ch.AfterDeclared) {
			t.Fatalf("%+v", ch)
		}
		if ch.Target == "unused" && (ch.BeforeClass != ReferencePending || ch.AfterClass != "" || !ch.BeforeDeclared || ch.AfterDeclared) {
			t.Fatalf("%+v", ch)
		}
	}

	// Pending to unresolved when a declaration is dropped but the reference stays.
	dropped := referenceFixture(t)
	dropped.PlannedDestinations = []string{"shadowed", "unused"}
	c, err = CompareReferences(b, project(t, dropped, strings.Repeat("3", 64)))
	if err != nil || len(c.Changes) != 1 || c.Changes[0].Target != "later" || c.Changes[0].Transition != TransitionNowUnresolved {
		t.Fatal(c, err)
	}

	// Identical inputs compare cleanly.
	if c, err = CompareReferences(b, b); err != nil || len(c.Changes) != 0 {
		t.Fatal(c, err)
	}
}

func TestCompareReferencesRejectsIncompatibleInputs(t *testing.T) {
	d := referenceFixture(t)
	b := project(t, d, strings.Repeat("1", 64))
	diffEntry := b
	diffEntry.Entry, diffEntry.Identity.Digest = "other.adoc", strings.Repeat("2", 64)
	receipt, err := d.References(ReferenceIdentity{Kind: "receipt", Digest: strings.Repeat("3", 64), Edition: "light"})
	if err != nil {
		t.Fatal(err)
	}
	dark := receipt
	dark.Identity.Edition, dark.Identity.Digest = "dark", strings.Repeat("4", 64)
	sameID := project(t, d, strings.Repeat("1", 64))
	sameID.Targets = sameID.Targets[1:]
	for name, pair := range map[string][2]ReferenceReport{
		"entry":            {b, diffEntry},
		"identity kind":    {b, receipt},
		"edition":          {receipt, dark},
		"same id, content": {b, sameID},
	} {
		if _, err := CompareReferences(pair[0], pair[1]); err == nil {
			t.Errorf("%s: compared incompatible reports", name)
		}
	}
}

func remove[T any](xs []T, drop ...T) []T {
	out := []T{}
	for _, x := range xs {
		keep := true
		for _, d := range drop {
			if fmt.Sprint(x) == fmt.Sprint(d) {
				keep = false
			}
		}
		if keep {
			out = append(out, x)
		}
	}
	return out
}

// ownedFixture adds owner labels (ED1b): "later" and "unused" belong to one
// chapter, "shadowed" (now an actual anchor) to another, and the new
// declaration "orphan" has no owner.
func ownedFixture(t *testing.T) Document {
	t.Helper()
	d := referenceFixture(t)
	d.PlannedDestinations = []string{"later", "orphan", "shadowed", "unused"}
	d.PlannedOwners = map[string]PlannedOwner{
		"later":    {ID: "ch-later", Title: "Later chapter"},
		"unused":   {ID: "ch-later", Title: "Later chapter"},
		"shadowed": {ID: "ch-done"},
	}
	return d
}

func TestReferenceOwners(t *testing.T) {
	r := project(t, ownedFixture(t), fixtureDigest)
	later := target(t, r, ReferenceLocal, "later")
	if later.OwnerState != "declared" || later.DeclaredOwner == nil || later.DeclaredOwner.ID != "ch-later" || later.Owner != nil {
		t.Fatalf("pending with owner: %+v", later)
	}
	if x := target(t, r, ReferenceLocal, "orphan"); x.OwnerState != "undeclared" || x.DeclaredOwner != nil || x.Events != 0 {
		t.Fatalf("pending without owner: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "shadowed"); x.Class != ReferenceResolved || x.OwnerState != "unlocated" && x.OwnerState != "located" || x.DeclaredOwner == nil || x.DeclaredOwner.ID != "ch-done" {
		t.Fatalf("resolved target keeps its location state and declared owner: %+v", x)
	}
	if x := target(t, r, ReferenceLocal, "typo"); x.DeclaredOwner != nil {
		t.Fatalf("undeclared target has an owner: %+v", x)
	}
	want := []OwnerGroup{
		{Owner: nil, Targets: 0, Events: 0, Unused: 1},
		{Owner: &PlannedOwner{"ch-later", "Later chapter"}, Targets: 1, Events: 1, Unused: 1},
	}
	if fmt.Sprintf("%+v", deref(r.PendingByOwner)) != fmt.Sprintf("%+v", deref(want)) {
		t.Fatalf("pending_by_owner\n got %+v\nwant %+v", deref(r.PendingByOwner), deref(want))
	}
	raw := must(json.Marshal(r))
	if _, err := DecodeReferenceReport(raw); err != nil {
		t.Fatal(err)
	}

	owned, err := r.Select(ReferenceFilter{Owner: "ch-later"})
	if err != nil || len(owned.Targets) != 2 || owned.PendingByOwner == nil {
		t.Fatal(owned, err)
	}
	if _, err := DecodeReferenceReport(must(json.Marshal(owned))); err != nil {
		t.Fatal(err)
	}
	orphans, err := r.Select(ReferenceFilter{Unassigned: true})
	if err != nil || len(orphans.Targets) != 1 || orphans.Targets[0].Target != "orphan" {
		t.Fatal(orphans, err)
	}
	if _, err := r.Select(ReferenceFilter{Owner: "ch-later", Unassigned: true}); err == nil {
		t.Fatal("accepted contradictory selection")
	}

	mutate := func(f func(*ReferenceReport)) []byte {
		c, err := DecodeReferenceReport(raw)
		if err != nil {
			t.Fatal(err)
		}
		f(&c)
		return must(json.Marshal(c))
	}
	for name, bad := range map[string][]byte{
		"summary":         mutate(func(c *ReferenceReport) { c.PendingByOwner[1].Events++ }),
		"missing summary": mutate(func(c *ReferenceReport) { c.PendingByOwner = nil }),
		"owner state": mutate(func(c *ReferenceReport) {
			setTarget(c, "later", func(x *ReferenceTarget) { x.OwnerState = "undeclared" })
		}),
		"undeclared": mutate(func(c *ReferenceReport) {
			setTarget(c, "typo", func(x *ReferenceTarget) { x.DeclaredOwner = &PlannedOwner{ID: "x"} })
		}),
		"bad owner":  mutate(func(c *ReferenceReport) { setTarget(c, "later", func(x *ReferenceTarget) { x.DeclaredOwner.ID = " " }) }),
		"bad filter": mutate(func(c *ReferenceReport) { c.Filter = &ReferenceFilter{Owner: "a", Unassigned: true} }),
	} {
		if _, err := DecodeReferenceReport(bad); err == nil {
			t.Errorf("%s: accepted inconsistent report", name)
		}
	}
}

// Reports from snapshots without owners keep the exact ED1 shape.
func TestReferenceReportWithoutOwnersUnchanged(t *testing.T) {
	r := project(t, referenceFixture(t), fixtureDigest)
	raw := string(must(json.Marshal(r)))
	for _, key := range []string{"declared_owner", "pending_by_owner", "before_owner", "after_owner"} {
		if strings.Contains(raw, key) {
			t.Fatalf("report without owners contains %q", key)
		}
	}
	c, err := CompareReferences(r, project(t, referenceFixture(t), strings.Repeat("2", 64)))
	if err != nil || strings.Contains(string(must(json.Marshal(c))), "_owner") {
		t.Fatal(c, err)
	}
}

func TestCompareReferenceOwners(t *testing.T) {
	plain := project(t, referenceFixture(t), strings.Repeat("1", 64))
	owned := project(t, ownedFixture(t), strings.Repeat("2", 64))
	c, err := CompareReferences(plain, owned)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ReferenceChange{}
	for _, ch := range c.Changes {
		got[ch.Target] = ch
	}
	// Adopting owners reports owner-only changes, plus the new declaration.
	if ch := got["later"]; ch.Transition != TransitionChanged || ch.BeforeOwner != "" || ch.AfterOwner != "ch-later" {
		t.Fatalf("%+v", ch)
	}
	if ch := got["orphan"]; ch.Transition != TransitionChanged || ch.AfterOwner != "" || !ch.AfterDeclared {
		t.Fatalf("%+v", ch)
	}

	// An owner change never hides a reference transition.
	moved := ownedFixture(t)
	moved.Catalog = append(moved.Catalog, "later")
	moved.PlannedOwners["later"] = PlannedOwner{ID: "ch-elsewhere"}
	c, err = CompareReferences(owned, project(t, moved, strings.Repeat("3", 64)))
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range c.Changes {
		if ch.Target == "later" && (ch.Transition != TransitionNewlyResolved || ch.BeforeOwner != "ch-later" || ch.AfterOwner != "ch-elsewhere") {
			t.Fatalf("%+v", ch)
		}
	}
	if c.Transitions[TransitionNewlyResolved] != 1 {
		t.Fatal(c.Transitions)
	}
}

func deref(gs []OwnerGroup) []string {
	out := []string{}
	for _, g := range gs {
		owner := "<unassigned>"
		if g.Owner != nil {
			owner = g.Owner.ID + "/" + g.Owner.Title
		}
		out = append(out, fmt.Sprintf("%s:%d:%d:%d", owner, g.Targets, g.Events, g.Unused))
	}
	return out
}

func setTarget(r *ReferenceReport, name string, f func(*ReferenceTarget)) {
	for i := range r.Targets {
		if r.Targets[i].Target == name {
			f(&r.Targets[i])
		}
	}
}
