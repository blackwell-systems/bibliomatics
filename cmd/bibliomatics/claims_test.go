package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaimsPromoteAndReopen(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "claims.json")
	original := "[\n  {\n    \"id\": \"alpha-claim\",\n    \"section\": \"sec-alpha\",\n    \"claim\": \"Alpha text exists.\",\n    \"evidence\": \"https://example.com/alpha\",\n    \"status\": \"pending\"\n  },\n  {\"id\":\"beta-claim\",\"section\":\"sec-alpha\",\"claim\":\"b\",\"evidence\":\"e\",\"status\":\"pending\"}\n]\n"
	if err := os.WriteFile(path, []byte(original), 0640); err != nil {
		t.Fatal(err)
	}
	claims := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := run(append([]string{"claims"}, append(args, "--root", root, "--registry", "claims.json")...), &out, &errs)
		return code, out.String(), errs.String()
	}
	unchanged := func(what string) {
		t.Helper()
		if b, _ := os.ReadFile(path); string(b) != original {
			t.Fatalf("%s wrote the registry", what)
		}
	}
	// Refusals write nothing.
	if code, _, errs := claims("promote", "--ids", "alpha-claim,missing", "--verified-against", "v1@abc"); code != 1 || !strings.Contains(errs, "unknown claim ID missing") {
		t.Fatal(code, errs)
	}
	unchanged("unknown ID")
	if code, _, _ := claims("promote", "--ids", "alpha-claim"); code != 1 {
		t.Fatal("promote without --verified-against", code)
	}
	unchanged("missing verified-against")
	// A dry run prints the diff only.
	code, out, _ := claims("promote", "--ids", "alpha-claim", "--verified-against", "v1@abc", "--dry-run")
	want := "alpha-claim\n-     \"status\": \"pending\"\n+     \"status\": \"verified\",\n+     \"verified_against\": \"v1@abc\"\n"
	if code != 0 || !strings.HasPrefix(out, want) || !strings.Contains(out, "dry run, not written") {
		t.Fatalf("%d %q", code, out)
	}
	unchanged("dry run")
	code, out, _ = claims("promote", "--ids", "alpha-claim,beta-claim", "--verified-against", "v1@abc")
	if code != 0 || !strings.Contains(out, "2 claims recorded as verified") || !strings.Contains(out, "not review or approval") {
		t.Fatalf("%d %q", code, out)
	}
	b, _ := os.ReadFile(path)
	promoted := strings.Replace(strings.Replace(original, "\"status\": \"pending\"\n", "\"status\": \"verified\",\n    \"verified_against\": \"v1@abc\"\n", 1), `"status":"pending"}`, `"status":"verified","verified_against":"v1@abc"}`, 1)
	if string(b) != promoted {
		t.Fatalf("%s", b)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0640 {
		t.Fatalf("mode changed: %v", info.Mode())
	}
	if matches, _ := filepath.Glob(filepath.Join(root, ".claims.json.*")); len(matches) != 0 {
		t.Fatal("temporary file left behind", matches)
	}
	// Promoting again is refused; reopening restores the original bytes.
	if code, _, errs := claims("promote", "--ids", "beta-claim", "--verified-against", "v2"); code != 1 || !strings.Contains(errs, "only pending claims") {
		t.Fatal(code, errs)
	}
	if code, _, _ := claims("reopen", "--ids", "alpha-claim,beta-claim"); code != 0 {
		t.Fatal(code)
	}
	unchanged("reopen after promote")
}

func TestClaimsUsageAndPaths(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "claims.json")
	if err := os.WriteFile(outside, []byte(`[]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.json")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"claims"}, 2},
		{[]string{"claims", "approve"}, 2},
		{[]string{"claims", "promote", "--root", root}, 2},
		{[]string{"claims", "reopen", "--root", root, "--registry", "claims.json", "--ids", "a", "--verified-against", "v"}, 2},
		{[]string{"claims", "promote", "--root", root, "--registry", "../claims.json", "--ids", "a", "--verified-against", "v"}, 1},
		{[]string{"claims", "promote", "--root", root, "--registry", "link.json", "--ids", "a", "--verified-against", "v"}, 1},
	} {
		var out, errs bytes.Buffer
		if code := run(c.args, &out, &errs); code != c.code {
			t.Fatalf("%v: %d %s", c.args, code, errs.String())
		}
	}
}

// claims bind records content bindings; claims status reports freshness
// against a later snapshot; reopen removes the binding (#15, #41).
func TestClaimsBindAndStatus(t *testing.T) {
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
	snapshot := func(prose string) string {
		return `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"fixture","version":"1"},"includes":[],"inline":[],"anchors":["widget-basics"],"nodes":[
 {"kind":"document","path":"book.adoc","line":1},
 {"kind":"section","id":"widget-basics","title":"Widgets","path":"book.adoc","line":3,"parent":0,"attributes":{"level":1}},
 {"kind":"paragraph","path":"book.adoc","line":5,"parent":1,"attributes":{"prose_source":"` + prose + `"}}]}`
	}
	before := write("before.json", snapshot("A zero Widget renders an empty string."))
	after := write("after.json", snapshot("A zero Widget renders an empty string, always."))
	write("examples/widget/main_test.go", "package main\nfunc TestZeroWidget(t *testing.T) {}\n")
	registry := "[\n  {\"id\":\"widget-zero\",\"section\":\"widget-basics\",\"claim\":\"A zero Widget renders an empty string.\",\"evidence\":\"https://example.com/review/42\",\"status\":\"pending\",\"tests\":[\"examples/widget:TestZeroWidget\"]}\n]\n"
	write("claims.json", registry)
	run1 := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := run(append(args, "--root", root, "--registry", "claims.json"), &out, &errs)
		return code, out.String(), errs.String()
	}
	state := func(doc string) string {
		t.Helper()
		code, out, errs := run1("claims", "status", "--document", doc)
		if code != 0 {
			t.Fatal(code, errs)
		}
		var r struct {
			Claims []struct{ State string } `json:"claims"`
		}
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		return r.Claims[0].State
	}
	if got := state(before); got != "pending" {
		t.Fatal(got)
	}
	// Promote with a snapshot records the binding together with the status.
	if code, out, errs := run1("claims", "promote", "--ids", "widget-zero", "--verified-against", "v1@abc", "--document", before, "--revision", "abcdef0"); code != 0 || !strings.Contains(out, "verified_binding") {
		t.Fatal(code, out, errs)
	}
	if got := state(before); got != "fresh" {
		t.Fatal(got)
	}
	if got := state(after); got != "stale" {
		t.Fatal(got)
	}
	// Bind refuses an existing binding without --rebind, and accepts it with.
	if code, _, errs := run1("claims", "bind", "--ids", "widget-zero", "--document", after, "--revision", "1234567"); code != 1 || !strings.Contains(errs, "already bound") {
		t.Fatal(code, errs)
	}
	if code, _, errs := run1("claims", "bind", "--all-verified", "--rebind", "--document", after, "--revision", "1234567"); code != 0 {
		t.Fatal(code, errs)
	}
	if got := state(after); got != "fresh" {
		t.Fatal(got)
	}
	// A renamed test is reported by status and refused by bind.
	write("examples/widget/main_test.go", "package main\nfunc TestRenamed(t *testing.T) {}\n")
	if _, out, errs := run1("claims", "status", "--document", after); !strings.Contains(out, `"missing_tests": 1`) || !strings.Contains(errs, "1 missing linked tests") {
		t.Fatal(out, errs)
	}
	if code, _, errs := run1("claims", "bind", "--all-verified", "--rebind", "--document", after, "--revision", "7654321"); code != 1 || !strings.Contains(errs, "nothing written") {
		t.Fatal(code, errs)
	}
	// Reopen removes the binding with the verification.
	if code, _, _ := run1("claims", "reopen", "--ids", "widget-zero"); code != 0 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "claims.json")); strings.Contains(string(b), "verified_binding") || strings.Contains(string(b), "verified_against") {
		t.Fatal(string(b))
	}
	// A malformed revision is refused up front with the expected format (#46).
	if code, _, errs := run1("claims", "bind", "--all-verified", "--document", before, "--revision", "synthetic-r1"); code != 2 || !strings.Contains(errs, "7 to 64 lowercase hexadecimal characters") {
		t.Fatal(code, errs)
	}
	for _, args := range [][]string{{"claims", "bind", "--ids", "a", "--document", before}, {"claims", "bind", "--document", before, "--revision", "abcdef0"}, {"claims", "status"}} {
		if code, _, _ := run1(args...); code != 2 {
			t.Fatalf("%v: %d", args, code)
		}
	}
}
