package claimsedit

import (
	"encoding/json"
	"strings"
	"testing"
)

// A registry with formatting a struct round trip would destroy: unknown
// fields, HTML-sensitive characters, non-ASCII text, a compact row, tabs,
// an escaped value and a trailing newline.
const registry = `[
  {
    "id": "alpha",
    "section": "sec-alpha",
    "claim": "Q&A <b> café",
    "evidence": "https://example.com/a?x=1&y=2",
    "status": "pending",
    "reviewer_note": {"kept": [1, 2]}
  },
  {"id":"beta","section":"sec-beta","claim":"b","evidence":"e","status":"pending"},
	{
		"status": "verified",
		"id": "gamma",
		"section": "sec-gamma",
		"claim": "été",
		"evidence": "https:\/\/example.com\/\u0067",
		"verified_against": "go1.27@abc"
	},
  {
    "id": "delta",
    "section": "sec-delta",
    "claim": "d",
    "evidence": "e",
    "verified_against": "old",
    "status": "verified"
  }
]
`

func outside(t *testing.T, before, after string, changes []Change) {
	t.Helper()
	// Every byte outside the edited rows must be unchanged.
	b, a := before, after
	for _, c := range changes {
		i := strings.Index(b, c.Before)
		j := strings.Index(a, c.After)
		if i < 0 || j < 0 || b[:i] != a[:j] {
			t.Fatalf("bytes before row %s changed", c.ID)
		}
		b, a = b[i+len(c.Before):], a[j+len(c.After):]
	}
	if b != a {
		t.Fatalf("bytes after the last edited row changed:\n%q\n%q", b, a)
	}
}

func TestPromoteInsertsVerifiedAgainstInPlace(t *testing.T) {
	out, changes, err := Apply([]byte(registry), Request{Op: Promote, IDs: []string{"alpha", "beta"}, VerifiedAgainst: "Go 1.27.4 <docs> & review @abc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatal(changes)
	}
	wantAlpha := `{
    "id": "alpha",
    "section": "sec-alpha",
    "claim": "Q&A <b> café",
    "evidence": "https://example.com/a?x=1&y=2",
    "status": "verified",
    "verified_against": "Go 1.27.4 <docs> & review @abc",
    "reviewer_note": {"kept": [1, 2]}
  }`
	if changes[0].After != wantAlpha {
		t.Fatalf("alpha:\n%s", changes[0].After)
	}
	if want := `{"id":"beta","section":"sec-beta","claim":"b","evidence":"e","status":"verified","verified_against":"Go 1.27.4 <docs> & review @abc"}`; changes[1].After != want {
		t.Fatalf("beta:\n%s", changes[1].After)
	}
	outside(t, registry, string(out), changes)
	if !strings.HasSuffix(string(out), "]\n") {
		t.Fatal("trailing newline lost")
	}
	var rows []map[string]any
	if err := json.Unmarshal(out, &rows); err != nil || rows[0]["reviewer_note"] == nil {
		t.Fatal("unknown field lost", err)
	}
}

func TestReopenRemovesVerifiedAgainst(t *testing.T) {
	out, changes, err := Apply([]byte(registry), Request{Op: Reopen, IDs: []string{"delta", "gamma"}})
	if err != nil {
		t.Fatal(err)
	}
	wantGamma := "{\n\t\t\"status\": \"pending\",\n\t\t\"id\": \"gamma\",\n\t\t\"section\": \"sec-gamma\",\n\t\t\"claim\": \"été\",\n\t\t\"evidence\": \"https:\\/\\/example.com\\/\\u0067\"\n\t}"
	wantDelta := "{\n    \"id\": \"delta\",\n    \"section\": \"sec-delta\",\n    \"claim\": \"d\",\n    \"evidence\": \"e\",\n    \"status\": \"pending\"\n  }"
	if changes[0].ID != "delta" || changes[0].After != wantDelta || changes[1].After != wantGamma {
		t.Fatalf("%q\n%q", changes[0].After, changes[1].After)
	}
	// Changes are reported in request order but located in file order.
	ordered := []Change{changes[1], changes[0]}
	outside(t, registry, string(out), ordered)
}

func TestPromoteReplacesExistingVerifiedAgainstOnPendingRow(t *testing.T) {
	in := `[{"id":"a","section":"s","claim":"c","evidence":"e","status":"pending","verified_against":"stale"}]`
	out, _, err := Apply([]byte(in), Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "new"})
	if err != nil || string(out) != `[{"id":"a","section":"s","claim":"c","evidence":"e","status":"verified","verified_against":"new"}]` {
		t.Fatalf("%s %v", out, err)
	}
}

func TestRefusals(t *testing.T) {
	duplicate := `[{"id":"a","section":"s","claim":"c","evidence":"e","status":"pending"},{"id":"a","section":"s","claim":"c","evidence":"e","status":"pending"}]`
	incomplete := `[{"id":"a","section":"s","status":"pending"}]`
	repeatedKey := `[{"id":"a","section":"s","claim":"c","evidence":"e","status":"pending","status":"pending"}]`
	cases := []struct {
		name, in string
		req      Request
		want     string
	}{
		{"unknown ID", registry, Request{Op: Promote, IDs: []string{"alpha", "nope"}, VerifiedAgainst: "v"}, "unknown claim ID nope"},
		{"already verified", registry, Request{Op: Promote, IDs: []string{"gamma"}, VerifiedAgainst: "v"}, "only pending claims can be promoted"},
		{"missing verified_against", registry, Request{Op: Promote, IDs: []string{"alpha"}}, "non-empty verified_against"},
		{"blank verified_against", registry, Request{Op: Promote, IDs: []string{"alpha"}, VerifiedAgainst: "  "}, "non-empty verified_against"},
		{"reopen pending", registry, Request{Op: Reopen, IDs: []string{"alpha"}}, "only verified claims can be reopened"},
		{"reopen with value", registry, Request{Op: Reopen, IDs: []string{"gamma"}, VerifiedAgainst: "v"}, "reopen takes no"},
		{"repeated request ID", registry, Request{Op: Promote, IDs: []string{"alpha", "alpha"}, VerifiedAgainst: "v"}, "repeated claim ID"},
		{"no IDs", registry, Request{Op: Promote, VerifiedAgainst: "v"}, "at least one"},
		{"duplicate registry ID", duplicate, Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v"}, "more than once"},
		{"result fails check rules", incomplete, Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v"}, "claim, evidence and status required"},
		{"repeated key", repeatedKey, Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v"}, "repeated \"status\""},
		{"not an array", `{"id":"a"}`, Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v"}, "row array"},
		{"invalid JSON", `[{"id":"a",]`, Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v"}, "not valid JSON"},
		{"unknown op", registry, Request{Op: "approve", IDs: []string{"alpha"}}, "unknown transition"},
	}
	for _, c := range cases {
		out, changes, err := Apply([]byte(c.in), c.req)
		if err == nil || !strings.Contains(err.Error(), c.want) || out != nil || changes != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
}

// Bindings are recorded with promote or bind, refused on pending claims or
// existing bindings unless rebinding, and removed by reopen (#15).
func TestBindings(t *testing.T) {
	in := "[\n  {\n    \"id\": \"a\",\n    \"section\": \"s\",\n    \"claim\": \"c\",\n    \"evidence\": \"e\",\n    \"status\": \"pending\"\n  }\n]\n"
	hex := strings.Repeat("a", 64)
	binding := json.RawMessage(`{"version":"claim-binding-v1","revision":"abcdef0","section":"` + hex + `","dependencies":"` + hex + `"}`)
	out, _, err := Apply([]byte(in), Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v1", Bindings: map[string]json.RawMessage{"a": binding}})
	want := "[\n  {\n    \"id\": \"a\",\n    \"section\": \"s\",\n    \"claim\": \"c\",\n    \"evidence\": \"e\",\n    \"status\": \"verified\",\n    \"verified_against\": \"v1\",\n    \"verified_binding\": " + string(binding) + "\n  }\n]\n"
	if err != nil || string(out) != want {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, _, err := Apply(out, Request{Op: Bind, IDs: []string{"a"}, Bindings: map[string]json.RawMessage{"a": binding}}); err == nil || !strings.Contains(err.Error(), "already bound") {
		t.Fatal(err)
	}
	other := json.RawMessage(strings.Replace(string(binding), "abcdef0", "1234567", 1))
	rebound, _, err := Apply(out, Request{Op: Bind, IDs: []string{"a"}, Bindings: map[string]json.RawMessage{"a": other}, Rebind: true})
	if err != nil || !strings.Contains(string(rebound), "1234567") || strings.Count(string(rebound), "verified_binding") != 1 {
		t.Fatalf("%v %s", err, rebound)
	}
	reopened, _, err := Apply(rebound, Request{Op: Reopen, IDs: []string{"a"}})
	if err != nil || string(reopened) != in {
		t.Fatalf("reopen did not restore the original bytes: %v\n%s", err, reopened)
	}
	if _, _, err := Apply([]byte(in), Request{Op: Bind, IDs: []string{"a"}, Bindings: map[string]json.RawMessage{"a": binding}}); err == nil || !strings.Contains(err.Error(), "only verified claims can be bound") {
		t.Fatal(err)
	}
	// Promoting again without a binding drops a stale one.
	reverified, _, _ := Apply(reopened, Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v2"})
	if strings.Contains(string(reverified), "verified_binding") {
		t.Fatal(string(reverified))
	}
	if _, _, err := Apply([]byte(in), Request{Op: Promote, IDs: []string{"a"}, VerifiedAgainst: "v", Bindings: map[string]json.RawMessage{"a": json.RawMessage(`"x"`)}}); err == nil {
		t.Fatal("accepted a non-object binding")
	}
}
