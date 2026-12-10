package readiness

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

func intp(n int) *int { return &n }

// fixture is an independently invented publication:
//
//	0 section guide            1 paragraph (xref later; ID dup)
//	2   section child (depth 1) 3 paragraph (xref later; ID dup)
//	4 section without an ID    5 paragraph
//	6 paragraph outside every section, ID outside-note
//
// "cat-only" is a catalog anchor with no node; "dup" is defined twice.
func fixture(t *testing.T) document.Document {
	t.Helper()
	d := document.Document{
		SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc",
		Parser: &document.Parser{Name: "fixture", Version: "1"},
		Nodes: []document.Node{
			{Kind: "section", ID: "guide", Title: "Guide", Path: "book.adoc", Line: intp(1)},
			{Kind: "paragraph", ID: "dup", Path: "book.adoc", Line: intp(3), Parent: intp(0)},
			{Kind: "section", ID: "child", Title: "Child", Path: "book.adoc", Line: intp(5), Parent: intp(0)},
			{Kind: "paragraph", ID: "dup", Path: "book.adoc", Line: intp(7), Parent: intp(2)},
			{Kind: "section", Title: "Untitled anchor", Path: "book.adoc", Line: intp(9)},
			{Kind: "paragraph", Path: "book.adoc", Line: intp(11), Parent: intp(4)},
			{Kind: "paragraph", ID: "outside-note", Path: "book.adoc", Line: intp(13)},
		},
		Includes: []string{}, Catalog: []string{"cat-only", "child", "dup", "guide", "outside-note"},
		Inline: []document.Inline{
			{Kind: "xref", Owner: 1, Attributes: map[string]any{"refid": "later"}},
			{Kind: "xref", Owner: 3, Attributes: map[string]any{"refid": "later"}},
		},
		PlannedDestinations: []string{"later"},
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = document.Decode(raw); err != nil {
		t.Fatal(err)
	}
	return d
}

func coverage(d document.Document) *inventory.Report {
	return &inventory.Report{SchemaVersion: 1, DocumentFingerprint: inventory.DocumentFingerprint(d), Rows: []inventory.Row{
		{Symbol: inventory.Symbol{ID: "pkg.Drafted"}, Status: "drafted", Section: "guide"},
		{Symbol: inventory.Symbol{ID: "pkg.Complete"}, Status: "complete", Section: "child"},
		{Symbol: inventory.Symbol{ID: "pkg.Unlocated"}, Status: "reviewed", Section: "cat-only"},
		{Symbol: inventory.Symbol{ID: "pkg.Unplanned"}, Status: "unplanned"},
		{Symbol: inventory.Symbol{ID: "pkg.Excluded"}, Status: "excluded"},
	}}
}

func editorial() *validation.EditorialReport {
	return &validation.EditorialReport{SchemaVersion: 1, Registries: []validation.EditorialRegistry{
		{Kind: "claims", State: "recorded", Rows: []validation.EditorialEntry{
			{ID: "c-verified", Section: "guide", Claim: "Verified claim.", Status: "verified", VerifiedAgainst: "v1"},
			{ID: "c-pending", Section: "child", Claim: "Pending claim.", Status: "pending"},
			{ID: "c-missing", Section: "no-such-anchor", Claim: "Misplaced claim.", Status: "pending"},
		}},
		{Kind: "findings", State: "recorded", Rows: []validation.EditorialEntry{
			{ID: "f-reopened", Section: "guide", Description: "Reopened finding.", Severity: "must-fix", Status: "open"},
			{ID: "f-resolved", Section: "child", Description: "Fixed.", Severity: "should-fix", Status: "resolved", Resolution: "done"},
			{ID: "f-note", Section: "child", Description: "Note only.", Severity: "note", Status: "open"},
		}},
	}}
}

func diagnostics() *policy.Report {
	row := func(rule, anchor, disposition string) policy.Row {
		d := policy.Diagnostic{Rule: rule, Severity: policy.Error, Where: "book.adoc:1", Message: rule + " at " + anchor, Anchor: anchor}
		return policy.Row{Diagnostic: d, Fingerprint: d.Fingerprint(), Disposition: disposition}
	}
	return &policy.Report{SchemaVersion: 1, CheckScope: &policy.CheckScope{ExamplesRequested: false},
		Diagnostics: []policy.Row{
			row("prose", "guide", "blocking"),
			row("prose", "", "warning"),
			row("cross-reference", "dup", "blocking"),
			row("example-execution", "", "blocking"),
		},
		StaleBaseline: []string{"old-fingerprint"}}
}

func project(t *testing.T, in Input) Report {
	t.Helper()
	r, err := Project(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func section(t *testing.T, r Report, anchor string) Section {
	t.Helper()
	for _, s := range r.Sections {
		if s.Anchor == anchor {
			return s
		}
	}
	t.Fatalf("no section %q", anchor)
	return Section{}
}

func ids(b Blockers) string {
	out := ""
	for _, x := range b.Items {
		out += x.Kind + ":" + x.ID + " "
	}
	return out
}

func TestProjection(t *testing.T) {
	d := fixture(t)
	r := project(t, Input{Document: d, Coverage: coverage(d), Editorial: editorial(), Diagnostics: diagnostics()})

	if r.Sources != (Sources{Coverage: Recorded, Claims: "recorded", Findings: "recorded", Diagnostics: Recorded, References: Recorded, Acceptance: NotRecorded}) {
		t.Fatalf("sources %+v", r.Sources)
	}
	if len(r.Sections) != 3 || r.Totals.Sections != 3 {
		t.Fatalf("sections %+v", r.Sections)
	}
	guide, child := section(t, r, "guide"), section(t, r, "child")
	if guide.Identity != "anchor" || guide.Depth != 0 || guide.ParentSection != nil || child.Depth != 1 || child.ParentSection == nil || *child.ParentSection != 0 {
		t.Fatalf("identity and nesting: %+v %+v", guide, child)
	}
	if untitled := r.Sections[2]; untitled.Identity != "local" || untitled.Anchor != "" || untitled.Blockers.Count != 0 {
		t.Fatalf("local section: %+v", untitled)
	}
	// Facts stay separate; acceptance is never inferred.
	if guide.Coverage["drafted"] != 1 || guide.Claims["verified"] != 1 || guide.Findings["open"] != 1 || guide.Diagnostics["blocking"] != 1 ||
		guide.References != (References{Events: 1, Targets: 1}) || guide.Acceptance != NotRecorded {
		t.Fatalf("guide facts: %+v", guide.Facts)
	}
	// A fact attaches to its nearest section only; parents do not include descendants.
	if child.Coverage["complete"] != 1 || child.Claims["pending"] != 1 || child.Findings["resolved"] != 1 || child.Findings["open"] != 1 || guide.Claims["pending"] != 0 {
		t.Fatalf("child facts: %+v", child.Facts)
	}
	if got := ids(guide.Blockers); got != "coverage:pkg.Drafted diagnostic:"+diagnostics().Diagnostics[0].Fingerprint+" finding:f-reopened reference:later " {
		t.Fatalf("guide blockers: %s", got)
	}
	if got := ids(child.Blockers); got != "claim:c-pending reference:later " {
		t.Fatalf("child blockers: %s", got)
	}
	// Unattributed rows are listed with their reason, never dropped.
	reasons := map[string]string{}
	for _, it := range r.Unattributed.Items {
		reasons[it.ID] = it.Reason
	}
	ambiguous := diagnostics().Diagnostics[2].Fingerprint
	if !reflect.DeepEqual(reasons, map[string]string{"pkg.Unlocated": document.AnchorUnlocated, "c-missing": document.AnchorMissing, ambiguous: document.AnchorAmbiguous}) {
		t.Fatalf("unattributed: %+v", r.Unattributed.Items)
	}
	// Book-level facts: unplanned/excluded coverage, anchorless diagnostics,
	// stale baseline and examples, whose attribution is unsupported.
	if r.Book.Coverage["unplanned"] != 1 || r.Book.Coverage["excluded"] != 1 || r.Book.StaleBaseline != 1 || r.Book.Examples != (Examples{Requested: false, Failures: 1, Attribution: "unsupported"}) {
		t.Fatalf("book: %+v", r.Book)
	}
	// Placement conservation: every row appears exactly once.
	for name, p := range map[string]Placement{"coverage": r.Totals.Coverage, "claims": r.Totals.Claims, "findings": r.Totals.Findings, "diagnostics": r.Totals.Diagnostics, "references": r.Totals.References} {
		if p.Total != p.Sections+p.Unattributed+p.Book {
			t.Errorf("%s placement does not conserve rows: %+v", name, p)
		}
	}
	if r.Totals.Coverage.Total != 5 || r.Totals.Claims.Total != 3 || r.Totals.Findings.Total != 3 || r.Totals.Diagnostics.Total != 4 || r.Totals.References.Total != 2 {
		t.Fatalf("totals %+v", r.Totals)
	}
	// Blockers equal what the release rules flag, computed independently.
	if want := releaseBlockers(d, coverage(d), editorial(), diagnostics()); r.Totals.Blockers.Total != want {
		t.Fatalf("blockers %d, release rules %d", r.Totals.Blockers.Total, want)
	}
	if r.Totals.Blockers.Total != r.Totals.Blockers.Sections+r.Totals.Blockers.Unattributed+r.Totals.Blockers.Book {
		t.Fatal("blocker placement does not conserve")
	}
	again := project(t, Input{Document: d, Coverage: coverage(d), Editorial: editorial(), Diagnostics: diagnostics()})
	if !reflect.DeepEqual(r, again) {
		t.Fatal("nondeterministic projection")
	}
}

// releaseBlockers counts the release rules directly from the inputs: coverage
// rows not complete or excluded, unverified claims, open non-note findings,
// blocking diagnostics, stale baseline entries and pending reference targets
// per referencing place.
func releaseBlockers(d document.Document, c *inventory.Report, e *validation.EditorialReport, p *policy.Report) int {
	n := 0
	for _, row := range c.Rows {
		if row.Status != "complete" && row.Status != "excluded" {
			n++
		}
	}
	for _, reg := range e.Registries {
		for _, row := range reg.Rows {
			if (reg.Kind == "claims" && row.Status != "verified") || (reg.Kind == "findings" && row.Status == "open" && row.Severity != "note") {
				n++
			}
		}
	}
	for _, row := range p.Diagnostics {
		if row.Disposition == "blocking" {
			n++
		}
	}
	n += len(p.StaleBaseline)
	x := d.NewSectionIndex()
	seen := map[string]bool{}
	for _, ref := range d.PendingReferences() {
		seen[fmt.Sprintf("%d/%s", x.SectionOfNode(ref.Owner), ref.Target)] = true
	}
	return n + len(seen)
}

func TestMissingAndInapplicableSources(t *testing.T) {
	d := fixture(t)
	r := project(t, Input{Document: d})
	if r.Sources.Coverage != NotRun || r.Sources.Claims != NotRun || r.Sources.Findings != NotRun || r.Sources.Diagnostics != NotRun || r.Book.Examples.Requested {
		t.Fatalf("missing sources must be not-run: %+v", r.Sources)
	}
	if r.Totals.Blockers.Total != 2 {
		t.Fatalf("only pending references remain: %+v", r.Totals.Blockers)
	}
	off := &validation.EditorialReport{SchemaVersion: 1, Registries: []validation.EditorialRegistry{
		{Kind: "claims", State: "policy-off", Rows: []validation.EditorialEntry{}},
		{Kind: "findings", State: "not-configured", Rows: []validation.EditorialEntry{}},
	}}
	r = project(t, Input{Document: d, Editorial: off})
	if r.Sources.Claims != "policy-off" || r.Sources.Findings != "not-configured" {
		t.Fatalf("inapplicable registry states must pass through: %+v", r.Sources)
	}
	// Coverage recorded for a different snapshot is never joined.
	stale := coverage(d)
	stale.DocumentFingerprint = "0000000000000000000000000000000000000000000000000000000000000000"
	r = project(t, Input{Document: d, Coverage: stale})
	if r.Sources.Coverage != Inconsistent || r.Totals.Coverage.Total != 0 {
		t.Fatalf("inconsistent coverage was joined: %+v", r.Totals.Coverage)
	}
	if _, err := Project(Input{Document: document.Document{SchemaVersion: 1, Format: "asciidoc", Entry: "x.adoc", Nodes: []document.Node{}}}); err == nil {
		t.Fatal("projected a snapshot without parser identity")
	}
}

// Pending references are attributed from every event, not ED1's capped
// source list, and per-section blocker lists are bounded with a count.
func TestScaleBounds(t *testing.T) {
	d := fixture(t)
	for i := 0; i < 25; i++ {
		d.Nodes = append(d.Nodes, document.Node{Kind: "paragraph", Path: "book.adoc", Line: intp(20 + i), Parent: intp(0)})
		d.Inline = append(d.Inline, document.Inline{Kind: "xref", Owner: len(d.Nodes) - 1, Attributes: map[string]any{"refid": "later"}})
	}
	claims := []validation.EditorialEntry{}
	for i := 0; i < 25; i++ {
		claims = append(claims, validation.EditorialEntry{ID: fmt.Sprintf("c%02d", i), Section: "guide", Claim: "Pending.", Status: "pending"})
	}
	e := &validation.EditorialReport{SchemaVersion: 1, Registries: []validation.EditorialRegistry{{Kind: "claims", State: "recorded", Rows: claims}, {Kind: "findings", State: "recorded", Rows: []validation.EditorialEntry{}}}}
	r := project(t, Input{Document: d, Editorial: e})
	guide := section(t, r, "guide")
	if guide.References != (References{Events: 26, Targets: 1}) {
		t.Fatalf("pending events beyond ED1's source cap: %+v", guide.References)
	}
	if guide.Blockers.Count != 26 || len(guide.Blockers.Items) != MaxSectionBlockers || !guide.Blockers.Truncated {
		t.Fatalf("bounded blockers: count %d items %d truncated %v", guide.Blockers.Count, len(guide.Blockers.Items), guide.Blockers.Truncated)
	}
	if raw, _ := json.Marshal(guide); len(raw) > 16<<10 {
		t.Fatalf("section row %d bytes exceeds the service row limit", len(raw))
	}
}

func TestPendingEventsDetailIsSingularForOneEvent(t *testing.T) {
	for n, want := range map[int]string{1: "1 pending reference event", 2: "2 pending reference events", 0: "0 pending reference events"} {
		if got := pendingEvents(n); got != want {
			t.Fatalf("pendingEvents(%d) = %q, want %q", n, got, want)
		}
	}
}

// Recorded review state is joined as facts only, never as blockers or
// acceptance, and only from a report made from the same snapshot (#15).
func TestReviewStateIsFactsOnly(t *testing.T) {
	d := fixture(t)
	without, err := json.Marshal(project(t, Input{Document: d, Coverage: coverage(d), Editorial: editorial(), Diagnostics: diagnostics()}))
	if err != nil || strings.Contains(string(without), `"reviews"`) {
		t.Fatalf("review keys without a review report: %v", err)
	}
	contents := map[string]document.SectionContent{}
	for _, c := range d.SectionContents() {
		contents[c.Anchor] = c
	}
	rec := func(id, role, anchor, digest string) validation.ReviewRecord {
		return validation.ReviewRecord{ID: id, Revision: "abcdef0", Role: role, Method: "ai-assisted", Evidence: "e", Sections: []validation.ReviewSection{{Anchor: anchor, Version: document.SectionFingerprintVersion, SHA256: digest}}, Findings: []validation.ReviewObservation{{ID: "f1", Observed: "resolved"}}}
	}
	rows := []validation.ReviewRecord{
		rec("r1", "technical", "guide", contents["guide"].Digest),
		rec("r2", "layout", "guide", strings.Repeat("0", 64)),
		rec("r3", "technical", "gone-section", strings.Repeat("0", 64)),
	}
	report := validation.ReviewFreshness(d, rows, map[string]string{"f1": "open"}, validation.ResolveSectionInputs(d, validation.DependencyInputs{}, nil), nil)
	report.DocumentFingerprint = inventory.DocumentFingerprint(d)
	base := project(t, Input{Document: d, Coverage: coverage(d), Editorial: editorial(), Diagnostics: diagnostics()})
	r := project(t, Input{Document: d, Coverage: coverage(d), Editorial: editorial(), Diagnostics: diagnostics(), Reviews: &report})
	if r.Sources.Reviews != Recorded || r.Totals.Blockers != base.Totals.Blockers {
		t.Fatalf("%+v %+v", r.Sources, r.Totals.Blockers)
	}
	guide := section(t, r, "guide")
	if guide.Acceptance != NotRecorded || guide.Reviews == nil || guide.Reviews.State != validation.ReviewStale || len(guide.Reviews.Roles) != 2 {
		t.Fatalf("%+v", guide.Reviews)
	}
	if child := section(t, r, "child"); child.Reviews == nil || child.Reviews.State != validation.ReviewNotReviewed {
		t.Fatalf("%+v", child.Reviews)
	}
	b := r.Book.Reviews
	if b == nil || b.Sections[validation.ReviewStale] != 1 || b.Sections[validation.ReviewNotReviewed] != 1 || len(b.Missing) != 1 || b.Missing[0] != "gone-section" || len(b.Reopened) != 1 {
		t.Fatalf("%+v", b)
	}
	// A report from another snapshot is not joined.
	report.DocumentFingerprint = strings.Repeat("1", 64)
	r = project(t, Input{Document: d, Reviews: &report})
	if r.Sources.Reviews != Inconsistent || section(t, r, "guide").Reviews != nil || r.Book.Reviews != nil {
		t.Fatalf("%+v", r.Sources)
	}
}
