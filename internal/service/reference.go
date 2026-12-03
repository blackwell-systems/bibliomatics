package service

import (
	"context"
	"strings"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
)

// SectionReference resolves only exact, indexed block anchors. It never guesses
// a source range, opens a file or chooses among duplicate anchors.
type SectionReference struct {
	Anchor     string   `json:"anchor"`
	Resolution string   `json:"resolution"`
	Section    *Section `json:"section,omitempty"`
}

func (s *Inspection) ResolveSection(ctx context.Context, snapshot, anchor string) (DocumentResult[SectionReference], error) {
	if err := s.require(ReadSections); err != nil {
		return DocumentResult[SectionReference]{}, err
	}
	if snapshot == "" || anchor == "" || len(anchor) > 256 || strings.ContainsAny(anchor, "\r\n\x00") {
		return DocumentResult[SectionReference]{}, ErrInvalidPage
	}
	return documentQuery(ctx, s, ReadSections, snapshot, func(ctx context.Context, d document.Document, _ string) (SectionReference, error) {
		r := SectionReference{Anchor: anchor, Resolution: "missing"}
		match := -1
		for i, node := range d.Nodes {
			if err := ctx.Err(); err != nil {
				return SectionReference{}, err
			}
			if node.ID != anchor {
				continue
			}
			if match != -1 {
				r.Resolution = "ambiguous"
				return r, nil
			}
			match = i
		}
		if match == -1 {
			return r, nil
		}
		i := match
		for d.Nodes[i].Kind != "section" {
			if err := ctx.Err(); err != nil {
				return SectionReference{}, err
			}
			if d.Nodes[i].Parent == nil {
				r.Resolution = "outside-section"
				return r, nil
			}
			i = *d.Nodes[i].Parent
		}
		n := d.Nodes[i]
		if len(n.ID) > maxSectionField || len(n.Title) > maxSectionField || len(n.Path) > maxSectionField {
			return SectionReference{}, ErrResponseLimit
		}
		precision := "unknown"
		if n.Path != "" && n.Line != nil {
			precision = "block"
		}
		section := Section{NodeIndex: i, Anchor: n.ID, Title: n.Title, SourcePath: n.Path, SourceLine: n.Line, Precision: precision}
		for p := n.Parent; p != nil; p = d.Nodes[*p].Parent {
			if err := ctx.Err(); err != nil {
				return SectionReference{}, err
			}
			if d.Nodes[*p].Kind == "section" {
				if section.ParentSection == nil {
					parent := *p
					section.ParentSection = &parent
				}
				section.Depth++
			}
		}
		r.Resolution, r.Section = "resolved", &section
		return r, nil
	})
}
