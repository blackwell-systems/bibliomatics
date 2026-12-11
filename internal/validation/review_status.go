package validation

import (
	"sort"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// Review freshness states. A section is fresh only when its content matches
// and every file it shows was recorded and still matches; otherwise it is
// unknown, never assumed fresh.
const (
	ReviewFresh       = "fresh"
	ReviewStale       = "stale"
	ReviewUnknown     = "unknown"
	ReviewMissing     = "missing"
	ReviewNotReviewed = "not-reviewed"
)

type ReviewSectionStatus struct {
	Anchor string `json:"anchor"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type ReviewFindingStatus struct {
	ID       string `json:"id"`
	Observed string `json:"observed"`
	Current  string `json:"current"`
}

type ReviewStatus struct {
	ID       string                `json:"id"`
	Revision string                `json:"revision"`
	Role     string                `json:"role"`
	Method   string                `json:"method"`
	Evidence string                `json:"evidence"`
	Sections []ReviewSectionStatus `json:"sections"`
	Findings []ReviewFindingStatus `json:"findings"`
}

// RoleReviewState is the latest review of a section in one role, in
// registry order.
type RoleReviewState struct {
	Role   string `json:"role"`
	State  string `json:"state"`
	Latest string `json:"latest_review"`
}

// SectionReviewState summarizes a section's reviews. Each role keeps its own
// latest state, so a fresh review in one role never masks a stale one in
// another; State is the least current of them (missing, stale, unknown,
// fresh), or not-reviewed.
type SectionReviewState struct {
	Anchor  string            `json:"anchor"`
	State   string            `json:"state"`
	Roles   []RoleReviewState `json:"roles"`
	Reviews []string          `json:"reviews"`
}

var stateRank = map[string]int{ReviewMissing: 0, ReviewStale: 1, ReviewUnknown: 2, ReviewFresh: 3}

type FindingObservation struct {
	Review   string `json:"review"`
	Observed string `json:"observed"`
}

// FindingHistory lists every review observation of a finding in registry
// order. Reopened: observed resolved or accepted, then later open, either
// by a later review or by the registry now. Carried forward: observed open
// by two or more reviews.
type FindingHistory struct {
	ID             string               `json:"id"`
	Current        string               `json:"current"`
	Observations   []FindingObservation `json:"observations"`
	Reopened       bool                 `json:"reopened"`
	CarriedForward bool                 `json:"carried_forward"`
}

type ReviewReport struct {
	SchemaVersion int `json:"schema_version"`
	// DocumentFingerprint identifies the snapshot the report was made from,
	// so a sealed report is joined only with that snapshot.
	DocumentFingerprint string               `json:"document_fingerprint,omitempty"`
	FingerprintVersion  string               `json:"fingerprint_version"`
	Reviews             []ReviewStatus       `json:"reviews"`
	Sections            []SectionReviewState `json:"sections"`
	Findings            []FindingHistory     `json:"findings"`
	Limits              string               `json:"limits"`
}

const reviewLimits = "Records are recorded, not authenticated; a method of human or ai-assisted is the recorder's statement. Freshness compares section content and recorded file digests only. No review is acceptance or approval."

// SectionInputs are the resolved dependencies of every section and a way to
// hash files now. Digest may be nil when no files can be read.
type SectionInputs struct {
	Dependencies map[string][]Dependency
	Unresolved   []UnresolvedDependency
	Digest       func(string) (string, bool)
}

// ResolveSectionInputs resolves dependencies against a file system. A nil
// file system resolves only what the snapshot alone determines.
func ResolveSectionInputs(d document.Document, in DependencyInputs, fs FileSystem) SectionInputs {
	if fs == nil {
		fs = emptyFS{}
	}
	deps, unresolved := SectionDependencies(d, in, fs)
	si := SectionInputs{Dependencies: deps, Unresolved: unresolved}
	if _, ok := fs.(emptyFS); !ok {
		si.Digest = fs.Digest
	}
	return si
}

type emptyFS struct{}

func (emptyFS) Digest(string) (string, bool) { return "", false }
func (emptyFS) Read(string) ([]byte, bool)   { return nil, false }
func (emptyFS) Glob(string) []string         { return nil }
func (emptyFS) List(string) []string         { return nil }
func (emptyFS) Walk(string) []string         { return nil }

// ReviewFreshness projects recorded reviews onto a current snapshot. A
// section is fresh only when its own content and every file it depends on
// (shown images or their declared inputs, included examples) match what the
// review recorded. Only sections whose content or dependencies changed become
// stale; other sections keep their state. findingStatus maps finding IDs to
// their current registry status. requested lists sections that must appear
// even when no review covers them.
func ReviewFreshness(d document.Document, rows []ReviewRecord, findingStatus map[string]string, inputs SectionInputs, requested []string) ReviewReport {
	report := ReviewReport{SchemaVersion: 1, FingerprintVersion: document.SectionFingerprintVersion, Reviews: []ReviewStatus{}, Sections: []SectionReviewState{}, Findings: []FindingHistory{}, Limits: reviewLimits}
	current := map[string]document.SectionContent{}
	for _, c := range d.SectionContents() {
		current[c.Anchor] = c
	}
	sections := map[string]*SectionReviewState{}
	section := func(anchor string) *SectionReviewState {
		if sections[anchor] == nil {
			sections[anchor] = &SectionReviewState{Anchor: anchor, State: ReviewNotReviewed, Roles: []RoleReviewState{}, Reviews: []string{}}
		}
		return sections[anchor]
	}
	histories := map[string]*FindingHistory{}
	order := []string{}
	for _, r := range rows {
		recorded := map[string]string{}
		for _, a := range r.Assets {
			recorded[a.Path] = a.SHA256
		}
		status := ReviewStatus{ID: r.ID, Revision: r.Revision, Role: r.Role, Method: r.Method, Evidence: r.Evidence, Sections: []ReviewSectionStatus{}, Findings: []ReviewFindingStatus{}}
		for _, s := range r.Sections {
			st := sectionState(s, current, recorded, inputs)
			status.Sections = append(status.Sections, st)
			sec := section(s.Anchor)
			sec.Reviews = append(sec.Reviews, r.ID)
			replaced := false
			for i := range sec.Roles {
				if sec.Roles[i].Role == r.Role {
					sec.Roles[i] = RoleReviewState{r.Role, st.State, r.ID}
					replaced = true
				}
			}
			if !replaced {
				sec.Roles = append(sec.Roles, RoleReviewState{r.Role, st.State, r.ID})
			}
		}
		for _, f := range r.Findings {
			cur := findingStatus[f.ID]
			if cur == "" {
				cur = ReviewMissing
			}
			status.Findings = append(status.Findings, ReviewFindingStatus{f.ID, f.Observed, cur})
			h := histories[f.ID]
			if h == nil {
				h = &FindingHistory{ID: f.ID, Current: cur, Observations: []FindingObservation{}}
				histories[f.ID] = h
				order = append(order, f.ID)
			}
			h.Observations = append(h.Observations, FindingObservation{r.ID, f.Observed})
		}
		report.Reviews = append(report.Reviews, status)
	}
	for _, id := range order {
		h := histories[id]
		closed, open := false, 0
		for _, o := range h.Observations {
			if o.Observed == "open" {
				open++
				h.Reopened = h.Reopened || closed
			} else {
				closed = true
			}
		}
		last := h.Observations[len(h.Observations)-1].Observed
		h.Reopened = h.Reopened || (last != "open" && h.Current == "open")
		h.CarriedForward = open >= 2
		report.Findings = append(report.Findings, *h)
	}
	for _, a := range requested {
		section(a)
	}
	for _, s := range sections {
		for i, r := range s.Roles {
			if i == 0 || stateRank[r.State] < stateRank[s.State] {
				s.State = r.State
			}
		}
		if _, ok := current[s.Anchor]; !ok && s.State == ReviewNotReviewed {
			s.State = ReviewMissing
		}
		report.Sections = append(report.Sections, *s)
	}
	sort.Slice(report.Sections, func(i, j int) bool { return report.Sections[i].Anchor < report.Sections[j].Anchor })
	return report
}

func sectionState(s ReviewSection, current map[string]document.SectionContent, recorded map[string]string, inputs SectionInputs) ReviewSectionStatus {
	st := ReviewSectionStatus{Anchor: s.Anchor}
	c, ok := current[s.Anchor]
	switch {
	case !ok:
		st.State, st.Reason = ReviewMissing, "section no longer exists"
		return st
	case s.Version != c.Version:
		st.State, st.Reason = ReviewUnknown, "recorded with a different fingerprint version"
		return st
	case s.SHA256 != c.Digest:
		st.State, st.Reason = ReviewStale, "section content changed"
		return st
	}
	st.State = ReviewFresh
	for _, u := range inputs.Unresolved {
		if u.Anchor == s.Anchor {
			st.State, st.Reason = ReviewUnknown, "dependency cannot be resolved: "+u.File+" ("+u.Reason+")"
		}
	}
	for _, dep := range inputs.Dependencies[s.Anchor] {
		want, has := recorded[dep.Path]
		got, readable := "", false
		if inputs.Digest != nil {
			got, readable = inputs.Digest(dep.Path)
		}
		switch {
		case !has:
			st.State, st.Reason = ReviewUnknown, "dependency digest not recorded: "+dep.Path
		case !readable:
			st.State, st.Reason = ReviewUnknown, "dependency not readable now: "+dep.Path
		case got != want:
			st.State, st.Reason = ReviewStale, "dependency changed: "+dep.Path
			return st
		}
	}
	return st
}
