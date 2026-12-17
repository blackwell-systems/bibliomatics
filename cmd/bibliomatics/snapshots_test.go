package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/policy"
)

// snapshotWorkspace is a book with one include, served by a fake Docker that
// logs every parser run and answers image inspection with a fixed ID.
type snapshotWorkspace struct {
	t     *testing.T
	dir   string
	runs  string
	cache string
}

func newSnapshotWorkspace(t *testing.T) *snapshotWorkspace {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake Docker uses a POSIX shell")
	}
	w := &snapshotWorkspace{t: t, dir: t.TempDir()}
	w.runs = filepath.Join(w.dir, "runs.log")
	w.cache = filepath.Join(t.TempDir(), "snapshots")
	w.put("bookcheck.json", `{"schema_version":1,"profile":"compatibility-v1","entries":["book.adoc"],"parser_image":"fixture:local"}`, 0600)
	w.put("book.adoc", "= Fixture\n\ninclude::part.adoc[]\n", 0600)
	w.put("part.adoc", "[#part]\n== Part\n", 0600)
	w.put("docker", `#!/bin/sh
if [ "$1" = image ]; then
  printf 'sha256:%064d\n' 7
  exit 0
fi
printf 'run\n' >> "`+w.runs+`"
printf '%s\n' '{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":["part.adoc"],"missing_optional_includes":[],"include_events":[{"path":"part.adoc","from_path":"book.adoc","from_line":3,"state":"present","selection":{}}],"anchors":["part"],"inline":[],"nodes":[{"kind":"document","path":"book.adoc","line":1,"attributes":{}},{"kind":"section","id":"part","title":"Part","path":"part.adoc","line":2,"parent":0,"attributes":{"level":1}}]}'
`, 0700)
	t.Setenv("PATH", w.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("BIBLIOMATICS_PARSER_TMPDIR", w.dir)
	return w
}

func (w *snapshotWorkspace) put(name, value string, mode os.FileMode) {
	w.t.Helper()
	p := filepath.Join(w.dir, name)
	if err := os.WriteFile(p, []byte(value), mode); err != nil {
		w.t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		w.t.Fatal(err)
	}
}

func (w *snapshotWorkspace) parserRuns() int {
	b, err := os.ReadFile(w.runs)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.Count(string(b), "run\n")
}

func (w *snapshotWorkspace) check(report string, extra ...string) (int, string, map[string]json.RawMessage) {
	w.t.Helper()
	var out, errs bytes.Buffer
	code := checkBook(append([]string{"--root", w.dir, "--report", report}, extra...), &out, &errs)
	raw, err := os.ReadFile(report)
	if err != nil {
		w.t.Fatalf("code=%d stderr=%s: %v", code, errs.String(), err)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		w.t.Fatal(err)
	}
	return code, errs.String(), fields
}

func withoutSnapshots(fields map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range fields {
		if k != "snapshots" {
			out[k] = v
		}
	}
	return out
}

func snapshotSources(t *testing.T, fields map[string]json.RawMessage) []string {
	t.Helper()
	var uses []struct {
		Source string `json:"source"`
		Stored bool   `json:"stored"`
	}
	if err := json.Unmarshal(fields["snapshots"], &uses); err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, u := range uses {
		out = append(out, u.Source)
	}
	return out
}

func TestCheckReusesSnapshotOnlyForUnchangedInputs(t *testing.T) {
	w := newSnapshotWorkspace(t)
	fresh := filepath.Join(w.dir, "fresh.json")
	code, _, plain := w.check(fresh)
	if code != 0 || w.parserRuns() != 1 {
		t.Fatalf("fresh check: code=%d runs=%d", code, w.parserRuns())
	}
	if _, ok := plain["snapshots"]; ok {
		t.Fatal("default report gained a snapshots field")
	}
	fill := []string{"--snapshot-cache", w.cache, "--snapshot-policy", "parse-on-miss"}
	reuse := []string{"--snapshot-cache", w.cache, "--snapshot-policy", "require"}
	code, stderr, first := w.check(filepath.Join(w.dir, "first.json"), fill...)
	if code != 0 || w.parserRuns() != 2 || !strings.Contains(stderr, "snapshot: book.adoc parsed") {
		t.Fatalf("fill: code=%d runs=%d stderr=%s", code, w.parserRuns(), stderr)
	}
	code, stderr, second := w.check(filepath.Join(w.dir, "second.json"), reuse...)
	if code != 0 || w.parserRuns() != 2 || !strings.Contains(stderr, "snapshot: book.adoc reused") {
		t.Fatalf("reuse: code=%d runs=%d stderr=%s", code, w.parserRuns(), stderr)
	}
	if got := snapshotSources(t, second); len(got) != 1 || got[0] != "reused" {
		t.Fatalf("recorded sources %v", got)
	}
	// Apart from the snapshot record, reuse reports exactly what a fresh parse does.
	for name, report := range map[string]map[string]json.RawMessage{"fill": first, "reuse": second} {
		a, _ := json.Marshal(withoutSnapshots(report))
		b, _ := json.Marshal(plain)
		if !bytes.Equal(a, b) {
			t.Fatalf("%s report differs from fresh parse:\n%s\n%s", name, a, b)
		}
	}
	// dependencies reuses the same record and prints the same result.
	var freshOut, reuseOut, errs bytes.Buffer
	if dependencies([]string{"--root", w.dir, "--entry", "book.adoc", "--manifest"}, &freshOut, &errs) != 0 ||
		dependencies(append([]string{"--root", w.dir, "--entry", "book.adoc", "--manifest"}, reuse...), &reuseOut, &errs) != 0 {
		t.Fatal(errs.String())
	}
	if freshOut.String() != reuseOut.String() || w.parserRuns() != 3 {
		t.Fatalf("dependencies: %q vs %q runs=%d", freshOut.String(), reuseOut.String(), w.parserRuns())
	}
	// An included-file edit invalidates the record: require refuses without
	// parsing and reports the manuscript as unavailable.
	w.put("part.adoc", "[#part]\n== Part, edited\n", 0600)
	code, stderr, refused := w.check(filepath.Join(w.dir, "refused.json"), reuse...)
	if code != 1 || w.parserRuns() != 3 || !strings.Contains(stderr, "input part.adoc changed") {
		t.Fatalf("stale reuse: code=%d runs=%d stderr=%s", code, w.parserRuns(), stderr)
	}
	var result policy.Report
	raw, _ := json.Marshal(withoutSnapshots(refused))
	if err := json.Unmarshal(raw, &result); err != nil || result.CheckScope == nil || !result.CheckScope.ManuscriptUnavailable {
		t.Fatalf("refusal not reported as unavailable: %s", raw)
	}
	if got := snapshotSources(t, refused); len(got) != 1 || got[0] != "unavailable" {
		t.Fatalf("recorded sources %v", got)
	}
	// parse-on-miss parses again, then the new record is reused.
	if code, _, _ = w.check(filepath.Join(w.dir, "refill.json"), fill...); code != 0 || w.parserRuns() != 4 {
		t.Fatalf("refill: code=%d runs=%d", code, w.parserRuns())
	}
	if code, _, _ = w.check(filepath.Join(w.dir, "again.json"), reuse...); code != 0 || w.parserRuns() != 4 {
		t.Fatalf("reuse after refill: code=%d runs=%d", code, w.parserRuns())
	}
	// A config attribute changes the parser arguments and so the record key.
	w.put("bookcheck.json", `{"schema_version":1,"profile":"compatibility-v1","entries":["book.adoc"],"parser_image":"fixture:local","attributes":{"edition":"print"}}`, 0600)
	if code, stderr, _ = w.check(filepath.Join(w.dir, "attrs.json"), reuse...); code != 1 || !strings.Contains(stderr, "no stored snapshot") {
		t.Fatalf("attribute change: code=%d stderr=%s", code, stderr)
	}
}

func TestSnapshotFlagsAreExplicit(t *testing.T) {
	w := newSnapshotWorkspace(t)
	for _, args := range [][]string{
		{"--snapshot-cache", w.cache},
		{"--snapshot-policy", "require"},
		{"--snapshot-cache", w.cache, "--snapshot-policy", "sometimes"},
		{"--snapshot-cache", w.cache, "--snapshot-policy", "parse-on-miss", "--release", "--report", filepath.Join(w.dir, "r.json")},
		{"--snapshot-cache", w.cache, "--snapshot-policy", "parse-on-miss"},
		// Baselines are approval artifacts and always parse fresh.
		{"--snapshot-cache", w.cache, "--snapshot-policy", "parse-on-miss", "--baseline", "baseline.json", "--report", filepath.Join(w.dir, "r.json")},
		{"--snapshot-cache", w.cache, "--snapshot-policy", "require", "--write-baseline", "baseline.json", "--report", filepath.Join(w.dir, "r.json")},
	} {
		var out, errs bytes.Buffer
		if code := checkBook(append([]string{"--root", w.dir}, args...), &out, &errs); code != 2 {
			t.Fatalf("%v: code=%d stderr=%s", args, code, errs.String())
		}
	}
	// A baseline named by the configuration is rejected the same way.
	w.put("bookcheck.json", `{"schema_version":1,"profile":"compatibility-v1","entries":["book.adoc"],"parser_image":"fixture:local","baseline":"baseline.json"}`, 0600)
	var cfgOut, cfgErrs bytes.Buffer
	if code := checkBook([]string{"--root", w.dir, "--report", filepath.Join(w.dir, "r.json"), "--snapshot-cache", w.cache, "--snapshot-policy", "parse-on-miss"}, &cfgOut, &cfgErrs); code != 2 || !strings.Contains(cfgErrs.String(), "configured baseline") {
		t.Fatalf("configured baseline: code=%d stderr=%s", code, cfgErrs.String())
	}
	if _, err := os.Stat(w.cache); !os.IsNotExist(err) {
		t.Fatalf("rejected arguments created the snapshot directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.dir, "baseline.json")); !os.IsNotExist(err) {
		t.Fatal("rejected arguments wrote a baseline")
	}
	var out, errs bytes.Buffer
	if code := parseBook([]string{"--root", w.dir, "--entry", "book.adoc", "--image", "fixture:local", "--snapshot-cache", w.cache}, &out, &errs); code != 2 {
		t.Fatalf("parse accepted a cache without a policy: %d", code)
	}
	if code := dependencies([]string{"--root", w.dir, "--entry", "book.adoc", "--snapshot-policy", "require"}, &out, &errs); code != 2 {
		t.Fatalf("dependencies accepted a policy without a cache: %d", code)
	}
	if w.parserRuns() != 0 {
		t.Fatal("rejected arguments still ran the parser")
	}
}

func TestParseStoresSnapshotForLaterCommands(t *testing.T) {
	w := newSnapshotWorkspace(t)
	var fresh, reused, errs bytes.Buffer
	base := []string{"--root", w.dir, "--entry", "book.adoc", "--image", "fixture:local"}
	if code := parseBook(base, &fresh, &errs); code != 0 {
		t.Fatal(errs.String())
	}
	if code := parseBook(append(base, "--snapshot-cache", w.cache, "--snapshot-policy", "parse-on-miss"), &reused, &errs); code != 0 {
		t.Fatal(errs.String())
	}
	reused.Reset()
	if code := parseBook(append(base, "--snapshot-cache", w.cache, "--snapshot-policy", "require"), &reused, &errs); code != 0 {
		t.Fatal(errs.String())
	}
	if fresh.String() != reused.String() || w.parserRuns() != 2 {
		t.Fatalf("parse output differs or parser reran (%d runs)", w.parserRuns())
	}
	var out bytes.Buffer
	errs.Reset()
	if code := checkBook([]string{"--root", w.dir, "--report", filepath.Join(w.dir, "r.json"), "--snapshot-cache", w.cache, "--snapshot-policy", "require"}, &out, &errs); code != 0 || w.parserRuns() != 2 {
		t.Fatalf("check after parse: code=%d runs=%d %s", code, w.parserRuns(), errs.String())
	}
}
