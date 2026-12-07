package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// Synthetic draft: section "intro" references a written section, a planned
// section and nothing else. The written variant adds the planned section.
const referencesDraft = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"fixture","version":"1"},"includes":[],"anchors":["intro","setup"],"inline":[{"kind":"xref","owner":1,"attributes":{"refid":"setup"}},{"kind":"xref","owner":1,"attributes":{"refid":"later"}}],"nodes":[{"kind":"section","id":"intro","title":"Intro","path":"book.adoc","line":1},{"kind":"paragraph","parent":0,"path":"book.adoc","line":3},{"kind":"section","id":"setup","title":"Setup","path":"book.adoc","line":5}]}`
const referencesWritten = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"fixture","version":"1"},"includes":[],"anchors":["intro","later","setup"],"inline":[{"kind":"xref","owner":1,"attributes":{"refid":"setup"}},{"kind":"xref","owner":1,"attributes":{"refid":"later"}}],"nodes":[{"kind":"section","id":"intro","title":"Intro","path":"book.adoc","line":1},{"kind":"paragraph","parent":0,"path":"book.adoc","line":3},{"kind":"section","id":"setup","title":"Setup","path":"book.adoc","line":5},{"kind":"section","id":"later","title":"Later","path":"book.adoc","line":9}]}`
const referencesPlan = `{"schema_version":1,"entries":{"book.adoc":["later"]}}`

func runReferences(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := run(append([]string{"references"}, args...), &out, &errs)
	return code, out.String(), errs.String()
}

func TestReferencesCommand(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"draft.json": referencesDraft, "written.json": referencesWritten, "plan.json": referencesPlan}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := func(name string) string { return filepath.Join(dir, name) }

	// Without the plan, "later" is unresolved; with it, pending.
	code, out, errs := runReferences(t, "--input", p("draft.json"))
	var r document.ReferenceReport
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Totals.Unresolved.Targets != 1 || r.Totals.Pending.Targets != 0 {
		t.Fatal(code, out, errs)
	}
	code, out, errs = runReferences(t, "--input", p("draft.json"), "--planned-destinations", p("plan.json"), "--report", p("draft-refs.json"))
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Totals.Pending.Targets != 1 || r.Identity.Kind != "document" || len(r.Identity.Digest) != 64 {
		t.Fatal(code, out, errs)
	}
	saved, err := os.ReadFile(p("draft-refs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := document.DecodeReferenceReport(saved); err != nil {
		t.Fatal("written report does not decode:", err)
	}

	// Class filter keeps complete totals.
	code, out, _ = runReferences(t, "--input", p("draft.json"), "--planned-destinations", p("plan.json"), "--class", "pending")
	var pending document.ReferenceReport
	if code != 0 || json.Unmarshal([]byte(out), &pending) != nil || len(pending.Targets) != 1 || pending.Targets[0].Target != "later" || pending.Totals != r.Totals {
		t.Fatal(code, out)
	}

	// Writing the planned section resolves the reference.
	code, out, errs = runReferences(t, "--input", p("written.json"), "--planned-destinations", p("plan.json"), "--baseline", p("draft-refs.json"), "--report", p("written-refs.json"), "--fail-on-regression")
	var c document.ReferenceComparison
	if code != 0 || json.Unmarshal([]byte(out), &c) != nil || len(c.Changes) != 1 || c.Changes[0].Target != "later" || c.Changes[0].Transition != document.TransitionNewlyResolved {
		t.Fatal(code, out, errs)
	}

	// Reverting is a regression; --fail-on-regression turns it into exit 1.
	code, out, errs = runReferences(t, "--input", p("draft.json"), "--planned-destinations", p("plan.json"), "--baseline", p("written-refs.json"), "--fail-on-regression")
	if code != 1 || json.Unmarshal([]byte(out), &c) != nil || c.Transitions[document.TransitionRegressed] != 1 || !strings.Contains(errs, "1 regressed") {
		t.Fatal(code, out, errs)
	}

	// A filtered report cannot serve as a baseline.
	if code, _, _ = runReferences(t, "--input", p("draft.json"), "--class", "pending", "--report", p("filtered.json")); code != 0 {
		t.Fatal(code)
	}
	for name, args := range map[string][]string{
		"filtered baseline": {"--input", p("draft.json"), "--baseline", p("filtered.json")},
		"missing baseline":  {"--input", p("draft.json"), "--baseline", p("absent.json")},
		"invalid baseline":  {"--input", p("draft.json"), "--baseline", p("plan.json")},
		"bad class":         {"--input", p("draft.json"), "--class", "maybe"},
		"not a snapshot":    {"--input", p("draft-refs.json")},
	} {
		if code, _, _ := runReferences(t, args...); code != 1 {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
	}
	for name, args := range map[string][]string{
		"no input":         {},
		"positional":       {"--input", p("draft.json"), "extra"},
		"fail w/o compare": {"--input", p("draft.json"), "--fail-on-regression"},
	} {
		if code, _, _ := runReferences(t, args...); code != 2 {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}

func TestReferencesRejectsDoublePlanApplication(t *testing.T) {
	dir := t.TempDir()
	d, err := document.Decode([]byte(referencesDraft))
	if err != nil {
		t.Fatal(err)
	}
	d.PlannedDestinations = []string{"later"}
	b, _ := json.Marshal(d)
	snapshot, plan := filepath.Join(dir, "planned.json"), filepath.Join(dir, "plan.json")
	if err := os.WriteFile(snapshot, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan, []byte(referencesPlan), 0600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := runReferences(t, "--input", snapshot); code != 0 || !strings.Contains(out, `"pending"`) {
		t.Fatal("recorded plan not used", code, out)
	}
	if code, _, errs := runReferences(t, "--input", snapshot, "--planned-destinations", plan); code != 1 || !strings.Contains(errs, "already records") {
		t.Fatal(code, errs)
	}
}

func TestReferencesOwners(t *testing.T) {
	dir := t.TempDir()
	plan := `{"schema_version":2,"entries":{"book.adoc":["later","spare"]},"owners":{"book.adoc":{"later":{"id":"ch-later","title":"Later chapter"}}}}`
	for name, data := range map[string]string{"draft.json": referencesDraft, "plan.json": plan} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := func(name string) string { return filepath.Join(dir, name) }
	code, out, errs := runReferences(t, "--input", p("draft.json"), "--planned-destinations", p("plan.json"), "--owner", "ch-later")
	var r document.ReferenceReport
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || len(r.Targets) != 1 || r.Targets[0].DeclaredOwner == nil || r.Targets[0].OwnerState != "declared" || len(r.PendingByOwner) != 2 {
		t.Fatal(code, out, errs)
	}
	code, out, errs = runReferences(t, "--input", p("draft.json"), "--planned-destinations", p("plan.json"), "--unassigned")
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || len(r.Targets) != 1 || r.Targets[0].Target != "spare" {
		t.Fatal(code, out, errs)
	}
	if code, _, _ := runReferences(t, "--input", p("draft.json"), "--planned-destinations", p("plan.json"), "--owner", "x", "--unassigned"); code != 1 {
		t.Fatalf("contradictory selection exit %d, want 1", code)
	}
}
