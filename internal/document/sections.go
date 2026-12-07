package document

// Attribution states for resolving an anchor to its nearest enclosing section.
const (
	AnchorResolved       = "resolved"
	AnchorOutsideSection = "outside-section"
	AnchorAmbiguous      = "ambiguous"
	AnchorUnlocated      = "unlocated"
	AnchorMissing        = "missing"
)

// SectionIndex resolves anchors and nodes to their nearest enclosing section
// in one snapshot. It is built once and answers in constant time.
type SectionIndex struct {
	sections []int
	owners   map[string][]int
	actual   map[string]bool
}

// NewSectionIndex indexes node anchors and inline anchor owners.
func (d Document) NewSectionIndex() SectionIndex {
	x := SectionIndex{sections: enclosingSections(d), owners: map[string][]int{}, actual: map[string]bool{}}
	for _, a := range d.Anchors() {
		x.actual[a] = true
	}
	for i, n := range d.Nodes {
		if n.ID != "" {
			x.owners[n.ID] = append(x.owners[n.ID], i)
		}
	}
	for _, e := range d.Inline {
		if (e.Kind == "ref" || e.Kind == "bibref") && e.ID != "" {
			seen := false
			for _, o := range x.owners[e.ID] {
				seen = seen || o == e.Owner
			}
			if !seen {
				x.owners[e.ID] = append(x.owners[e.ID], e.Owner)
			}
		}
	}
	return x
}

// SectionOfNode returns the nearest enclosing section node of node, itself
// for a section, or -1 when it lies outside every section.
func (x SectionIndex) SectionOfNode(node int) int {
	if node < 0 || node >= len(x.sections) {
		return -1
	}
	return x.sections[node]
}

// SectionOfAnchor resolves an anchor to its nearest enclosing section node.
// Missing, ambiguous, catalog-only and outside-section anchors are reported
// by state with section -1; nothing is guessed.
func (x SectionIndex) SectionOfAnchor(anchor string) (int, string) {
	if anchor == "" || !x.actual[anchor] {
		return -1, AnchorMissing
	}
	owners := x.owners[anchor]
	switch {
	case len(owners) == 0:
		return -1, AnchorUnlocated
	case len(owners) > 1:
		return -1, AnchorAmbiguous
	}
	if s := x.SectionOfNode(owners[0]); s >= 0 {
		return s, AnchorResolved
	}
	return -1, AnchorOutsideSection
}
