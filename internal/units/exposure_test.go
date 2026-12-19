package units

import (
	"fmt"
	"html"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// exposureLinksPerAnchor is the former implementation (one regular
// expression per anchor), kept as the reference the one-pass version must
// reproduce.
func exposureLinksPerAnchor(text string, anchors map[string]bool) (string, error) {
	var names []string
	for a := range anchors {
		names = append(names, a)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, anchor := range names {
		re := regexp.MustCompile(`<[a-zA-Z][a-zA-Z0-9]*\b[^>]*\sid="` + regexp.QuoteMeta(anchor) + `"[^>]*>`)
		if !re.MatchString(text) {
			return "", fmt.Errorf("anchor %s not found", anchor)
		}
		b.WriteString(`<a class="tbk-unit-target" href="#` + html.EscapeString(anchor) + `" aria-hidden="true" tabindex="-1"></a>`)
	}
	return b.String(), nil
}

// syntheticUnit is a unit-like HTML text with n anchors among decoys: ids on
// various elements, data-id and ID attributes, single-quoted ids, an id
// pattern inside another attribute's value and in plain text, and a stray
// "<" before a tag.
func syntheticUnit(r *rand.Rand, n int) (string, []string) {
	var b strings.Builder
	var ids []string
	b.WriteString("<!DOCTYPE html><html><head><title>U</title></head><body>\n")
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("_s%d_%c-x.%d", i, 'a'+rune(r.Intn(26)), r.Intn(1000))
		ids = append(ids, id)
		switch r.Intn(8) {
		case 0:
			fmt.Fprintf(&b, "<div class=\"sect2\"><h3 id=\"%s\">H %d</h3></div>\n", id, i)
		case 1:
			fmt.Fprintf(&b, "<p>Text <span id=\"%s\" class=\"tbk-index-anchor\"></span>more</p>\n", id)
		case 2:
			fmt.Fprintf(&b, "<a\n id=\"%s\" href=\"#x\">link</a>\n", id)
		case 3:
			fmt.Fprintf(&b, "<p data-id=\"%s\">decoy</p>\n", id) // not an id
		case 4:
			fmt.Fprintf(&b, "<p ID=\"%s\">decoy</p>\n", id) // upper-case name
		case 5:
			fmt.Fprintf(&b, "<p id='%s'>decoy</p>\n", id) // single quotes
		case 6:
			fmt.Fprintf(&b, "<img title=\" id=&quot;%s&quot;\" alt=\"\"> id=\"%s\" in text\n", id, id)
		case 7:
			fmt.Fprintf(&b, "<p>a < b <em id=\"%s\" lang=\"en\">c</em></p>\n", id)
		}
	}
	b.WriteString("</body></html>\n")
	return b.String(), ids
}

// The one-pass exposureLinks gives the per-anchor version's output and error
// for every anchor set, over many synthetic units.
func TestExposureLinksMatchesPerAnchorVersion(t *testing.T) {
	r := rand.New(rand.NewSource(51))
	for round := 0; round < 200; round++ {
		text, ids := syntheticUnit(r, 1+r.Intn(60))
		anchors := map[string]bool{}
		for _, id := range ids {
			if r.Intn(2) == 0 {
				anchors[id] = true
			}
		}
		if r.Intn(4) == 0 {
			anchors["missing-"+fmt.Sprint(round)] = true
		}
		want, wantErr := exposureLinksPerAnchor(text, anchors)
		got, gotErr := exposureLinks(text, anchors)
		if got != want || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("round %d: got %q, %v; want %q, %v", round, got, gotErr, want, wantErr)
		}
	}
	if got, err := exposureLinks("<p>x</p>", nil); got != "" || err != nil {
		t.Fatalf("no anchors: %q %v", got, err)
	}
}

func BenchmarkExposureLinks(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	text, ids := syntheticUnit(r, 4000)
	anchors := map[string]bool{} // up to 1,000 anchors that are present
	for _, id := range ids {
		if len(anchors) < 1000 && strings.Contains(text, `<h3 id="`+id+`"`) {
			anchors[id] = true
		}
	}
	if _, err := exposureLinksPerAnchor(text, anchors); err != nil {
		b.Fatal(err)
	}
	b.Run("one-pass", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = exposureLinks(text, anchors)
		}
	})
	b.Run("per-anchor", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = exposureLinksPerAnchor(text, anchors)
		}
	})
}
