// bibliomatics is the native technical-publication toolkit.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
)

type values []string

func (v *values) String() string     { return fmt.Sprint([]string(*v)) }
func (v *values) Set(s string) error { *v = append(*v, s); return nil }
func (v *values) RepeatableString()  {}
func main()                          { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func checkDocument(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("document", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindDocumentFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	input := opts.input
	report := opts.report
	includes := opts.includes
	registries := *opts.registries
	editorial := []struct{ kind, path string }{{"claims", *opts.claims}, {"findings", *opts.findings}}
	reviewsPath := *opts.reviews
	if *input == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "document: --input required; unexpected positional arguments are not allowed")
		return 2
	}
	d, err := document.Read(*input)
	if err != nil {
		return fail(errOut, "document", err)
	}
	if *includes {
		if len(registries) != 0 || *report != "" || *opts.claims != "" || *opts.findings != "" || reviewsPath != "" {
			fmt.Fprintln(errOut, "document: --includes cannot be combined with --registry, --claims, --findings, --reviews or --report")
			return 2
		}
		paths, err := d.IncludePaths()
		if err != nil {
			return fail(errOut, "document", err)
		}
		if findings := d.Findings(); len(findings) != 0 {
			for _, finding := range findings {
				fmt.Fprintln(errOut, finding)
			}
			return 1
		}
		if err := json.NewEncoder(out).Encode(paths); err != nil {
			return fail(errOut, "document", err)
		}
		return 0
	}
	rows := []document.RegistryRow{}
	for _, p := range registries {
		b, e := os.ReadFile(p)
		if e != nil {
			return fail(errOut, "document", e)
		}
		var r []document.RegistryRow
		if e = json.Unmarshal(b, &r); e != nil {
			return fail(errOut, "document", e)
		}
		if r == nil {
			return fail(errOut, "document", fmt.Errorf("registry must contain a row array: %s", p))
		}
		rows = append(rows, r...)
	}
	r := d.Validate(rows)
	// Typed editorial registries get the same integrity rules as check, so
	// a fast Docker-free run catches what check would block. Release rules
	// (pending claims, open findings) are not applied here.
	var knownFinding func(string) bool
	anchors := map[string]bool{}
	for _, a := range r.Anchors {
		anchors[a] = true
	}
	for _, reg := range editorial {
		if reg.path == "" {
			continue
		}
		b, e := os.ReadFile(reg.path)
		if e != nil {
			return fail(errOut, "document", e)
		}
		var entries []validation.EditorialEntry
		if e = json.Unmarshal(b, &entries); e != nil {
			return fail(errOut, "document", fmt.Errorf("%s registry %s: %w", reg.kind, reg.path, e))
		}
		if entries == nil {
			return fail(errOut, "document", fmt.Errorf("registry must contain a row array: %s", reg.path))
		}
		for _, issue := range validation.EditorialIssues(reg.kind, entries, func(a string) bool { return anchors[a] }) {
			r.Findings = append(r.Findings, issue.Where+": "+issue.Message)
		}
		if reg.kind == "findings" {
			ids := map[string]bool{}
			for _, e := range entries {
				ids[e.ID] = true
			}
			knownFinding = func(id string) bool { return ids[id] }
		}
	}
	if reviewsPath != "" {
		b, e := os.ReadFile(reviewsPath)
		if e != nil {
			return fail(errOut, "document", e)
		}
		rows, e := validation.DecodeReviews(b)
		if e != nil {
			return fail(errOut, "document", fmt.Errorf("reviews registry %s: %w", reviewsPath, e))
		}
		sections := map[string]bool{}
		for _, c := range d.SectionContents() {
			sections[c.Anchor] = true
		}
		for _, issue := range validation.ReviewIssues(rows, func(a string) bool { return anchors[a] }, func(a string) bool { return sections[a] }, knownFinding) {
			r.Findings = append(r.Findings, issue.Where+": "+issue.Message)
		}
	}
	if *report != "" {
		b, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			return fail(errOut, "document", e)
		}
		if e = os.MkdirAll(filepath.Dir(*report), 0755); e != nil {
			return fail(errOut, "document", e)
		}
		if e = os.WriteFile(*report, append(b, '\n'), 0644); e != nil {
			return fail(errOut, "document", e)
		}
	}
	for _, s := range r.Findings {
		fmt.Fprintln(errOut, s)
	}
	fmt.Fprintf(out, "document: %d nodes, %d anchors, %d findings\n", r.Nodes, len(r.Anchors), len(r.Findings))
	if len(r.Findings) > 0 {
		return 1
	}
	return 0
}
func assets(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("assets", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindAssetsFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	dir := opts.dir
	if *dir == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "assets: --dir required")
		return 2
	}
	if e := asciidoc.ExtractAssets(*dir); e != nil {
		return fail(errOut, "assets", e)
	}
	fmt.Fprintln(out, *dir)
	return 0
}
func fail(w io.Writer, cmd string, e error) int { fmt.Fprintf(w, "%s: %v\n", cmd, e); return 1 }

type cliAssetsOptions struct {
	dir *string
}

func bindAssetsFlags(f *flag.FlagSet) cliAssetsOptions {
	dir := f.String("dir", "", "new output directory")
	return cliAssetsOptions{
		dir: dir,
	}
}

type cliDocumentOptions struct {
	input      *string
	report     *string
	includes   *bool
	registries *values
	claims     *string
	findings   *string
	reviews    *string
}

func bindDocumentFlags(f *flag.FlagSet) cliDocumentOptions {
	input := f.String("input", "", "document JSON")
	report := f.String("report", "", "optional JSON report")
	includes := f.Bool("includes", false, "emit only entry and consumed local includes as JSON")
	var registries values
	f.Var(&registries, "registry", "registry JSON array (repeatable)")
	claims := f.String("claims", "", "claims registry checked with the same integrity rules as check")
	findings := f.String("findings", "", "findings registry checked with the same integrity rules as check")
	reviews := f.String("reviews", "", "review registry checked with the same integrity rules as check (needs --findings when reviews cite findings)")
	return cliDocumentOptions{
		reviews:    reviews,
		claims:     claims,
		findings:   findings,
		input:      input,
		report:     report,
		includes:   includes,
		registries: &registries,
	}
}
