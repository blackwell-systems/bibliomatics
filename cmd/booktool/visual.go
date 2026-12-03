package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/blackwell-systems/technical-book-toolkit/internal/visual"
	"io"
)

func compareVisual(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("visual", flag.ContinueOnError)
	f.SetOutput(errOut)
	reference := f.String("reference", "", "reference PDF")
	candidate := f.String("candidate", "", "candidate PDF")
	dpi := f.Int("dpi", 96, "raster DPI")
	threshold := f.Int("channel-threshold", 0, "channel difference")
	allowed := f.Float64("allowed-changed-fraction", 0, "allowed changed-pixel fraction")
	report := f.String("report", "", "optional JSON output")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *reference == "" || *candidate == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "visual: --reference and --candidate required")
		return 2
	}
	o := visual.Options{DPI: *dpi, ChannelThreshold: *threshold, AllowedFraction: *allowed}
	if e := o.Validate(); e != nil {
		fmt.Fprintln(errOut, e)
		return 2
	}
	r, e := visual.PDFs(context.Background(), *reference, *candidate, o)
	if e != nil {
		return fail(errOut, "visual", e)
	}
	if *report != "" {
		if e = writeJSON(*report, r); e != nil {
			return fail(errOut, "visual", e)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(r); e != nil {
		return fail(errOut, "visual", e)
	}
	if !r.Passed {
		return 1
	}
	return 0
}
