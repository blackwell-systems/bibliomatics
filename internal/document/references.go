package document

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
)

// Reference projection scopes and classes. Local classes follow the same
// precedence as validation: an actual anchor wins over a planned declaration.
const (
	ReferenceLocal         = "local"
	ReferenceInterdocument = "interdocument"
	ReferenceUnclassified  = "unclassified"

	ReferenceResolved   = "resolved"
	ReferencePending    = "pending"
	ReferenceUnresolved = "unresolved"
)

// MaxReferenceSources bounds the sources listed per target. SourceCount
// always reports the full number of distinct owner blocks.
const MaxReferenceSources = 20

// SectionRef identifies the nearest enclosing section of a node. Anchor is
// empty when that section has no ID; NodeIndex is local to one snapshot.
type SectionRef struct {
	NodeIndex int    `json:"node_index"`
	Anchor    string `json:"anchor,omitempty"`
}

// ReferenceSource is one distinct owner block of reference events.
type ReferenceSource struct {
	Owner     int         `json:"owner"`
	Path      string      `json:"path"`
	Line      *int        `json:"line,omitempty"`
	Precision string      `json:"precision"`
	Section   *SectionRef `json:"section,omitempty"`
}

// ReferenceTarget aggregates parser reference events for one destination.
// Events are deduplicated parser conversion events, not macro occurrences.
type ReferenceTarget struct {
	Scope       string            `json:"scope"`
	Target      string            `json:"target"`
	Path        string            `json:"path,omitempty"`
	Class       string            `json:"class"`
	Declared    bool              `json:"declared"`
	Events      int               `json:"events"`
	SourceCount int               `json:"source_count"`
	Sources     []ReferenceSource `json:"sources"`
	Truncated   bool              `json:"truncated"`
	OwnerState  string            `json:"owner_state"`
	Owner       *SectionRef       `json:"owner,omitempty"`
	// DeclaredOwner is the plan's opaque owner label (ED1b), if any.
	DeclaredOwner *PlannedOwner `json:"declared_owner,omitempty"`
}

// OwnerGroup summarizes pending targets declared for one owner label. Owner
// is nil for declared targets without a label. Targets and Events count
// referenced pending targets; Unused counts declared pending targets that
// nothing references yet.
type OwnerGroup struct {
	Owner   *PlannedOwner `json:"owner"`
	Targets int           `json:"targets"`
	Events  int           `json:"events"`
	Unused  int           `json:"unused"`
}

// ReferenceClassTotals counts targets, events and distinct target/owner pairs.
type ReferenceClassTotals struct {
	Targets int `json:"targets"`
	Events  int `json:"events"`
	Sources int `json:"sources"`
}

type ReferenceTotals struct {
	Resolved      ReferenceClassTotals `json:"resolved"`
	Pending       ReferenceClassTotals `json:"pending"`
	Unresolved    ReferenceClassTotals `json:"unresolved"`
	Interdocument ReferenceClassTotals `json:"interdocument"`
	Unclassified  ReferenceClassTotals `json:"unclassified"`
	Declared      int                  `json:"declared"`
	UnusedPlanned int                  `json:"unused_planned"`
}

// ReferenceIdentity names the snapshot a projection was computed from.
// Kind "receipt" carries an evidence receipt digest and edition; kind
// "document" carries a content fingerprint of the decoded snapshot. Neither
// is a source-control revision.
type ReferenceIdentity struct {
	Kind    string `json:"kind"`
	Digest  string `json:"digest"`
	Edition string `json:"edition,omitempty"`
}

// ReferenceFilter records a selection applied to Targets. Totals are always
// computed over the whole snapshot.
type ReferenceFilter struct {
	Target     string `json:"target,omitempty"`
	Class      string `json:"class,omitempty"`
	Owner      string `json:"owner,omitempty"`
	Unassigned bool   `json:"unassigned,omitempty"`
}

func (f ReferenceFilter) empty() bool {
	return f.Target == "" && f.Class == "" && f.Owner == "" && !f.Unassigned
}

type ReferenceReport struct {
	SchemaVersion int               `json:"schema_version"`
	Entry         string            `json:"entry"`
	Parser        Parser            `json:"parser"`
	Identity      ReferenceIdentity `json:"identity"`
	Filter        *ReferenceFilter  `json:"filter,omitempty"`
	Totals        ReferenceTotals   `json:"totals"`
	// PendingByOwner is present only when the snapshot declares owners.
	PendingByOwner []OwnerGroup      `json:"pending_by_owner,omitempty"`
	Targets        []ReferenceTarget `json:"targets"`
}

// References projects classified reference events per destination. It reads
// only the decoded snapshot, including any planned destinations it records.
func (d Document) References(id ReferenceIdentity) (ReferenceReport, error) {
	if d.Parser == nil || d.Inline == nil {
		return ReferenceReport{}, fmt.Errorf("reference projection requires a parser-backed snapshot")
	}
	if err := id.validate(); err != nil {
		return ReferenceReport{}, err
	}
	actual := map[string]bool{}
	for _, a := range d.Anchors() {
		actual[a] = true
	}
	planned := map[string]bool{}
	for _, p := range d.PlannedDestinations {
		planned[p] = true
	}
	sections := enclosingSections(d)

	type key struct{ scope, path, target string }
	type acc struct {
		target ReferenceTarget
		owners map[int]bool
	}
	targets := map[key]*acc{}
	get := func(k key) *acc {
		a := targets[k]
		if a == nil {
			a = &acc{target: ReferenceTarget{Scope: k.scope, Target: k.target, Path: k.path}, owners: map[int]bool{}}
			targets[k] = a
		}
		return a
	}
	for _, event := range d.Inline {
		if event.Kind != "xref" {
			continue
		}
		ref, _ := event.Attributes["refid"].(string)
		external, _ := event.Attributes["path"].(string)
		var k key
		switch {
		case external != "":
			fragment, _ := event.Attributes["fragment"].(string)
			k = key{ReferenceInterdocument, external, fragment}
		case ref == "":
			k = key{scope: ReferenceUnclassified}
		default:
			k = key{scope: ReferenceLocal, target: ref}
		}
		a := get(k)
		a.target.Events++
		if !a.owners[event.Owner] {
			a.owners[event.Owner] = true
			a.target.Sources = append(a.target.Sources, d.referenceSource(event, sections))
		}
	}
	for _, p := range d.PlannedDestinations {
		get(key{scope: ReferenceLocal, target: p})
	}

	r := ReferenceReport{SchemaVersion: 1, Entry: d.Entry, Parser: *d.Parser, Identity: id, Targets: make([]ReferenceTarget, 0, len(targets))}
	located := anchorSections(d, sections)
	for _, a := range targets {
		t := a.target
		t.Declared = t.Scope == ReferenceLocal && planned[t.Target]
		if owner, ok := d.PlannedOwners[t.Target]; ok && t.Declared {
			o := owner
			t.DeclaredOwner = &o
		}
		switch t.Scope {
		case ReferenceLocal:
			switch {
			case actual[t.Target]:
				t.Class = ReferenceResolved
				if s, ok := located[t.Target]; ok && s != nil {
					t.OwnerState, t.Owner = "located", s
				} else if ok {
					t.OwnerState = "outside-section"
				} else {
					t.OwnerState = "unlocated"
				}
			case t.Declared:
				t.Class, t.OwnerState = ReferencePending, "undeclared"
				if t.DeclaredOwner != nil {
					t.OwnerState = "declared"
				}
			default:
				t.Class, t.OwnerState = ReferenceUnresolved, "unknown"
			}
		case ReferenceInterdocument:
			t.Class, t.OwnerState = ReferenceInterdocument, "external"
		default:
			t.Class, t.OwnerState = ReferenceUnclassified, "unknown"
		}
		sortSources(t.Sources)
		t.SourceCount = len(t.Sources)
		if t.Sources == nil {
			t.Sources = []ReferenceSource{}
		}
		if len(t.Sources) > MaxReferenceSources {
			t.Sources, t.Truncated = t.Sources[:MaxReferenceSources], true
		}
		r.Totals.add(t)
		r.Targets = append(r.Targets, t)
	}
	sortTargets(r.Targets)
	if len(d.PlannedOwners) > 0 {
		r.PendingByOwner = ownerGroups(r.Targets)
	}
	return r, nil
}

func ownerLess(a, b *PlannedOwner) bool {
	if a == nil || b == nil {
		return a == nil && b != nil
	}
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	return a.Title < b.Title
}

// ownerGroups groups declared pending targets by owner label, unassigned
// first, then by owner ID and title.
func ownerGroups(targets []ReferenceTarget) []OwnerGroup {
	index := map[PlannedOwner]int{}
	groups := []OwnerGroup{}
	unassigned := -1
	for _, t := range targets {
		if t.Class != ReferencePending {
			continue
		}
		var g *OwnerGroup
		if t.DeclaredOwner == nil {
			if unassigned < 0 {
				unassigned = len(groups)
				groups = append(groups, OwnerGroup{})
			}
			g = &groups[unassigned]
		} else {
			i, ok := index[*t.DeclaredOwner]
			if !ok {
				o := *t.DeclaredOwner
				i = len(groups)
				index[o] = i
				groups = append(groups, OwnerGroup{Owner: &o})
			}
			g = &groups[i]
		}
		if t.Events == 0 {
			g.Unused++
		} else {
			g.Targets++
			g.Events += t.Events
		}
	}
	sort.Slice(groups, func(i, j int) bool { return ownerLess(groups[i].Owner, groups[j].Owner) })
	return groups
}

func (t *ReferenceTotals) class(name string) *ReferenceClassTotals {
	switch name {
	case ReferenceResolved:
		return &t.Resolved
	case ReferencePending:
		return &t.Pending
	case ReferenceUnresolved:
		return &t.Unresolved
	case ReferenceInterdocument:
		return &t.Interdocument
	case ReferenceUnclassified:
		return &t.Unclassified
	}
	return nil
}

func (t *ReferenceTotals) add(target ReferenceTarget) {
	c := t.class(target.Class)
	c.Targets++
	c.Events += target.Events
	c.Sources += target.SourceCount
	if target.Declared {
		t.Declared++
		if target.Class == ReferencePending && target.Events == 0 {
			t.UnusedPlanned++
		}
	}
}

// Select returns a copy whose Targets are restricted to an exact target ID
// and/or class. Totals still describe the complete snapshot.
func (r ReferenceReport) Select(f ReferenceFilter) (ReferenceReport, error) {
	if f.Class != "" && (&ReferenceTotals{}).class(f.Class) == nil {
		return r, fmt.Errorf("unknown reference class %q", f.Class)
	}
	if f.Owner != "" && f.Unassigned {
		return r, fmt.Errorf("owner and unassigned selections are mutually exclusive")
	}
	if f.empty() {
		return r, nil
	}
	out := r
	out.Filter = &f
	out.Targets = []ReferenceTarget{}
	for _, t := range r.Targets {
		if (f.Target == "" || t.Target == f.Target) && (f.Class == "" || t.Class == f.Class) &&
			(f.Owner == "" || (t.DeclaredOwner != nil && t.DeclaredOwner.ID == f.Owner)) &&
			(!f.Unassigned || (t.Declared && t.DeclaredOwner == nil)) {
			out.Targets = append(out.Targets, t)
		}
	}
	return out, nil
}

func classRank(class string) int {
	switch class {
	case ReferenceResolved:
		return 0
	case ReferencePending:
		return 1
	case ReferenceUnresolved:
		return 2
	case ReferenceInterdocument:
		return 3
	}
	return 4
}

func targetLess(a, b ReferenceTarget) bool {
	if classRank(a.Class) != classRank(b.Class) {
		return classRank(a.Class) < classRank(b.Class)
	}
	if a.Path != b.Path {
		return a.Path < b.Path
	}
	return a.Target < b.Target
}

func sortTargets(ts []ReferenceTarget) {
	sort.Slice(ts, func(i, j int) bool { return targetLess(ts[i], ts[j]) })
}

func sortSources(ss []ReferenceSource) {
	sort.Slice(ss, func(i, j int) bool {
		a, b := ss[i], ss[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		al, bl := 0, 0
		if a.Line != nil {
			al = *a.Line
		}
		if b.Line != nil {
			bl = *b.Line
		}
		if al != bl {
			return al < bl
		}
		return a.Owner < b.Owner
	})
}

// enclosingSections maps each node to its nearest enclosing section node
// (itself for a section), or -1 when it lies outside every section.
func enclosingSections(d Document) []int {
	out := make([]int, len(d.Nodes))
	for i, n := range d.Nodes {
		switch {
		case n.Kind == "section":
			out[i] = i
		case n.Parent != nil:
			out[i] = out[*n.Parent]
		default:
			out[i] = -1
		}
	}
	return out
}

func sectionRef(d Document, sections []int, node int) *SectionRef {
	if node < 0 || node >= len(sections) || sections[node] < 0 {
		return nil
	}
	s := sections[node]
	return &SectionRef{NodeIndex: s, Anchor: d.Nodes[s].ID}
}

// anchorSections locates actual anchors defined by exactly one node or one
// inline anchor owner. A nil value means the anchor lies outside any section;
// an absent key means it cannot be located (catalog-only or ambiguous).
func anchorSections(d Document, sections []int) map[string]*SectionRef {
	owners := map[string][]int{}
	for i, n := range d.Nodes {
		if n.ID != "" {
			owners[n.ID] = append(owners[n.ID], i)
		}
	}
	for _, e := range d.Inline {
		if (e.Kind == "ref" || e.Kind == "bibref") && e.ID != "" {
			seen := false
			for _, o := range owners[e.ID] {
				seen = seen || o == e.Owner
			}
			if !seen {
				owners[e.ID] = append(owners[e.ID], e.Owner)
			}
		}
	}
	out := map[string]*SectionRef{}
	for id, nodes := range owners {
		if len(nodes) == 1 {
			out[id] = sectionRef(d, sections, nodes[0])
		}
	}
	return out
}

func (d Document) referenceSource(e Inline, sections []int) ReferenceSource {
	owner := d.Nodes[e.Owner]
	s := ReferenceSource{Owner: e.Owner, Path: owner.Path, Line: owner.Line, Precision: "unknown", Section: sectionRef(d, sections, e.Owner)}
	if e.SourcePath != "" {
		s.Path, s.Line = e.SourcePath, e.SourceLine
	}
	if s.Path == "" {
		s.Path = d.Entry
	}
	if e.SourcePrecision == "block" && s.Line != nil {
		s.Precision = "block"
	}
	return s
}

func (id ReferenceIdentity) validate() error {
	switch id.Kind {
	case "receipt":
		if id.Edition == "" {
			return fmt.Errorf("receipt reference identity requires an edition")
		}
	case "document":
		if id.Edition != "" {
			return fmt.Errorf("document reference identity has no edition")
		}
	default:
		return fmt.Errorf("unknown reference identity kind %q", id.Kind)
	}
	if len(id.Digest) != 64 {
		return fmt.Errorf("reference identity requires a SHA-256 digest")
	}
	for _, c := range id.Digest {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return fmt.Errorf("reference identity requires a lowercase hex digest")
		}
	}
	return nil
}

// DecodeReferenceReport strictly decodes a report and rechecks its accounting.
func DecodeReferenceReport(data []byte) (ReferenceReport, error) {
	var r ReferenceReport
	if len(data) > MaxSnapshotBytes {
		return r, fmt.Errorf("reference report exceeds size limit")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("trailing reference report JSON")
	}
	if r.SchemaVersion != 1 || r.Entry == "" || r.Parser.Name == "" || r.Parser.Version == "" || r.Targets == nil {
		return r, fmt.Errorf("invalid reference report")
	}
	if err := r.Identity.validate(); err != nil {
		return r, err
	}
	var totals ReferenceTotals
	seen := map[[3]string]bool{}
	for i, t := range r.Targets {
		if totals.class(t.Class) == nil || t.Events < 0 || t.SourceCount < len(t.Sources) || t.Sources == nil ||
			t.Truncated != (t.SourceCount > len(t.Sources)) || len(t.Sources) > MaxReferenceSources ||
			(t.Events == 0) != (t.SourceCount == 0) || t.SourceCount > t.Events {
			return r, fmt.Errorf("invalid reference target %q", t.Target)
		}
		local := t.Class == ReferenceResolved || t.Class == ReferencePending || t.Class == ReferenceUnresolved
		if (local && (t.Scope != ReferenceLocal || t.Target == "" || t.Path != "")) ||
			(t.Class == ReferenceInterdocument && (t.Scope != ReferenceInterdocument || t.Path == "" || t.Declared)) ||
			(t.Class == ReferenceUnclassified && (t.Scope != ReferenceUnclassified || t.Target != "" || t.Path != "" || t.Declared)) ||
			(t.Class == ReferencePending && !t.Declared) || (t.Class == ReferenceUnresolved && t.Declared) ||
			(t.Events == 0 && !t.Declared) {
			return r, fmt.Errorf("inconsistent reference target %q", t.Target)
		}
		if t.DeclaredOwner != nil && (!t.Declared || t.DeclaredOwner.validate() != nil) {
			return r, fmt.Errorf("invalid declared owner for %q", t.Target)
		}
		if t.Class == ReferencePending && (t.OwnerState == "declared") != (t.DeclaredOwner != nil) {
			return r, fmt.Errorf("inconsistent owner state for %q", t.Target)
		}
		k := [3]string{t.Scope, t.Path, t.Target}
		if seen[k] {
			return r, fmt.Errorf("duplicate reference target %q", t.Target)
		}
		seen[k] = true
		if i > 0 && !targetLess(r.Targets[i-1], t) {
			return r, fmt.Errorf("reference targets out of order")
		}
		totals.add(t)
	}
	if r.Filter == nil {
		if totals != r.Totals {
			return r, fmt.Errorf("inconsistent reference totals")
		}
		owned := false
		for _, t := range r.Targets {
			owned = owned || t.DeclaredOwner != nil
		}
		var want []OwnerGroup
		if owned {
			want = ownerGroups(r.Targets)
		}
		if !reflect.DeepEqual(want, r.PendingByOwner) && (len(want) != 0 || len(r.PendingByOwner) != 0) {
			return r, fmt.Errorf("inconsistent pending owner summary")
		}
	} else if r.Filter.empty() || (r.Filter.Owner != "" && r.Filter.Unassigned) {
		return r, fmt.Errorf("empty or contradictory reference filter")
	}
	return r, nil
}

// Reference transitions between two projections of the same entry.
const (
	TransitionNewlyResolved = "newly_resolved"
	TransitionRegressed     = "regressed"
	TransitionNowPending    = "now_pending"
	TransitionNowUnresolved = "now_unresolved"
	TransitionNew           = "new"
	TransitionRemoved       = "removed"
	TransitionChanged       = "changed"
	TransitionUnchanged     = "unchanged"
)

type ReferenceChange struct {
	Scope          string `json:"scope"`
	Target         string `json:"target"`
	Path           string `json:"path,omitempty"`
	Transition     string `json:"transition"`
	BeforeClass    string `json:"before_class,omitempty"`
	AfterClass     string `json:"after_class,omitempty"`
	BeforeEvents   int    `json:"before_events"`
	AfterEvents    int    `json:"after_events"`
	BeforeDeclared bool   `json:"before_declared"`
	AfterDeclared  bool   `json:"after_declared"`
	BeforeOwner    string `json:"before_owner,omitempty"`
	AfterOwner     string `json:"after_owner,omitempty"`
}

type ReferenceComparison struct {
	SchemaVersion int               `json:"schema_version"`
	Entry         string            `json:"entry"`
	Before        ReferenceIdentity `json:"before"`
	After         ReferenceIdentity `json:"after"`
	Transitions   map[string]int    `json:"transitions"`
	Changes       []ReferenceChange `json:"changes"`
}

// CompareReferences compares two complete projections by stable target key.
// It rejects filtered, incompatible or contradictory inputs instead of
// returning a partial comparison.
func CompareReferences(before, after ReferenceReport) (ReferenceComparison, error) {
	if before.SchemaVersion != 1 || after.SchemaVersion != 1 {
		return ReferenceComparison{}, fmt.Errorf("unsupported reference report schema")
	}
	if before.Filter != nil || after.Filter != nil {
		return ReferenceComparison{}, fmt.Errorf("filtered reference reports cannot be compared")
	}
	if before.Entry != after.Entry {
		return ReferenceComparison{}, fmt.Errorf("reference reports describe different entries: %q and %q", before.Entry, after.Entry)
	}
	if before.Identity.Kind != after.Identity.Kind || before.Identity.Edition != after.Identity.Edition {
		return ReferenceComparison{}, fmt.Errorf("reference reports have incompatible identity scope")
	}
	if before.Identity == after.Identity && !reflect.DeepEqual(before, after) {
		return ReferenceComparison{}, fmt.Errorf("reference reports share an identity but differ")
	}
	type key struct{ scope, path, target string }
	index := func(r ReferenceReport) map[key]ReferenceTarget {
		m := make(map[key]ReferenceTarget, len(r.Targets))
		for _, t := range r.Targets {
			m[key{t.Scope, t.Path, t.Target}] = t
		}
		return m
	}
	b, a := index(before), index(after)
	keys := make([]key, 0, len(b)+len(a))
	for k := range b {
		keys = append(keys, k)
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].scope != keys[j].scope {
			return keys[i].scope < keys[j].scope
		}
		if keys[i].path != keys[j].path {
			return keys[i].path < keys[j].path
		}
		return keys[i].target < keys[j].target
	})
	c := ReferenceComparison{SchemaVersion: 1, Entry: after.Entry, Before: before.Identity, After: after.Identity, Transitions: map[string]int{}, Changes: []ReferenceChange{}}
	for _, k := range keys {
		bt, inBefore := b[k]
		at, inAfter := a[k]
		ch := ReferenceChange{Scope: k.scope, Target: k.target, Path: k.path, BeforeEvents: bt.Events, AfterEvents: at.Events, BeforeDeclared: bt.Declared, AfterDeclared: at.Declared}
		if bt.DeclaredOwner != nil {
			ch.BeforeOwner = bt.DeclaredOwner.ID
		}
		if at.DeclaredOwner != nil {
			ch.AfterOwner = at.DeclaredOwner.ID
		}
		if inBefore {
			ch.BeforeClass = bt.Class
		}
		if inAfter {
			ch.AfterClass = at.Class
		}
		ch.Transition = transition(bt, at)
		c.Transitions[ch.Transition]++
		if ch.Transition != TransitionUnchanged {
			c.Changes = append(c.Changes, ch)
		}
	}
	return c, nil
}

// declarationChanged reports a change in declaration or owner label alone.
func declarationChanged(before, after ReferenceTarget) bool {
	if before.Declared != after.Declared {
		return true
	}
	if (before.DeclaredOwner == nil) != (after.DeclaredOwner == nil) {
		return true
	}
	return before.DeclaredOwner != nil && *before.DeclaredOwner != *after.DeclaredOwner
}

func transition(before, after ReferenceTarget) string {
	switch {
	case before.Events == 0 && after.Events > 0:
		if after.Class == ReferenceResolved && before.Class == ReferencePending {
			return TransitionNewlyResolved
		}
		return TransitionNew
	case before.Events > 0 && after.Events == 0:
		return TransitionRemoved
	case before.Events == 0 && after.Events == 0:
		if declarationChanged(before, after) {
			return TransitionChanged
		}
		return TransitionUnchanged
	}
	switch {
	case before.Class == after.Class:
		if declarationChanged(before, after) {
			return TransitionChanged
		}
		return TransitionUnchanged
	case after.Class == ReferenceResolved:
		return TransitionNewlyResolved
	case before.Class == ReferenceResolved:
		return TransitionRegressed
	case after.Class == ReferencePending:
		return TransitionNowPending
	case after.Class == ReferenceUnresolved:
		return TransitionNowUnresolved
	}
	return TransitionChanged
}
