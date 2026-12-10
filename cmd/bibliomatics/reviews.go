package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

type cliReviewsOptions struct {
	document *string
	sections *string
	root     *string
	config   *string
	reviews  *string
	findings *string
	report   *string
}

func bindReviewsFlags(f *flag.FlagSet, action string) cliReviewsOptions {
	opts := cliReviewsOptions{
		document: f.String("document", "", "document snapshot JSON at the revision in question"),
		sections: f.String("sections", "", "comma-separated section anchors"),
		root:     f.String("root", "", "book root, to hash files the sections depend on"),
		config:   f.String("config", "", "book configuration, relative to --root, for derived-asset rules, example scope and the example registry"),
	}
	if action == "status" {
		opts.reviews = f.String("reviews", "", "review registry JSON")
		opts.findings = f.String("findings", "", "findings registry JSON, for current finding status")
		opts.report = f.String("report", "", "optional JSON output")
	}
	return opts
}

// reviewsCommand emits section fingerprints for a review record and reports
// how recorded reviews relate to current content. It never writes the
// registry and never records acceptance.
func reviewsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "Usage: bibliomatics reviews fingerprint --document PATH --sections A,B [--root DIR --config PATH]\n       bibliomatics reviews status --document PATH --reviews PATH [--findings PATH] [--root DIR --config PATH] [--sections A,B] [--report PATH]\n       bibliomatics reviews dependencies --document PATH [--root DIR --config PATH] [--sections A,B]")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	if action != "fingerprint" && action != "status" && action != "dependencies" {
		fmt.Fprintln(errOut, "reviews: expected fingerprint, status or dependencies")
		return 2
	}
	f := flag.NewFlagSet("reviews "+action, flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindReviewsFlags(f, action)
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.document == "" || f.NArg() != 0 || (action == "fingerprint" && *opts.sections == "") || (action == "status" && *opts.reviews == "") {
		fmt.Fprintln(errOut, "reviews: --document plus --sections (fingerprint) or --reviews (status) required")
		return 2
	}
	d, err := document.Read(*opts.document)
	if err != nil {
		return fail(errOut, "reviews", err)
	}
	var fs validation.FileSystem
	var deps validation.DependencyInputs
	if *opts.root != "" {
		root, err := workspace.Open(*opts.root)
		if err != nil {
			return fail(errOut, "reviews", err)
		}
		fs = validation.RootFS{Root: root}
		if deps, err = dependencyInputs(root, *opts.config); err != nil {
			return fail(errOut, "reviews", err)
		}
	} else if *opts.config != "" {
		fmt.Fprintln(errOut, "reviews: --config requires --root")
		return 2
	}
	inputs := validation.ResolveSectionInputs(d, deps, fs)
	requested := []string{}
	if *opts.sections != "" {
		for _, a := range strings.Split(*opts.sections, ",") {
			requested = append(requested, strings.TrimSpace(a))
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	switch action {
	case "fingerprint":
		return reviewFingerprint(d, requested, inputs, enc, errOut)
	case "dependencies":
		return reviewDependencies(requested, inputs, enc, errOut)
	}
	data, err := os.ReadFile(*opts.reviews)
	if err != nil {
		return fail(errOut, "reviews", err)
	}
	rows, err := validation.DecodeReviews(data)
	if err != nil {
		return fail(errOut, "reviews", err)
	}
	status := map[string]string{}
	var known func(string) bool
	if *opts.findings != "" {
		b, err := os.ReadFile(*opts.findings)
		if err != nil {
			return fail(errOut, "reviews", err)
		}
		var findings []validation.EditorialEntry
		if err = json.Unmarshal(b, &findings); err != nil || findings == nil {
			return fail(errOut, "reviews", fmt.Errorf("findings registry must contain a row array: %v", err))
		}
		for _, f := range findings {
			status[f.ID] = f.Status
		}
		known = func(id string) bool { _, ok := status[id]; return ok }
	}
	sections, anchors := map[string]bool{}, map[string]bool{}
	for _, c := range d.SectionContents() {
		sections[c.Anchor] = true
	}
	for _, a := range d.Anchors() {
		anchors[a] = true
	}
	if issues := validation.ReviewIssues(rows, func(a string) bool { return anchors[a] }, func(a string) bool { return sections[a] }, known); len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintf(errOut, "%s: %s\n", issue.Where, issue.Message)
		}
		return 1
	}
	report := validation.ReviewFreshness(d, rows, status, inputs, requested)
	report.DocumentFingerprint = inventory.DocumentFingerprint(d)
	if *opts.report != "" {
		if err = writeJSON(*opts.report, report); err != nil {
			return fail(errOut, "reviews", err)
		}
	}
	if err = enc.Encode(report); err != nil {
		return fail(errOut, "reviews", err)
	}
	return 0
}

// reviewFingerprint prints the sections and dependency digests to copy into
// a review record. Dependencies are hashed only with --root; any that cannot
// be hashed or resolved are listed and the command fails, so a record is
// never silently incomplete.
func reviewFingerprint(d document.Document, requested []string, inputs validation.SectionInputs, enc *json.Encoder, errOut io.Writer) int {
	current := map[string]document.SectionContent{}
	for _, c := range d.SectionContents() {
		current[c.Anchor] = c
	}
	out := struct {
		Sections []validation.ReviewSection `json:"sections"`
		Assets   []validation.ReviewAsset   `json:"assets"`
	}{[]validation.ReviewSection{}, []validation.ReviewAsset{}}
	seen := map[string]bool{}
	problems := 0
	for _, a := range requested {
		c, ok := current[a]
		if !ok || seen[a] {
			return fail(errOut, "reviews", fmt.Errorf("not a section anchor in this snapshot, or repeated: %s", a))
		}
		seen[a] = true
		if strings.HasPrefix(a, "_") {
			fmt.Fprintf(errOut, "reviews: %s is a title-derived ID; it changes with the title and can name a different section in another entry, so prefer an explicit anchor\n", a)
		}
		out.Sections = append(out.Sections, validation.ReviewSection{Anchor: a, Version: c.Version, SHA256: c.Digest})
		for _, u := range inputs.Unresolved {
			if u.Anchor == a {
				problems++
				fmt.Fprintf(errOut, "reviews: %s depends on %s, which cannot be resolved (%s); freshness will be unknown\n", a, u.File, u.Reason)
			}
		}
		for _, dep := range inputs.Dependencies[a] {
			if seen["dep:"+dep.Path] {
				continue
			}
			seen["dep:"+dep.Path] = true
			sum, ok := "", false
			if inputs.Digest != nil {
				sum, ok = inputs.Digest(dep.Path)
			}
			if !ok {
				problems++
				fmt.Fprintf(errOut, "reviews: %s depends on %s, not hashed (pass --root, or the file is unreadable); freshness will be unknown\n", a, dep.Path)
				continue
			}
			out.Assets = append(out.Assets, validation.ReviewAsset{Path: dep.Path, SHA256: sum})
		}
	}
	sort.Slice(out.Assets, func(i, j int) bool { return out.Assets[i].Path < out.Assets[j].Path })
	if err := enc.Encode(out); err != nil {
		return fail(errOut, "reviews", err)
	}
	if problems > 0 {
		return 1
	}
	return 0
}

// reviewDependencies lists what each section depends on, and every shown or
// included file that cannot be resolved, so the mapping can be inspected.
func reviewDependencies(requested []string, inputs validation.SectionInputs, enc *json.Encoder, errOut io.Writer) int {
	out := struct {
		Sections   map[string][]validation.Dependency `json:"sections"`
		Unresolved []validation.UnresolvedDependency  `json:"unresolved"`
	}{map[string][]validation.Dependency{}, inputs.Unresolved}
	if len(requested) == 0 {
		out.Sections = inputs.Dependencies
	} else {
		for _, a := range requested {
			out.Sections[a] = inputs.Dependencies[a]
		}
	}
	if err := enc.Encode(out); err != nil {
		return fail(errOut, "reviews", err)
	}
	if len(inputs.Unresolved) > 0 {
		fmt.Fprintf(errOut, "reviews: %d shown or included files cannot be resolved\n", len(inputs.Unresolved))
	}
	return 0
}
