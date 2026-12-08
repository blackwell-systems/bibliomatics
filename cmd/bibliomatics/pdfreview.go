package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
)

type cliPdfReviewOptions struct {
	manifest *string
	report   *string
	gate     *bool
}

func bindPdfReviewFlags(f *flag.FlagSet) cliPdfReviewOptions {
	return cliPdfReviewOptions{
		manifest: f.String("manifest", "", "review manifest JSON naming one entry's theme PDFs and the checks to run"),
		report:   f.String("report", "", "optional JSON output"),
		gate:     f.Bool("gate", false, "exit 1 when the review has findings (default: advisory)"),
	}
}

// reviewPDF reports mechanical review checks for one entry rendered in
// several themes. It is advisory unless --gate is given.
func reviewPDF(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("pdf-review", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindPdfReviewFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.manifest == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "pdf-review: --manifest required")
		return 2
	}
	m, err := pdfverify.ReadReviewManifest(*opts.manifest)
	if err != nil {
		return fail(errOut, "pdf-review", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	r, err := pdfverify.Review(ctx, m)
	if err != nil {
		return fail(errOut, "pdf-review", err)
	}
	if *opts.report != "" {
		if err = writeJSON(*opts.report, r); err != nil {
			return fail(errOut, "pdf-review", err)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(r); err != nil {
		return fail(errOut, "pdf-review", err)
	}
	mode := "advisory"
	if *opts.gate {
		mode = "gated"
	}
	fmt.Fprintf(errOut, "pdf-review: %d findings across %d themes (%s)\n", len(r.Findings), len(r.Themes), mode)
	if *opts.gate && !r.Passed {
		return 1
	}
	return 0
}
