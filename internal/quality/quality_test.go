package quality

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
)

func TestQuality(t *testing.T) {
	dir := t.TempDir()
	scope := inventory.Scope{Language: "example", Library: "sample", Version: "1", Target: "portable"}
	v := inventory.Inventory{SchemaVersion: 1, Scope: scope, Provider: "fixture", Symbols: []inventory.Symbol{{ID: "demo", Kind: "function", Name: "demo", Signature: "demo()"}}}
	d := document.Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book.adoc", Nodes: []document.Node{}}
	report := inventory.Reconcile(v, inventory.Plan{SchemaVersion: 1, Scope: scope, Rows: []inventory.Disposition{}}, d)
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if e := os.WriteFile(filepath.Join(dir, "coverage.json"), data, 0600); e != nil {
		t.Fatal(e)
	}
	r, e := Summarize(dir)
	if e != nil || r.ReleaseApproved || len(r.Stages) != 10 || r.Stages[2].Status != "incomplete" || r.Stages[6].Status != "not-run" || r.Stages[7].Status != "not-run" || r.Stages[8].Status != "not-run" || r.Stages[9].Status != "not-run" {
		t.Fatal(r, e)
	}
	if e = os.WriteFile(filepath.Join(dir, "diagnostics.json"), []byte(`{"blocking":1,"diagnostics":[{"disposition":"blocking"}],"stale_baseline":[],"check_scope":{"examples_requested":true,"release_mode":true}}`), 0600); e != nil {
		t.Fatal(e)
	}
	r, e = Summarize(dir)
	if e != nil || r.Stages[0].Status != "fail" {
		t.Fatal(r, e)
	}
	var b bytes.Buffer
	if e = RenderHTML(&b, r); e != nil || !strings.Contains(b.String(), "1 blocking") {
		t.Fatal(b.String(), e)
	}
	if e = os.WriteFile(filepath.Join(dir, "diagnostics.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Summarize(dir); e == nil {
		t.Fatal("accepted missing report fields")
	}
}

func TestPDFPreflightStage(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "pdf-light.json")
	report := `{"schema_version":1,"pdf_sha256":"` + strings.Repeat("a", 64) + `","expectations":{"schema_version":1,"pages":1,"min_words_per_page":1,"destinations":{"intro":1}},"pages":1,"fonts":1,"destinations":{"intro":1},"words_per_page":[2],"findings":[],"passed":true}`
	if err := os.WriteFile(name, []byte(report), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Summarize(dir)
	if err != nil || r.Stages[6].Status != "pass" || r.Stages[7].Status != "not-run" || r.ReleaseApproved {
		t.Fatal(r, err)
	}
	report = strings.Replace(report, `"words_per_page":[2]`, `"words_per_page":[0]`, 1)
	if err := os.WriteFile(name, []byte(report), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Summarize(dir); err == nil {
		t.Fatal("accepted inconsistent PDF report")
	}
}

func TestSkippedExamplesAreIncomplete(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "diagnostics.json")
	for _, tc := range []struct {
		input string
		want  string
	}{
		{`{"blocking":1,"diagnostics":[{"disposition":"blocking"}],"stale_baseline":[],"check_scope":{"examples_requested":true,"release_mode":false,"manuscript_unavailable":true}}`, "fail"},
		{`{"blocking":0,"diagnostics":[],"stale_baseline":[],"check_scope":{"examples_requested":true,"release_mode":false,"manuscript_unavailable":true}}`, ""},
		{`{"blocking":0,"diagnostics":[],"stale_baseline":[],"check_scope":{"examples_requested":false,"release_mode":false}}`, "incomplete"},
		{`{"blocking":0,"diagnostics":[],"stale_baseline":[],"check_scope":{"examples_requested":true,"release_mode":false}}`, "pass"},
		{`{"blocking":1,"diagnostics":[],"stale_baseline":["old"],"check_scope":{"examples_requested":false,"release_mode":false}}`, "fail"},
		{`{"blocking":0,"diagnostics":[],"stale_baseline":[]}`, ""},
		{`{"blocking":0,"diagnostics":[],"stale_baseline":[],"check_scope":{"release_mode":false}}`, ""},
		{`{"blocking":1,"diagnostics":[],"stale_baseline":[],"check_scope":{"examples_requested":true,"release_mode":false}}`, ""},
	} {
		if err := os.WriteFile(name, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Summarize(dir)
		if tc.want == "" {
			if err == nil {
				t.Fatalf("accepted malformed diagnostic report: %s", tc.input)
			}
		} else if err != nil || r.Stages[0].Status != tc.want {
			t.Fatal(r, err)
		}
	}
}

// A targeted visual report (#54 item 6) never passes a visual baseline; a
// full one, or one written before reports had a scope, does.
func TestTargetedVisualReportIsRefused(t *testing.T) {
	for scope, want := range map[string]string{`"scope":"targeted",`: "fail", `"scope":"full",`: "pass", ``: "pass"} {
		dir := t.TempDir()
		report := `{"reference_pages":2,"candidate_pages":2,` + scope + `"pages":[],"passed":true}`
		if err := os.WriteFile(filepath.Join(dir, "visual-light.json"), []byte(report), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Summarize(dir)
		if err != nil {
			t.Fatal(err)
		}
		var got Stage
		for _, s := range r.Stages {
			if s.Stage == "Light visual baseline" {
				got = s
			}
		}
		if got.Status != want || (want == "fail" && !strings.Contains(got.Detail, "Targeted")) {
			t.Errorf("scope %q: %+v", scope, got)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "visual-light.json"), []byte(`{"reference_pages":2,"candidate_pages":2,"scope":"some","pages":[],"passed":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Summarize(dir); err == nil {
		t.Fatal("accepted an unknown scope")
	}
}
