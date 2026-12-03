package knowledge

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
)

func TestProvenanceAndMissingFacts(t *testing.T) {
	in := projectionFixture(t, false)
	var d document.Document
	if err := json.Unmarshal(in.Document.Bytes, &d); err != nil {
		t.Fatal(err)
	}
	d.Includes = []string{"chapter.adoc"}
	d.MissingOptional = []string{"optional.adoc"}
	d.IncludeEvents = []document.IncludeEvent{
		{Path: "chapter.adoc", FromPath: d.Entry, State: "present", Selection: map[string]any{}},
		{Path: "optional.adoc", FromPath: d.Entry, State: "missing_optional", Selection: map[string]any{}},
		{Path: "missing.adoc", FromPath: "chapter.adoc", State: "missing_required", Selection: map[string]any{}},
	}
	d.Nodes[1].Attributes["booktool-requires"] = "ghost,base,base"
	registry := map[string]concepts.Concept{
		"base":      {DefinedAt: "base", Requires: []string{}},
		"dependent": {DefinedAt: "missing-definition", Requires: []string{"base", "ghost"}},
	}
	c := concepts.Analyze(registry, map[string]string{"base": d.Entry, "dependent": d.Entry}, concepts.Events(d, 0), true)
	for _, finding := range d.Findings() {
		c.Findings = append(c.Findings, concepts.Finding{Where: d.Entry, Message: finding})
	}
	in.Document, in.Concepts = inputJSON(t, d), inputJSON(t, c)
	p, err := Project(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[Predicate]int{}
	for _, e := range p.Graph.data.Edges {
		counts[e.Predicate]++
		if e.Predicate == UsesConcept && len(e.References) != 2 {
			t.Fatal("repeated event evidence was discarded")
		}
		if e.Predicate == MissingRequiredInclude && e.References[0].Basis != "observed" {
			t.Fatal("missing include basis")
		}
	}
	for _, pred := range []Predicate{DeclaresMissingDefinition, DeclaresUnknownPrerequisite, UsesUnknownConcept, UsesConcept, PresentInclude, MissingOptionalInclude, MissingRequiredInclude} {
		if counts[pred] != 1 {
			t.Fatal(pred, counts)
		}
	}
	if !p.IncludeEvidenceAvailable || len(p.ConceptFindings) == 0 || len(p.UnprojectedDefinitionIDs) != 1 {
		t.Fatal("evidence boundary lost")
	}
}

func TestMissingIncludeEvidenceIsNotEmptyEvidence(t *testing.T) {
	p, err := Project(context.Background(), projectionFixture(t, false))
	if err != nil || p.IncludeEvidenceAvailable {
		t.Fatal("missing include evidence misclassified", err)
	}
}
