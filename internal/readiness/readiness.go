// Package readiness projects recorded publication evidence onto manuscript
// sections (ED2). It is a pure, read-only join of one sealed snapshot with
// the registries recorded in the same receipt. It computes no score and
// infers no approval: a section with no recorded blockers is reported as
// exactly that.
package readiness

import (
	"fmt"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

// Bounds keep each projected row within the shared service row limits.
const (
	MaxSectionBlockers = 20
	MaxListedItems     = 50
	maxDetail          = 160
)

// Source states. Registry states (unavailable, policy-off, not-configured)
// pass through unchanged from the editorial report.
const (
	Recorded     = "recorded"
	NotRun       = "not-run"
	Inconsistent = "inconsistent"
	NotRecorded  = "not-recorded"
)

// Blocker kinds follow the existing release rules for each source.
const (
	BlockerCoverage   = "coverage"
	BlockerClaim      = "claim"
	BlockerFinding    = "finding"
	BlockerDiagnostic = "diagnostic"
	BlockerReference  = "reference"
	BlockerBaseline   = "stale-baseline"
)

// Input is the decoded evidence of one receipt. A nil report means the
// artifact was not recorded in the run.
type Input struct {
	Document    document.Document
	Coverage    *inventory.Report
	Editorial   *validation.EditorialReport
	Diagnostics *policy.Report
	// Reviews is a recorded `reviews status` report, when the receipt has
	// one. Review state is reported as facts; it never creates a blocker or
	// acceptance.
	Reviews *validation.ReviewReport
}

type Blocker struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Detail string `json:"detail"`
}

// Blockers is a bounded, sorted list with its full count.
type Blockers struct {
	Count     int       `json:"count"`
	Items     []Blocker `json:"items"`
	Truncated bool      `json:"truncated"`
}

type References struct {
	Events  int `json:"events"`
	Targets int `json:"targets"`
}

// Facts are the per-source counts attributed to one place. Counts are keyed
// by the source's own status vocabulary.
type Facts struct {
	Coverage    map[string]int `json:"coverage"`
	Claims      map[string]int `json:"claims"`
	Findings    map[string]int `json:"findings"`
	Diagnostics map[string]int `json:"diagnostics"`
	References  References     `json:"pending_references"`
}

type Section struct {
	NodeIndex     int    `json:"node_index"`
	Anchor        string `json:"anchor,omitempty"`
	Identity      string `json:"identity"`
	Title         string `json:"title"`
	Path          string `json:"path,omitempty"`
	Line          *int   `json:"line,omitempty"`
	Depth         int    `json:"depth"`
	ParentSection *int   `json:"parent_section,omitempty"`
	Facts
	// Acceptance is section-scoped review or approval; none is recorded
	// before ED5, so it is always not-recorded.
	Acceptance string `json:"acceptance"`
	// Reviews is present only when the receipt records a review report.
	Reviews  *SectionReviews `json:"reviews,omitempty"`
	Blockers Blockers        `json:"blockers"`
}

// SectionReviews is a section's recorded review state: the least current
// latest review across roles, and each role's latest. Not acceptance.
type SectionReviews struct {
	State string                       `json:"state"`
	Roles []validation.RoleReviewState `json:"roles"`
}

// BookReviews summarizes the recorded review report: sections by review
// state, reviewed anchors no longer in the snapshot, and finding history.
type BookReviews struct {
	Sections       map[string]int `json:"sections"`
	Missing        []string       `json:"missing"`
	Reopened       []string       `json:"reopened_findings"`
	CarriedForward []string       `json:"carried_forward_findings"`
}

// Item is a row that names an anchor that cannot be placed in one section.
type Item struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Anchor string `json:"anchor"`
	Reason string `json:"reason"`
}

type Unattributed struct {
	Facts
	Count     int      `json:"count"`
	Items     []Item   `json:"items"`
	Truncated bool     `json:"truncated"`
	Blockers  Blockers `json:"blockers"`
}

type Examples struct {
	Requested   bool   `json:"requested"`
	Failures    int    `json:"failures"`
	Attribution string `json:"attribution"`
}

// Book holds facts that have no section attribution: unplanned or excluded
// coverage, diagnostics without an anchor, stale baseline entries and
// examples.
type Book struct {
	Facts
	StaleBaseline         int          `json:"stale_baseline"`
	ManuscriptUnavailable bool         `json:"manuscript_unavailable,omitempty"`
	Examples              Examples     `json:"examples"`
	Reviews               *BookReviews `json:"reviews,omitempty"`
	Blockers              Blockers     `json:"blockers"`
}

type Sources struct {
	Coverage    string `json:"coverage"`
	Claims      string `json:"claims"`
	Findings    string `json:"findings"`
	Diagnostics string `json:"diagnostics"`
	References  string `json:"pending_references"`
	Acceptance  string `json:"acceptance"`
	// Reviews is present only when the receipt records a review report.
	Reviews string `json:"reviews,omitempty"`
}

// Placement counts where each source's rows went. For every source,
// Total = Sections + Unattributed + Book.
type Placement struct {
	Total        int `json:"total"`
	Sections     int `json:"sections"`
	Unattributed int `json:"unattributed"`
	Book         int `json:"book"`
}

type Totals struct {
	Sections    int       `json:"sections"`
	Coverage    Placement `json:"coverage"`
	Claims      Placement `json:"claims"`
	Findings    Placement `json:"findings"`
	Diagnostics Placement `json:"diagnostics"`
	References  Placement `json:"pending_references"`
	Blockers    Placement `json:"blockers"`
}

type Report struct {
	Entry        string       `json:"entry"`
	Sources      Sources      `json:"sources"`
	Totals       Totals       `json:"totals"`
	Sections     []Section    `json:"sections"`
	Unattributed Unattributed `json:"unattributed"`
	Book         Book         `json:"book"`
}

func newFacts() Facts {
	return Facts{Coverage: map[string]int{}, Claims: map[string]int{}, Findings: map[string]int{}, Diagnostics: map[string]int{}}
}

func detail(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxDetail {
		cut := maxDetail
		for cut > 0 && s[cut]&0xC0 == 0x80 {
			cut--
		}
		s = s[:cut] + "…"
	}
	return s
}

// collector accumulates one placement target's blockers before bounding.
type collector struct{ all []Blocker }

func (c *collector) add(b Blocker) { c.all = append(c.all, b) }
func (c *collector) bound(limit int) Blockers {
	sort.Slice(c.all, func(i, j int) bool {
		if c.all[i].Kind != c.all[j].Kind {
			return c.all[i].Kind < c.all[j].Kind
		}
		return c.all[i].ID < c.all[j].ID
	})
	out := Blockers{Count: len(c.all), Items: []Blocker{}}
	for i, b := range c.all {
		if i == limit {
			out.Truncated = true
			break
		}
		out.Items = append(out.Items, b)
	}
	return out
}

// Project joins the recorded evidence of one receipt with its sections.
func Project(in Input) (Report, error) {
	d := in.Document
	if d.Parser == nil {
		return Report{}, fmt.Errorf("section readiness requires a parser-backed snapshot")
	}
	index := d.NewSectionIndex()
	r := Report{Entry: d.Entry, Sections: []Section{}}
	r.Sources = Sources{Coverage: NotRun, Claims: NotRun, Findings: NotRun, Diagnostics: NotRun, References: Recorded, Acceptance: NotRecorded}

	// Sections in document order, with their identity, depth and parent.
	position := map[int]int{}
	anchorCount := map[string]int{}
	for _, n := range d.Nodes {
		if n.Kind == "section" && n.ID != "" {
			anchorCount[n.ID]++
		}
	}
	for i, n := range d.Nodes {
		if n.Kind != "section" {
			continue
		}
		s := Section{NodeIndex: i, Anchor: n.ID, Title: n.Title, Path: n.Path, Line: n.Line, Facts: newFacts(), Acceptance: NotRecorded}
		switch {
		case n.ID == "":
			s.Identity = "local"
		case anchorCount[n.ID] > 1:
			s.Identity = "ambiguous"
		default:
			s.Identity = "anchor"
		}
		for p := n.Parent; p != nil; p = d.Nodes[*p].Parent {
			if d.Nodes[*p].Kind == "section" {
				if s.ParentSection == nil {
					parent := *p
					s.ParentSection = &parent
				}
				s.Depth++
			}
		}
		position[i] = len(r.Sections)
		r.Sections = append(r.Sections, s)
	}
	r.Totals.Sections = len(r.Sections)
	sectionBlockers := make([]collector, len(r.Sections))
	var unattributedBlockers, bookBlockers collector
	r.Unattributed.Facts, r.Book.Facts = newFacts(), newFacts()
	var items []Item

	// place attributes one row by anchor and reports where it went.
	place := func(kind, id, anchor string) (*Facts, *collector, *Placement) {
		var placement *Placement
		switch kind {
		case BlockerCoverage:
			placement = &r.Totals.Coverage
		case BlockerClaim:
			placement = &r.Totals.Claims
		case BlockerFinding:
			placement = &r.Totals.Findings
		case BlockerDiagnostic:
			placement = &r.Totals.Diagnostics
		}
		placement.Total++
		if anchor == "" {
			placement.Book++
			return &r.Book.Facts, &bookBlockers, placement
		}
		node, state := index.SectionOfAnchor(anchor)
		if state == document.AnchorResolved {
			placement.Sections++
			k := position[node]
			return &r.Sections[k].Facts, &sectionBlockers[k], placement
		}
		placement.Unattributed++
		items = append(items, Item{Kind: kind, ID: id, Anchor: anchor, Reason: state})
		return &r.Unattributed.Facts, &unattributedBlockers, placement
	}

	// Coverage: release requires every row complete or excluded.
	if in.Coverage != nil {
		if in.Coverage.DocumentFingerprint != inventory.DocumentFingerprint(d) {
			r.Sources.Coverage = Inconsistent
		} else {
			r.Sources.Coverage = Recorded
			for _, row := range in.Coverage.Rows {
				facts, blockers, _ := place(BlockerCoverage, row.ID, row.Section)
				facts.Coverage[row.Status]++
				if row.Status != "complete" && row.Status != "excluded" {
					blockers.add(Blocker{BlockerCoverage, row.ID, row.Status})
				}
			}
		}
	}

	// Claims and findings: the editorial release rules.
	if in.Editorial != nil {
		for _, reg := range in.Editorial.Registries {
			kind := BlockerClaim
			if reg.Kind == "findings" {
				kind = BlockerFinding
				r.Sources.Findings = reg.State
			} else {
				r.Sources.Claims = reg.State
			}
			for _, row := range reg.Rows {
				facts, blockers, _ := place(kind, row.ID, row.Section)
				if kind == BlockerClaim {
					facts.Claims[row.Status]++
					if row.Status != "verified" {
						blockers.add(Blocker{BlockerClaim, row.ID, detail(row.Status + ": " + row.Claim)})
					}
				} else {
					facts.Findings[row.Status]++
					if row.Status == "open" && row.Severity != "note" {
						blockers.add(Blocker{BlockerFinding, row.ID, detail(row.Severity + ": " + row.Description)})
					}
				}
			}
		}
	}

	// Diagnostics: blocking dispositions, attributed by recorded anchor.
	if in.Diagnostics != nil {
		r.Sources.Diagnostics = Recorded
		scope := in.Diagnostics.CheckScope
		if scope != nil {
			r.Book.Examples.Requested = scope.ExamplesRequested
			r.Book.ManuscriptUnavailable = scope.ManuscriptUnavailable
		}
		for _, row := range in.Diagnostics.Diagnostics {
			if row.Rule == "example-execution" {
				r.Book.Examples.Failures++
			}
			facts, blockers, _ := place(BlockerDiagnostic, row.Fingerprint, row.Anchor)
			facts.Diagnostics[row.Disposition]++
			if row.Disposition == "blocking" {
				blockers.add(Blocker{BlockerDiagnostic, row.Fingerprint, detail(row.Rule + ": " + row.Where + ": " + row.Message)})
			}
		}
		for _, entry := range in.Diagnostics.StaleBaseline {
			r.Book.StaleBaseline++
			bookBlockers.add(Blocker{BlockerBaseline, entry, "baseline entry no longer matches a finding"})
		}
	}
	r.Book.Examples.Attribution = "unsupported"

	// Pending references: every pending event blocks release; attribute
	// each to the section of the block that references it.
	targets := map[int]map[string]int{}
	var bookTargets map[string]int
	for _, ref := range d.PendingReferences() {
		r.Totals.References.Total++
		node := index.SectionOfNode(ref.Owner)
		if node < 0 {
			r.Totals.References.Book++
			r.Book.References.Events++
			if bookTargets == nil {
				bookTargets = map[string]int{}
			}
			bookTargets[ref.Target]++
			continue
		}
		r.Totals.References.Sections++
		k := position[node]
		r.Sections[k].References.Events++
		if targets[k] == nil {
			targets[k] = map[string]int{}
		}
		targets[k][ref.Target]++
	}
	pendingBlockers := func(counts map[string]int, c *collector) int {
		for target, n := range counts {
			c.add(Blocker{BlockerReference, target, pendingEvents(n)})
		}
		return len(counts)
	}
	for k, counts := range targets {
		r.Sections[k].References.Targets = pendingBlockers(counts, &sectionBlockers[k])
	}
	r.Book.References.Targets = pendingBlockers(bookTargets, &bookBlockers)

	// Bound and total the blockers.
	for k := range r.Sections {
		r.Sections[k].Blockers = sectionBlockers[k].bound(MaxSectionBlockers)
		r.Totals.Blockers.Sections += r.Sections[k].Blockers.Count
	}
	r.Unattributed.Blockers = unattributedBlockers.bound(MaxListedItems)
	r.Book.Blockers = bookBlockers.bound(MaxListedItems)
	r.Totals.Blockers.Unattributed = r.Unattributed.Blockers.Count
	r.Totals.Blockers.Book = r.Book.Blockers.Count
	r.Totals.Blockers.Total = r.Totals.Blockers.Sections + r.Totals.Blockers.Unattributed + r.Totals.Blockers.Book

	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		return items[i].ID < items[j].ID
	})
	r.Unattributed.Count = len(items)
	r.Unattributed.Items = []Item{}
	for i, item := range items {
		if i == MaxListedItems {
			r.Unattributed.Truncated = true
			break
		}
		r.Unattributed.Items = append(r.Unattributed.Items, item)
	}
	if in.Reviews != nil {
		projectReviews(&r, d, *in.Reviews)
	}
	return r, nil
}

// projectReviews attaches a recorded review report made from this same
// snapshot. A report from another snapshot is inconsistent and not joined.
func projectReviews(r *Report, d document.Document, report validation.ReviewReport) {
	if report.DocumentFingerprint == "" || report.DocumentFingerprint != inventory.DocumentFingerprint(d) {
		r.Sources.Reviews = Inconsistent
		return
	}
	r.Sources.Reviews = Recorded
	byAnchor := map[string]validation.SectionReviewState{}
	for _, s := range report.Sections {
		byAnchor[s.Anchor] = s
	}
	book := &BookReviews{Sections: map[string]int{}, Missing: []string{}, Reopened: []string{}, CarriedForward: []string{}}
	present := map[string]bool{}
	for i := range r.Sections {
		sec := &r.Sections[i]
		if sec.Identity != "anchor" {
			continue
		}
		present[sec.Anchor] = true
		state := SectionReviews{State: validation.ReviewNotReviewed, Roles: []validation.RoleReviewState{}}
		if s, ok := byAnchor[sec.Anchor]; ok && len(s.Roles) > 0 {
			state = SectionReviews{State: s.State, Roles: s.Roles}
		}
		sec.Reviews = &state
		book.Sections[state.State]++
	}
	for _, s := range report.Sections {
		if !present[s.Anchor] && len(s.Roles) > 0 {
			book.Missing = append(book.Missing, s.Anchor)
		}
	}
	for _, f := range report.Findings {
		if f.Reopened {
			book.Reopened = append(book.Reopened, f.ID)
		}
		if f.CarriedForward {
			book.CarriedForward = append(book.CarriedForward, f.ID)
		}
	}
	r.Book.Reviews = book
}

// pendingEvents describes a reference blocker's recorded event count.
func pendingEvents(n int) string {
	if n == 1 {
		return "1 pending reference event"
	}
	return fmt.Sprintf("%d pending reference events", n)
}
