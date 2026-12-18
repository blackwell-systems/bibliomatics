package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
	"github.com/blackwell-systems/bibliomatics/internal/receipt"
)

func comparePDF(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("pdf-compare", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindPdfCompareFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	reference := cliOpts.reference
	candidate := cliOpts.candidate
	mode := cliOpts.mode
	report := cliOpts.report
	if *reference == "" || *candidate == "" || (*mode != "edition" && *mode != "bytes") || f.NArg() != 0 {
		fmt.Fprintln(errOut, "pdf-compare: --reference, --candidate and --mode edition|bytes required")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var r pdfverify.Comparison
	err := withReceipt(errOut, "pdf-compare", cliOpts.receipts, func() (receipt.Key, error) {
		return receipt.NewKey("pdf-compare", pdfCompareParams{Mode: *mode},
			map[string]string{"reference": *reference, "candidate": *candidate},
			[]string{"pdfinfo", "-v"}, []string{"pdftotext", "-v"}, []string{"qpdf", "--version"})
	}, &r, func() (err error) {
		if *cliOpts.referenceCache != "" && *mode == "edition" {
			r, err = cachedEditionCompare(ctx, *cliOpts.referenceCache, *reference, *candidate, errOut)
			return err
		}
		r, err = pdfverify.Compare(ctx, *reference, *candidate, *mode)
		return err
	})
	if err != nil {
		return fail(errOut, "pdf-compare", err)
	}
	if *report != "" {
		if err = writeJSON(*report, r); err != nil {
			return fail(errOut, "pdf-compare", err)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(r); err != nil {
		return fail(errOut, "pdf-compare", err)
	}
	if !r.Passed {
		return 1
	}
	return 0
}

type cliPdfCompareOptions struct {
	reference *string
	candidate *string
	mode      *string
	report    *string
	receipts  cliReceiptOptions
	// referenceCache keeps the reference's edition snapshot across runs.
	referenceCache *string
}

// pdfCompareParams is everything that shapes a comparison, for its receipt key.
type pdfCompareParams struct {
	Mode string
}

func bindPdfCompareFlags(f *flag.FlagSet) cliPdfCompareOptions {
	reference := f.String("reference", "", "trusted reference PDF")
	candidate := f.String("candidate", "", "distinct trusted candidate PDF")
	mode := f.String("mode", "", "edition or bytes")
	report := f.String("report", "", "optional JSON report")
	return cliPdfCompareOptions{
		receipts:       bindReceiptFlags(f),
		referenceCache: f.String("reference-cache", "", "keep the reference's edition snapshot (text, destinations, outline, catalog) in this directory (edition mode)"),
		reference:      reference,
		candidate:      candidate,
		mode:           mode,
		report:         report,
	}
}
