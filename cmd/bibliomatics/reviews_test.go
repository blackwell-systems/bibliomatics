package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const reviewSnapshot = `{"schema_version":1,"format":"asciidoc","entry":"book/book.adoc","parser":{"name":"fixture","version":"1"},"includes":["book/example/main.go"],"inline":[],"nodes":[
 {"kind":"document","path":"book/book.adoc","line":1},
 {"kind":"section","id":"sec-alpha","title":"Alpha","path":"book/book.adoc","line":3,"parent":0,"attributes":{"level":1,"title_source":"Alpha"}},
 {"kind":"paragraph","path":"book/book.adoc","line":5,"parent":1,"attributes":{"prose_source":"PROSE"}},
 {"kind":"section","id":"sec-beta","title":"Beta","path":"book/book.adoc","line":9,"parent":0,"attributes":{"level":1,"title_source":"Beta"}},
 {"kind":"image","path":"book/book.adoc","line":11,"parent":3,"attributes":{"target":"beta.svg","imagesdir":"figures","alt":"Beta figure"}}],
 "anchors":["sec-alpha","sec-beta"]}`

func TestReviewsFingerprintAndStatus(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	before := write("before.json", strings.Replace(reviewSnapshot, "PROSE", "Alpha text.", 1))
	after := write("after.json", strings.Replace(reviewSnapshot, "PROSE", "Alpha text, revised.", 1))
	write("book/figures/beta.svg", "<svg/>")
	run1 := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := run(args, &out, &errs)
		return code, out.String(), errs.String()
	}
	// Without --root the figure cannot be hashed, so fingerprint fails loudly.
	if code, _, errs := run1("reviews", "fingerprint", "--document", before, "--sections", "sec-alpha,sec-beta"); code != 1 || !strings.Contains(errs, "book/figures/beta.svg, not hashed") {
		t.Fatal(code, errs)
	}
	if code, _, _ := run1("reviews", "fingerprint", "--document", before, "--sections", "sec-alpha,fig-1"); code != 1 {
		t.Fatal("accepted a non-section anchor")
	}
	code, out, errs := run1("reviews", "fingerprint", "--document", before, "--sections", "sec-alpha,sec-beta", "--root", root)
	if code != 0 {
		t.Fatal(code, errs)
	}
	var fp struct {
		Sections []map[string]string `json:"sections"`
		Assets   []map[string]string `json:"assets"`
	}
	if err := json.Unmarshal([]byte(out), &fp); err != nil || len(fp.Sections) != 2 || len(fp.Assets) != 1 || fp.Assets[0]["path"] != "book/figures/beta.svg" {
		t.Fatal(out, err)
	}
	record, _ := json.Marshal([]map[string]any{{"id": "r1", "revision": "abcdef0", "role": "technical", "method": "human", "evidence": "https://example.com/r1", "sections": fp.Sections, "assets": fp.Assets, "findings": []map[string]string{{"id": "f1", "observed": "open"}}}})
	reviews := write("reviews.json", string(record))
	findings := write("findings.json", `[{"id":"f1","section":"sec-alpha","description":"d","severity":"should-fix","status":"resolved","resolution":"r"}]`)
	states := func(doc string) string {
		t.Helper()
		code, out, errs := run1("reviews", "status", "--document", doc, "--reviews", reviews, "--findings", findings, "--root", root, "--sections", "sec-alpha,sec-beta")
		if code != 0 {
			t.Fatal(code, errs)
		}
		var r struct {
			Sections []struct{ Anchor, State string } `json:"sections"`
		}
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		s := []string{}
		for _, x := range r.Sections {
			s = append(s, x.Anchor+"="+x.State)
		}
		return strings.Join(s, ",")
	}
	if got := states(before); got != "sec-alpha=fresh,sec-beta=fresh" {
		t.Fatal(got)
	}
	if got := states(after); got != "sec-alpha=stale,sec-beta=fresh" {
		t.Fatal(got)
	}
	write("book/figures/beta.svg", "<svg>changed</svg>")
	if got := states(before); got != "sec-alpha=fresh,sec-beta=stale" {
		t.Fatal(got)
	}
	// A reviewed section that is renamed away reports missing; status still succeeds.
	renamed := write("renamed.json", strings.Replace(strings.Replace(reviewSnapshot, "PROSE", "Alpha text.", 1), `"sec-alpha"`, `"sec-first"`, 2))
	if code, out, errs := run1("reviews", "status", "--document", renamed, "--reviews", reviews, "--findings", findings, "--root", root); code != 0 || !strings.Contains(out, `"state": "missing"`) {
		t.Fatal(code, errs, out)
	}
	if _, _, errs := run1("reviews", "fingerprint", "--document", before, "--sections", "sec-alpha", "--root", root); errs != "" {
		t.Fatal(errs)
	}
	titled := write("titled.json", strings.Replace(strings.Replace(reviewSnapshot, "PROSE", "x", 1), `"sec-alpha"`, `"_alpha"`, 2))
	if code, _, errs := run1("reviews", "fingerprint", "--document", titled, "--sections", "_alpha"); code != 0 || !strings.Contains(errs, "title-derived ID") {
		t.Fatal(code, errs)
	}
	// An included example and its registry entry become dependencies.
	write("book/example/main.go", "package main")
	write("book/example/stdout.txt", "ok")
	write("examples.json", `[{"id":"demo","sources":["book/example/main.go"],"stdout":"book/example/stdout.txt","language":"go","action":"run","args":["book/example/main.go"]}]`)
	write("bookcheck.json", `{"profile":"compatibility-v1","entries":["book/book.adoc"],"examples":"examples.json","derived_assets":[{"pattern":"book/figures/{name}.svg","inputs":["book/figures/{name}.svg"]}]}`)
	withInclude := write("include.json", strings.Replace(strings.Replace(reviewSnapshot, "PROSE", "Alpha text.", 1), `"inline":[]`, `"inline":[],"include_events":[{"path":"book/example/main.go","from_path":"book/book.adoc","from_line":6,"state":"present","selection":{}}]`, 1))
	code, out, errs = run1("reviews", "dependencies", "--document", withInclude, "--root", root, "--config", "bookcheck.json")
	if code != 0 || !strings.Contains(out, `"path": "book/example/stdout.txt"`) || !strings.Contains(out, `"path": "book/figures/beta.svg"`) || !strings.Contains(out, `"unresolved": []`) {
		t.Fatal(code, errs, out)
	}
	if code, _, _ := run1("reviews", "dependencies", "--document", withInclude, "--config", "bookcheck.json"); code != 2 {
		t.Fatal("--config without --root accepted")
	}
	// Status refuses an invalid registry; a review citing findings needs them.
	if code, _, errs := run1("reviews", "status", "--document", before, "--reviews", reviews); code != 1 || !strings.Contains(errs, "need the findings registry") {
		t.Fatal(code, errs)
	}
	// document --reviews applies the same rules.
	if code, _, errs := run1("document", "--input", before, "--findings", findings, "--reviews", reviews); code != 0 {
		t.Fatal(code, errs)
	}
	if code, _, errs := run1("document", "--input", before, "--reviews", reviews); code != 1 || !strings.Contains(errs, "r1: finding references need the findings registry: f1") {
		t.Fatal(code, errs)
	}
	for _, args := range [][]string{{"reviews"}, {"reviews", "approve"}, {"reviews", "status", "--document", before}, {"reviews", "fingerprint", "--document", before}} {
		if code, _, _ := run1(args...); code != 2 {
			t.Fatalf("%v: %d", args, code)
		}
	}
}
