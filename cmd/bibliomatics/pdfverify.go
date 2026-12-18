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

func verifyPDF(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("pdf-verify", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindPdfVerifyFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	input := cliOpts.input
	manifest := cliOpts.manifest
	report := cliOpts.report
	if *input == "" || *manifest == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "pdf-verify: --input and --manifest required")
		return 2
	}
	m, err := pdfverify.ReadManifest(*manifest)
	if err != nil {
		return fail(errOut, "pdf-verify", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var r pdfverify.Report
	err = withReceipt(errOut, "pdf-verify", cliOpts.receipts, func() (receipt.Key, error) {
		return receipt.NewKey("pdf-verify", m, map[string]string{"input": *input},
			[]string{"pdfinfo", "-v"}, []string{"pdftotext", "-v"}, []string{"pdffonts", "-v"}, []string{"qpdf", "--version"})
	}, &r, func() (err error) {
		r, err = pdfverify.Verify(ctx, *input, m)
		return err
	})
	if err != nil {
		return fail(errOut, "pdf-verify", err)
	}
	if *report != "" {
		if err = writeJSON(*report, r); err != nil {
			return fail(errOut, "pdf-verify", err)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(r); err != nil {
		return fail(errOut, "pdf-verify", err)
	}
	if !r.Passed {
		return 1
	}
	return 0
}

type cliPdfVerifyOptions struct {
	input    *string
	manifest *string
	report   *string
	receipts cliReceiptOptions
}

func bindPdfVerifyFlags(f *flag.FlagSet) cliPdfVerifyOptions {
	input := f.String("input", "", "trusted PDF")
	manifest := f.String("manifest", "", "verification expectations JSON")
	report := f.String("report", "", "optional JSON output")
	return cliPdfVerifyOptions{
		receipts: bindReceiptFlags(f),
		input:    input,
		manifest: manifest,
		report:   report,
	}
}
