package validation

import (
	"slices"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
)

func TestParsedDocument(t *testing.T) {
	c := fixture(t)
	write(t, c, "artwork/figure.svg", "synthetic")
	data := []byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":["next.adoc","code/demo.go"],"anchors":["base","inline"],"inline":[{"kind":"xref","owner":1,"attributes":{"refid":"inline"}},{"kind":"image","owner":1,"target":"figure.svg","attributes":{"alt":"Figure","imagesdir":"artwork"}}],"nodes":[{"kind":"section","id":"base","attributes":{"booktool-defines":"base"}},{"kind":"paragraph","attributes":{"prose_source":"seamless — prose"}},{"kind":"listing","attributes":{"source":"package main"}}]}`)
	d, err := document.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	c.consumeDocument(d)
	if c.IDs["inline"] == "" || !c.Dependencies["book.adoc"]["artwork/figure.svg"] || !c.exampleSources["code/demo.go"] {
		t.Fatal(c.IDs, c.Dependencies, c.exampleSources)
	}
	if !strings.Contains(messages(c), "em dash") || !strings.Contains(messages(c), "forbidden prose term") {
		t.Fatal(messages(c))
	}
	a, err := c.Affected([]string{"artwork/figure.svg"})
	if err != nil || !slices.Equal(a, []string{"book.adoc"}) {
		t.Fatal(a, err)
	}
	if len(c.uses) != 1 || c.uses[0].key != "base" {
		t.Fatal(c.uses)
	}
}

func TestParsedRejectsLegacyMarkersAndMissingAssets(t *testing.T) {
	c := fixture(t)
	write(t, c, "book.adoc", "// defines: old\n")
	d, err := document.Decode([]byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":[],"anchors":[],"inline":[],"nodes":[{"kind":"image","attributes":{"target":"missing.svg","alt":"Diagram"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	c.consumeDocument(d)
	for _, want := range []string{"use booktool-defines", "missing local dependency"} {
		if !strings.Contains(messages(c), want) {
			t.Fatal(messages(c))
		}
	}
}
