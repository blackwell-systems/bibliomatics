package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/pdfverify"
)

func verifyPDF(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("pdf-verify", flag.ContinueOnError)
	f.SetOutput(errOut)
	input := f.String("input", "", "trusted PDF")
	manifest := f.String("manifest", "", "verification expectations JSON")
	report := f.String("report", "", "optional JSON output")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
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
	r, err := pdfverify.Verify(ctx, *input, m)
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
