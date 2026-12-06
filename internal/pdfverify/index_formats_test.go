package pdfverify

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestConfiguredIndexRows(t *testing.T) {
	e := IndexEntry{Term: "Widgets", Separator: ":", ReferenceLabel: "p.", AllowWrapped: true}
	for _, text := range []string{
		"Widgets: p. 5, p. 6\nOther: p. 3",
		"Widgets: p. 5,\n  p. 6\nOther: p. 3",
		"Widgets: p. 5, p.\n  6",
		"Widgets: p. 5\n  , p. 6",
	} {
		got, err := parseConfiguredRow(text, e)
		if err != nil || !slices.Equal(got, []int{5, 6}) {
			t.Fatalf("%q: %v %v", text, got, err)
		}
	}
	for _, text := range []string{
		"Widgets: p. 5,\n\np. 6",
		"Widgets: p. 5,\nOther: p. 6",
		"Widgets: p. 5, 6",
		"Widgets: p. 0",
		"Widgets: p. 5\nWidgets: p. 6",
		"Widgets: p. 5, p. 6-9",
		"Widgetsmith: p. 5, p. 6",
	} {
		if _, err := parseConfiguredRow(text, e); err == nil {
			t.Fatalf("accepted %q", text)
		}
	}
	e.AllowWrapped = false
	if _, err := parseConfiguredRow("Widgets: p. 5,\np. 6", e); err == nil {
		t.Fatal("accepted wrap without opt-in")
	}
}

func TestSourceAnchorResolution(t *testing.T) {
	const prefix = "viv-id-http:003a:002f:002flocalhost:003a13000:002f_preview-987:002ehtml:0023"
	p := PrintIndex{FirstNumberedPage: 1, FirstLabel: 1, DestinationMode: "source-anchor"}
	e := IndexEntry{Destinations: []string{"widgets-intro", "widgets-cost"}}
	dests := map[string]int{prefix + "widgets-intro": 2, prefix + "widgets-cost": 3, "other-widgets-intro": 1}
	want, names, err := resolveLabels(p, e, dests, destinationLookup(p, dests))
	if err != nil || !slices.Equal(want, []int{2, 3}) || !slices.Equal(names, []string{prefix + "widgets-intro", prefix + "widgets-cost"}) {
		t.Fatal(want, names, err)
	}
	dests["widgets-intro"] = 2
	if _, _, err := resolveLabels(p, e, dests, destinationLookup(p, dests)); err == nil {
		t.Fatal("ambiguous same-page destinations accepted")
	}
	delete(dests, "widgets-intro")
	delete(dests, prefix+"widgets-intro")
	if _, _, err := resolveLabels(p, e, dests, destinationLookup(p, dests)); err == nil {
		t.Fatal("suffix match accepted")
	}
}

func TestIndexReportPolicies(t *testing.T) {
	p := &PrintIndex{FirstNumberedPage: 1, FirstLabel: 1, RequireAscending: true, DestinationMode: "source-anchor",
		Entries: []IndexEntry{{Page: 3, Term: "Widgets", Destinations: []string{"a", "b"}}}}
	r := Report{SchemaVersion: 1, PDFSHA256: strings.Repeat("0", 64),
		Expectations: Manifest{SchemaVersion: 1, PrintIndex: p},
		Pages: 3, Destinations: map[string]int{"a": 1, "b": 2}, WordsPerPage: []int{1, 1, 1}, Findings: []Finding{}, Passed: true,
		Index: []IndexResult{{Page: 3, Term: "Widgets", Expected: []int{1, 2}, Actual: []int{1, 2}, ResolvedDestinations: []string{"a", "b"}, Passed: true}}}
	check := func(ok bool) {
		t.Helper()
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		_, err = DecodeReport(data)
		if (err == nil) != ok {
			t.Fatalf("expected accepted=%v, got %v", ok, err)
		}
	}
	check(true)
	r.Index[0].ResolvedDestinations = []string{"a", "a"}
	check(false)
	r.Index[0].ResolvedDestinations = []string{"a", "b"}
	r.Destinations["a"], r.Destinations["b"] = 2, 1
	r.Index[0].Expected, r.Index[0].Actual = []int{2, 1}, []int{2, 1}
	check(false)
	p.RequireAscending = false
	check(true)
}
