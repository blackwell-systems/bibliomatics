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

func comparePDF(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("pdf-compare", flag.ContinueOnError)
	f.SetOutput(errOut)
	reference := f.String("reference", "", "trusted reference PDF")
	candidate := f.String("candidate", "", "distinct trusted candidate PDF")
	mode := f.String("mode", "", "edition or bytes")
	report := f.String("report", "", "optional JSON report")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *reference == "" || *candidate == "" || (*mode != "edition" && *mode != "bytes") || f.NArg() != 0 {
		fmt.Fprintln(errOut, "pdf-compare: --reference, --candidate and --mode edition|bytes required")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	r, err := pdfverify.Compare(ctx, *reference, *candidate, *mode)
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
