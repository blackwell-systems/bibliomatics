// Package quality consolidates supplied reports without granting release approval.
package quality

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

type Stage struct {
	Stage  string `json:"stage"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Report struct {
	SchemaVersion   int              `json:"schema_version"`
	ReleaseApproved bool             `json:"release_approved"`
	Stages          []Stage          `json:"stages"`
	Notice          string           `json:"notice"`
	Evidence        *evidence.Result `json:"evidence,omitempty"`
}

type reportReader func(name string) ([]byte, error)

func load[T any](read reportReader, name string) (*T, error) {
	b, err := read(name)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v *T
	if err = json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if v == nil {
		return nil, fmt.Errorf("%s: null report", name)
	}
	return v, nil
}

func Summarize(dir string) (Report, error) {
	return summarize(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, name))
	})
}

func summarize(read reportReader) (Report, error) {
	r := Report{SchemaVersion: 1, Stages: []Stage{}, Notice: "Report describes supplied artifacts only; does not certify freshness, full release readiness or human review."}
	add := func(stage, status, detail string) { r.Stages = append(r.Stages, Stage{stage, status, detail}) }
	status := func(pass bool) string {
		if pass {
			return "pass"
		}
		return "fail"
	}
	type diagnostics struct {
		Blocking      *int     `json:"blocking"`
		StaleBaseline []string `json:"stale_baseline"`
		CheckScope    *struct {
			ExamplesRequested     *bool `json:"examples_requested"`
			ReleaseMode           *bool `json:"release_mode"`
			ManuscriptUnavailable bool  `json:"manuscript_unavailable"`
		} `json:"check_scope"`
		Diagnostics []struct {
			Disposition string `json:"disposition"`
		} `json:"diagnostics"`
	}
	d, err := load[diagnostics](read, "diagnostics.json")
	if err != nil {
		return r, err
	}
	if d == nil {
		add("Manuscript and examples", "not-run", "No diagnostic report")
	} else {
		if d.Blocking == nil || *d.Blocking < 0 || d.Diagnostics == nil || d.StaleBaseline == nil || d.CheckScope == nil || d.CheckScope.ExamplesRequested == nil || d.CheckScope.ReleaseMode == nil {
			return r, fmt.Errorf("invalid diagnostic report")
		}
		counts := map[string]int{}
		for _, row := range d.Diagnostics {
			switch row.Disposition {
			case "warning", "blocking", "baseline":
				counts[row.Disposition]++
			default:
				return r, fmt.Errorf("invalid diagnostic disposition")
			}
		}
		if *d.Blocking != counts["blocking"]+len(d.StaleBaseline) {
			return r, fmt.Errorf("inconsistent blocking count")
		}
		s := status(*d.Blocking == 0)
		if *d.Blocking == 0 && !*d.CheckScope.ExamplesRequested {
			s = "incomplete"
		}
		if d.CheckScope.ManuscriptUnavailable {
			if *d.Blocking == 0 {
				return r, fmt.Errorf("unavailable manuscript must have a blocking diagnostic")
			}
			add("Manuscript and examples", "fail", fmt.Sprintf("%d blocking; manuscript unavailable; dependent checks not evaluated", *d.Blocking))
		} else {
			add("Manuscript and examples", s, fmt.Sprintf("%d blocking; %d warnings; %d baseline; example execution requested: %t; release mode: %t", *d.Blocking, counts["warning"], counts["baseline"], *d.CheckScope.ExamplesRequested, *d.CheckScope.ReleaseMode))
		}
	}
	type document struct {
		Nodes    *int     `json:"nodes"`
		Anchors  []string `json:"anchors"`
		Findings []string `json:"findings"`
	}
	doc, err := load[document](read, "document-check.json")
	if err != nil {
		return r, err
	}
	if doc == nil {
		add("Document structure", "not-run", "No AST report")
	} else {
		if doc.Nodes == nil || *doc.Nodes < 0 || doc.Anchors == nil || doc.Findings == nil {
			return r, fmt.Errorf("invalid document report")
		}
		add("Document structure", status(len(doc.Findings) == 0), fmt.Sprintf("%d nodes; %d anchors; %d findings", *doc.Nodes, len(doc.Anchors), len(doc.Findings)))
	}
	coverageBytes, err := read("coverage.json")
	if os.IsNotExist(err) {
		add("API coverage", "not-run", "No inventory reconciliation")
	} else {
		if err != nil {
			return r, err
		}
		c, err := inventory.DecodeReport(coverageBytes)
		if err != nil {
			return r, err
		}
		complete, excluded := c.States["complete"], c.States["excluded"]
		s := "incomplete"
		if len(c.Errors) != 0 || c.States["invalid"] != 0 {
			s = "fail"
		} else if c.Complete {
			s = "reported-complete"
		}
		add("API coverage", s, fmt.Sprintf("%d/%d complete; %d excluded; %d unplanned", complete, c.Total, excluded, c.Unplanned))
	}
	type indexes struct {
		Glossary []json.RawMessage `json:"glossary"`
		Subjects []json.RawMessage `json:"subjects"`
		Packages []json.RawMessage `json:"packages"`
		APIs     []json.RawMessage `json:"apis"`
		Errors   []string          `json:"errors"`
	}
	idx, err := load[indexes](read, "indexes.json")
	if err != nil {
		return r, err
	}
	if idx == nil {
		add("Indexes", "not-run", "No index report")
	} else {
		if idx.Glossary == nil || idx.Subjects == nil || idx.Packages == nil || idx.APIs == nil || idx.Errors == nil {
			return r, fmt.Errorf("invalid index report")
		}
		add("Indexes", status(len(idx.Errors) == 0), fmt.Sprintf("%d glossary, %d subjects, %d packages, %d apis", len(idx.Glossary), len(idx.Subjects), len(idx.Packages), len(idx.APIs)))
	}
	type visual struct {
		Passed         *bool  `json:"passed"`
		CandidatePages *int   `json:"candidate_pages"`
		ReferencePages *int   `json:"reference_pages"`
		Scope          string `json:"scope"`
	}
	for _, v := range []struct{ file, label string }{{"visual-light.json", "Light visual baseline"}, {"visual-dark.json", "Dark visual baseline"}} {
		x, err := load[visual](read, v.file)
		if err != nil {
			return r, err
		}
		if x == nil {
			add(v.label, "not-run", "No approved-baseline comparison; smoke tests do not count")
			continue
		}
		if x.Passed == nil || x.CandidatePages == nil || x.ReferencePages == nil || *x.CandidatePages <= 0 || *x.ReferencePages <= 0 ||
			(x.Scope != "" && x.Scope != "full" && x.Scope != "targeted") {
			return r, fmt.Errorf("invalid visual report")
		}
		if x.Scope == "targeted" {
			// A development comparison of selected pages never stands in for
			// the baseline comparison of every page.
			add(v.label, "fail", "Targeted visual report (selected pages, development only); a baseline needs a full comparison")
			continue
		}
		add(v.label, status(*x.Passed && *x.CandidatePages == *x.ReferencePages), fmt.Sprintf("%d candidate pages; %d reference pages", *x.CandidatePages, *x.ReferencePages))
	}
	for _, edition := range []string{"light", "dark"} {
		name := "pdf-" + edition + ".json"
		data, err := read(name)
		if os.IsNotExist(err) {
			add("PDF preflight ("+edition+")", "not-run", "No PDF verification report")
			continue
		}
		if err != nil {
			return r, err
		}
		p, err := pdfverify.DecodeReport(data)
		if err != nil {
			return r, err
		}
		add("PDF preflight ("+edition+")", status(p.Passed), fmt.Sprintf("%d pages; %d fonts; %d named destinations; %d findings", p.Pages, p.Fonts, len(p.Destinations), len(p.Findings)))
	}
	for _, v := range []struct{ file, label, mode string }{
		{"edition-comparison.json", "PDF edition consistency", "edition"},
		{"reproducibility.json", "PDF byte reproducibility", "bytes"},
	} {
		data, err := read(v.file)
		if os.IsNotExist(err) {
			add(v.label, "not-run", "No PDF comparison report")
			continue
		}
		if err != nil {
			return r, err
		}
		p, err := pdfverify.DecodeComparison(data)
		if err != nil {
			return r, err
		}
		if p.Mode != v.mode {
			return r, fmt.Errorf("unexpected comparison mode for %s", v.file)
		}
		add(v.label, status(p.Passed), fmt.Sprintf("%d reference pages; %d candidate pages; %d findings", len(p.Reference.Pages), len(p.Candidate.Pages), len(p.Findings)))
	}
	return r, nil
}

var page = template.Must(template.New("quality").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><title>Technical book quality report</title>
<style>body{font:16px system-ui;max-width:960px;margin:40px auto;padding:0 16px;color:#24313b}table{border-collapse:collapse;width:100%}th,td{padding:12px;text-align:left;border-bottom:1px solid #bbb}th{background:#edf1f3}</style>
<h1>Technical book quality report</h1><p>{{.Notice}}</p><table><thead><tr><th>Stage</th><th>Status</th><th>Detail</th></tr></thead><tbody>{{range .Stages}}<tr><td>{{.Stage}}</td><td>{{.Status}}</td><td>{{.Detail}}</td></tr>{{end}}</tbody></table></html>`))

func RenderHTML(w io.Writer, r Report) error { return page.Execute(w, r) }

// SummarizeBound refuses to interpret report contents from a noncurrent run.
// Check again after reading the reports to detect intervening modifications.
func SummarizeBound(root workspace.Root, plan, run string) (Report, error) {
	return SummarizeBoundContext(context.Background(), root, plan, run)
}

// SummarizeBoundContext rechecks evidence before and after report inspection.
func SummarizeBoundContext(ctx context.Context, root workspace.Root, plan, run string) (report Report, err error) {
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			report, err = Report{}, canceled
		}
	}()
	first, err := evidence.VerifyContext(ctx, root, plan, run)
	if err != nil {
		return Report{}, err
	}
	notCurrent := func(e evidence.Result) Report {
		e = evidence.BoundFindings(e)
		detail := strings.Join(e.Findings, "; ")
		if e.FindingsOmitted != 0 {
			detail += fmt.Sprintf(" (%d findings omitted)", e.FindingsOmitted)
		}
		return Report{
			SchemaVersion: 1,
			Stages:        []Stage{{"Verification evidence", e.Status, detail}},
			Notice:        "Individual reports were not accepted as current evidence; no release approval granted.",
			Evidence:      &e,
		}
	}
	if first.Status != "current" {
		return notCurrent(first), nil
	}
	r, err := summarize(func(name string) ([]byte, error) {
		b, err := evidence.ReadVerifiedArtifact(ctx, root, run, name, first, 32<<20)
		if errors.Is(err, evidence.ErrArtifactMissing) {
			return nil, os.ErrNotExist
		}
		return b, err
	})
	if err != nil {
		return r, err
	}
	second, err := evidence.VerifyContext(ctx, root, plan, run)
	if err != nil {
		return Report{}, err
	}
	if second.Status != "current" {
		return notCurrent(second), nil
	}
	if second.ReceiptSHA256 != first.ReceiptSHA256 {
		second.Status = "stale"
		second.Findings = append(second.Findings, "receipt changed while summarizing")
		return notCurrent(second), nil
	}
	r.Evidence = &second
	r.Stages = append(r.Stages, Stage{"Verification evidence", "current", "Declared inputs, plan and artifacts match completed receipt " + second.ReceiptSHA256})
	r.Notice = "Evidence is current for the declared plan and recorded inputs; report semantics and human approval remain separate. Undeclared dependencies and unmeasured toolchain changes are not certified."
	return r, nil
}
