// Package quality consolidates supplied reports without granting release approval.
package quality

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
)

type Stage struct {
	Stage  string `json:"stage"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Report struct {
	SchemaVersion   int     `json:"schema_version"`
	ReleaseApproved bool    `json:"release_approved"`
	Stages          []Stage `json:"stages"`
	Notice          string  `json:"notice"`
}

func load[T any](dir, name string) (*T, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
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
	r := Report{SchemaVersion: 1, Stages: []Stage{}, Notice: "Report describes supplied artifacts only; does not certify freshness, full release readiness or human review."}
	add := func(stage, status, detail string) { r.Stages = append(r.Stages, Stage{stage, status, detail}) }
	status := func(pass bool) string {
		if pass {
			return "pass"
		}
		return "fail"
	}
	type diagnostics struct {
		Blocking    *int `json:"blocking"`
		Diagnostics []struct {
			Disposition string `json:"disposition"`
		} `json:"diagnostics"`
	}
	d, err := load[diagnostics](dir, "diagnostics.json")
	if err != nil {
		return r, err
	}
	if d == nil {
		add("Manuscript and examples", "not-run", "No diagnostic report")
	} else {
		if d.Blocking == nil || *d.Blocking < 0 || d.Diagnostics == nil {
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
		if *d.Blocking < counts["blocking"] {
			return r, fmt.Errorf("inconsistent blocking count")
		}
		add("Manuscript and examples", status(*d.Blocking == 0), fmt.Sprintf("%d blocking; %d warnings; %d baseline", *d.Blocking, counts["warning"], counts["baseline"]))
	}
	type document struct {
		Nodes    *int     `json:"nodes"`
		Anchors  []string `json:"anchors"`
		Findings []string `json:"findings"`
	}
	doc, err := load[document](dir, "document-check.json")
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
	type coverage struct {
		Total     *int           `json:"total"`
		States    map[string]int `json:"states"`
		Unplanned *int           `json:"unplanned"`
		Errors []string `json:"errors"`
	}
	c, err := load[coverage](dir, "coverage.json")
	if err != nil {
		return r, err
	}
	if c == nil {
		add("API coverage", "not-run", "No inventory reconciliation")
	} else {
		if c.Total == nil || *c.Total <= 0 || c.Unplanned == nil || *c.Unplanned < 0 || *c.Unplanned > *c.Total || c.States == nil {
			return r, fmt.Errorf("invalid API coverage counts")
		}
		sum := 0
		for state, n := range c.States {
			switch state {
			case "planned", "drafted", "reviewed", "complete", "excluded", "invalid":
			default:
				return r, fmt.Errorf("invalid API coverage state %s", state)
			}
			if n < 0 || n > *c.Total-sum {
				return r, fmt.Errorf("invalid API coverage state counts")
			}
			sum += n
		}
		if sum+*c.Unplanned != *c.Total {
			return r, fmt.Errorf("inconsistent API coverage accounting")
		}
		complete, excluded := c.States["complete"], c.States["excluded"]
		s := "incomplete"
		if len(c.Errors) != 0 || c.States["invalid"] != 0 {
			s = "fail"
		} else if complete+excluded == *c.Total && *c.Unplanned == 0 {
			s = "reported-complete"
		}
		add("API coverage", s, fmt.Sprintf("%d/%d complete; %d excluded; %d unplanned", complete, *c.Total, excluded, *c.Unplanned))
	}
	type indexes struct {
		Glossary []json.RawMessage `json:"glossary"`
		Subjects []json.RawMessage `json:"subjects"`
		Packages []json.RawMessage `json:"packages"`
		APIs     []json.RawMessage `json:"apis"`
		Errors   []string          `json:"errors"`
	}
	idx, err := load[indexes](dir, "indexes.json")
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
		Passed         *bool `json:"passed"`
		CandidatePages *int  `json:"candidate_pages"`
		ReferencePages *int  `json:"reference_pages"`
	}
	for _, v := range []struct{ file, label string }{{"visual-light.json", "Light visual baseline"}, {"visual-dark.json", "Dark visual baseline"}} {
		x, err := load[visual](dir, v.file)
		if err != nil {
			return r, err
		}
		if x == nil {
			add(v.label, "not-run", "No approved-baseline comparison; smoke tests do not count")
			continue
		}
		if x.Passed == nil || x.CandidatePages == nil || x.ReferencePages == nil || *x.CandidatePages <= 0 || *x.ReferencePages <= 0 {
			return r, fmt.Errorf("invalid visual report")
		}
		add(v.label, status(*x.Passed && *x.CandidatePages == *x.ReferencePages), fmt.Sprintf("%d candidate pages; %d reference pages", *x.CandidatePages, *x.ReferencePages))
	}
	return r, nil
}

var page = template.Must(template.New("quality").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><title>Technical book quality report</title>
<style>body{font:16px system-ui;max-width:960px;margin:40px auto;padding:0 16px;color:#24313b}table{border-collapse:collapse;width:100%}th,td{padding:12px;text-align:left;border-bottom:1px solid #bbb}th{background:#edf1f3}</style>
<h1>Technical book quality report</h1><p>{{.Notice}}</p><table><thead><tr><th>Stage</th><th>Status</th><th>Detail</th></tr></thead><tbody>{{range .Stages}}<tr><td>{{.Stage}}</td><td>{{.Status}}</td><td>{{.Detail}}</td></tr>{{end}}</tbody></table></html>`))

func RenderHTML(w io.Writer, r Report) error { return page.Execute(w, r) }
