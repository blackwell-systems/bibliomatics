package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/evidence"
	"github.com/blackwell-systems/bibliomatics/internal/quality"
	"github.com/blackwell-systems/bibliomatics/internal/service"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func summarizeQuality(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("quality", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindQualityFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	dir := cliOpts.dir
	rootName := cliOpts.rootName
	plan := cliOpts.plan
	run := cliOpts.run
	j := cliOpts.j
	h := cliOpts.h
	if *j == "" || *h == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "quality: --json and --html required")
		return 2
	}
	var r quality.Report
	var e error
	bound := *plan != "" || *run != ""
	if bound {
		if *plan == "" || *run == "" || *dir != "build" {
			fmt.Fprintln(errOut, "quality: use both evidence-plan and evidence-run without build-dir")
			return 2
		}
		root, err := workspace.Open(*rootName)
		if err != nil {
			return fail(errOut, "quality", err)
		}
		if err = evidence.ValidateReportOutputs(root, *plan, *run, *j, *h); err != nil {
			return fail(errOut, "quality", err)
		}
		inspection, err := service.NewInspection(root, *plan, *run)
		if err != nil {
			return fail(errOut, "quality", err)
		}
		r, e = inspection.QualitySummary(context.Background())
	} else {
		r, e = quality.Summarize(*dir)
	}
	if e != nil {
		return fail(errOut, "quality", e)
	}
	var b bytes.Buffer
	if e = quality.RenderHTML(&b, r); e != nil {
		return fail(errOut, "quality", e)
	}
	if e = writeJSON(*j, r); e != nil {
		return fail(errOut, "quality", e)
	}
	if e = writeFile(*h, b.Bytes()); e != nil {
		return fail(errOut, "quality", e)
	}
	if bound && r.Evidence.Status != "current" {
		return 1
	}
	return 0
}

type cliQualityOptions struct {
	dir      *string
	rootName *string
	plan     *string
	run      *string
	j        *string
	h        *string
}

func bindQualityFlags(f *flag.FlagSet) cliQualityOptions {
	dir := f.String("build-dir", "build", "unbound report directory")
	rootName := f.String("evidence-root", ".", "trusted workspace root for bound summary")
	plan := f.String("evidence-plan", "", "root-relative evidence plan")
	run := f.String("evidence-run", "", "root-relative evidence run directory")
	j := f.String("json", "", "JSON output")
	h := f.String("html", "", "HTML output")
	return cliQualityOptions{
		dir:      dir,
		rootName: rootName,
		plan:     plan,
		run:      run,
		j:        j,
		h:        h,
	}
}
