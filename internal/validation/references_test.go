package validation

import (
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

func TestReferenceTarget(t *testing.T) {
	for _, tc := range []struct {
		entry, ref, rendered, want, anchor string
	}{
		{"book.adoc", "guide/next#target", "guide/next.html", "guide/next.adoc", "target"},
		{"guide/next.adoc", "../book#hello", "../book.html", "book.adoc", "hello"},
		{"book.adoc", "next", "next.html", "next.adoc", ""},
		{"book.adoc", "../escape#x", "../escape.html", "", ""},
		{"book.adoc", "next.html#x", "next.html", "", ""},
		{"book.adoc", "next#x", "custom/next.html", "", ""},
	} {
		event := document.Inline{Attributes: map[string]any{"refid": tc.ref, "path": tc.rendered}}
		got, anchor, err := referenceTarget(tc.entry, event)
		if tc.want == "" {
			if err == nil {
				t.Fatalf("accepted %+v", tc)
			}
		} else if err != nil || got != tc.want || anchor != tc.anchor {
			t.Fatal(tc, got, anchor, err)
		}
	}
}

func TestPlannedReferenceReleaseGate(t *testing.T) {
	p, err := policy.New(policy.Config{Profile: "compatibility-v1"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := New(root, config.Config{}, p)
	d := document.Document{
		Entry: "book.adoc", PlannedDestinations: []string{"later"},
		Nodes:  []document.Node{{Kind: "paragraph", Path: "book.adoc"}},
		Inline: []document.Inline{{Kind: "xref", Owner: 0, Attributes: map[string]any{"refid": "later"}}},
	}
	c.recordPlannedReferences(d)
	if len(c.CheckPlannedReferences(false)) != 1 || len(c.Diagnostics) != 0 {
		t.Fatal("draft gate rejected a declared reference")
	}
	if len(c.CheckPlannedReferences(true)) != 1 {
		t.Fatal("release lost pending references")
	}
	r, err := policy.Evaluate(p, c.Diagnostics, nil)
	if err != nil || r.Blocking != 1 || r.Diagnostics[0].Rule != "cross-reference" {
		t.Fatal(r, err)
	}
}
