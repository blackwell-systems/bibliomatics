package validation

import (
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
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
