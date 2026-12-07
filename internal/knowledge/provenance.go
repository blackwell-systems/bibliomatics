package knowledge

import (
	"context"
	"strconv"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// Each directive is a snapshot-local event, not a claim that a unique
// source range or a successfully consumed file exists. Selection and exact
// line evidence stay in the referenced parser report.
func projectIncludes(ctx context.Context, b *builder, input ReportInput, d document.Document) error {
	entry := ID{Kind: Entry, Key: d.Entry}
	for i, e := range d.IncludeEvents {
		if err := ctx.Err(); err != nil {
			return err
		}
		event := ID{Kind: IncludeDirective, Namespace: d.Entry, Key: strconv.Itoa(i)}
		r := reportRef("document.json", input, rowLocator("include_events", i), "record", "observed")
		if err := b.node(event, r); err != nil {
			return err
		}
		if err := b.edge(entry, event, HasIncludeDirective, r); err != nil {
			return err
		}
		if e.FromPath != "" {
			from := ID{Kind: File, Key: e.FromPath}
			if err := b.ensure(from, r); err != nil {
				return err
			}
			if err := b.edge(event, from, IncludeSourceFile, r); err != nil {
				return err
			}
		}
		target := ID{Kind: File, Key: e.Path}
		if err := b.ensure(target, r); err != nil {
			return err
		}
		var pred Predicate
		switch e.State {
		case "present":
			pred = PresentInclude
		case "missing_required":
			pred = MissingRequiredInclude
		case "missing_optional":
			pred = MissingOptionalInclude
		default:
			return ErrInvalid
		}
		if err := b.edge(event, target, pred, r); err != nil {
			return err
		}
	}
	return nil
}

// The concept analyzer has already been replayed exactly against the
// document. Its events describe explicit author metadata, not verified
// pedagogical correctness or inferred concept usage.
func projectConceptEvents(ctx context.Context, b *builder, input ReportInput, d document.Document, c concepts.Report, p *Projection) error {
	for i, e := range c.Events {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Truncated marker IDs were never declared; the analyzer reports them.
		if !label(e.ID) || strings.HasPrefix(e.Kind, "truncated-") {
			p.UnprojectedConceptEvents++
			continue
		}
		if e.Position < 0 || e.Position >= len(d.Nodes) {
			return ErrInvalid
		}
		block := ID{Kind: Block, Namespace: d.Entry, Key: strconv.Itoa(e.Position)}
		target := ID{Kind: Concept, Key: e.ID}
		r := reportRef("concepts.json", input, rowLocator("events", i), "block", "declared")
		_, known := b.nodes[target]
		var pred Predicate
		switch e.Kind {
		case "defines":
			pred = DefinesConcept
			if !known {
				pred = DefinesUnknownConcept
			}
		case "requires":
			pred = UsesConcept
			if !known {
				pred = UsesUnknownConcept
			}
		default:
			return ErrInvalid
		}
		if !known {
			target.Kind = UnresolvedConcept
			if err := b.ensure(target, r); err != nil {
				return err
			}
		}
		if err := b.edge(block, target, pred, r); err != nil {
			return err
		}
	}
	return nil
}
