package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/policy"
)

func TestCheckUnavailableParserStopsDependentChecks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Docker uses a POSIX shell")
	}
	for _, partial := range []bool{false, true} {
		name := "first-entry"
		if partial {
			name = "second-entry"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			put := func(name, value string, mode os.FileMode) string {
				t.Helper()
				p := filepath.Join(dir, name)
				if err := os.WriteFile(p, []byte(value), mode); err != nil {
					t.Fatal(err)
				}
				return p
			}
			entries := `["bad.adoc"]`
			if partial {
				entries = `["good.adoc","bad.adoc"]`
			}
			put("bookcheck.json", `{"schema_version":1,"profile":"strict-v1","entries":`+entries+`,"concepts":"concepts.json","claims":"claims.json","findings":"findings.json","examples":"examples.json","parser_image":"fixture:local"}`, 0600)
			put("concepts.json", "{}", 0600)
			put("findings.json", "[]", 0600)
			put("examples.json", "[]", 0600)
			put("good.adoc", "= Fixture\n", 0600)
			put("bad.adoc", "= Fixture\n", 0600)
			put("claims.json", `[{"id":"a","section":"missing","claim":"fixture","evidence":"fixture","status":"pending"},{"id":"b","section":"missing","claim":"fixture","evidence":"fixture","status":"pending"}]`, 0600)
			put("docker", `#!/bin/sh
for arg do
  if [ "$arg" = good.adoc ]; then
    printf '%s\n' '{"schema_version":1,"format":"asciidoc","entry":"good.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":[],"anchors":["good"],"inline":[],"nodes":[{"kind":"section","id":"good"}]}'
    exit 0
  fi
done
printf '%s\n' 'synthetic parser failure' >&2
exit 125
`, 0700)
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("BIBLIOMATICS_PARSER_TMPDIR", dir)
			report := filepath.Join(dir, "report.json")
			editorial := filepath.Join(dir, "editorial.json")
			deps := filepath.Join(dir, "deps.json")
			baseline := filepath.Join(dir, "baseline.json")
			var out, errs bytes.Buffer
			code := checkBook([]string{"--root", dir, "--report", report, "--editorial-report", editorial, "--dependency-report", deps, "--write-baseline", "baseline.json", "--changed", "bad.adoc", "--run-examples"}, &out, &errs)
			if code != 1 || !strings.Contains(errs.String(), "synthetic parser failure") || strings.Contains(errs.String(), "unknown section anchor") || out.Len() != 0 {
				t.Fatalf("code=%d stdout=%s stderr=%s", code, out.String(), errs.String())
			}
			raw, err := os.ReadFile(report)
			if err != nil {
				t.Fatal(err)
			}
			var result policy.Report
			if err := json.Unmarshal(raw, &result); err != nil || result.Blocking != 1 || result.CheckScope == nil || !result.CheckScope.ManuscriptUnavailable {
				t.Fatalf("report=%s err=%v", raw, err)
			}
			for _, p := range []string{editorial, deps, baseline} {
				if _, err := os.Stat(p); !os.IsNotExist(err) {
					t.Fatalf("unexpected output %s: %v", p, err)
				}
			}
			if partial {
				return
			}
			// A valid snapshot does not excuse a genuinely absent anchor.
			put("docker", `#!/bin/sh
printf '%s\n' '{"schema_version":1,"format":"asciidoc","entry":"bad.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":[],"anchors":["good"],"inline":[],"nodes":[{"kind":"section","id":"good"}]}'
`, 0700)
			out.Reset()
			errs.Reset()
			code = checkBook([]string{"--root", dir, "--report", report}, &out, &errs)
			if code != 1 || !strings.Contains(errs.String(), "unknown section anchor") || strings.Contains(errs.String(), "provenance is unavailable") {
				t.Fatalf("genuine missing anchor: code=%d stderr=%s", code, errs.String())
			}
		})
	}
}
