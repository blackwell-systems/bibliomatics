package main

import (
	"bytes"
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
