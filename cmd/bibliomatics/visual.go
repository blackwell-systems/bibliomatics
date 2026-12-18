package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/blackwell-systems/bibliomatics/internal/cache"
	"github.com/blackwell-systems/bibliomatics/internal/receipt"
	"github.com/blackwell-systems/bibliomatics/internal/visual"
	"io"
)

func compareVisual(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("visual", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindVisualFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	reference := cliOpts.reference
	candidate := cliOpts.candidate
	dpi := cliOpts.dpi
	threshold := cliOpts.threshold
	allowed := cliOpts.allowed
	report := cliOpts.report
	if *reference == "" || *candidate == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "visual: --reference and --candidate required")
		return 2
	}
	o := visual.Options{DPI: *dpi, ChannelThreshold: *threshold, AllowedFraction: *allowed}
	if e := o.Validate(); e != nil {
		fmt.Fprintln(errOut, e)
		return 2
	}
	method := visual.Method(*cliOpts.method)
	if *cliOpts.workers < 1 || *cliOpts.workers > 16 {
		fmt.Fprintln(errOut, "visual: --workers must be between 1 and 16")
		return 2
	}
	admitAt, e := cache.ParseAdmitAt(*cliOpts.admitAt)
	if e != nil {
		fmt.Fprintln(errOut, "visual:", e)
		return 2
	}
	var pages []int
	if *cliOpts.pages != "" {
		if method != visual.MethodRanges {
			fmt.Fprintln(errOut, "visual: --pages needs the ranges method")
			return 2
		}
		if pages, e = visual.ReadPages(*cliOpts.pages); e != nil {
			fmt.Fprintln(errOut, "visual:", e)
			return 2
		}
		if pages == nil {
			pages = []int{}
		}
		fmt.Fprintf(errOut, "visual: targeted comparison of %d selected pages (development only; not evidence for a release or an approval)\n", len(pages))
	}
	var r visual.Report
	e = withReceipt(errOut, "visual", cliOpts.receipts, func() (receipt.Key, error) {
		return receipt.NewKey("visual", visualParams{Options: o, Method: method, Pages: pages},
			map[string]string{"reference": *reference, "candidate": *candidate}, []string{"pdftoppm", "-v"}, []string{"pdfinfo", "-v"})
	}, &r, func() (err error) {
		if method != visual.MethodRanges {
			r, err = visual.PDFsWith(context.Background(), *reference, *candidate, o, method)
			return err
		}
		var refs visual.ReferenceDigests
		if *cliOpts.referenceCache != "" {
			if refs, err = newReferenceDigests(*cliOpts.referenceCache, *reference, o.DPI, errOut); err != nil {
				return err
			}
		}
		r, err = visual.PDFsParallel(context.Background(), *reference, *candidate, o, refs,
			visual.Parallel{Workers: *cliOpts.workers, AdmitAt: admitAt, Logs: errOut, Pages: pages})
		return err
	})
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

type cliVisualOptions struct {
	reference *string
	candidate *string
	dpi       *int
	threshold *int
	allowed   *float64
	report    *string
	method    *string
	receipts  cliReceiptOptions
	// referenceCache keeps the reference's page digests across runs.
	referenceCache *string
	workers        *int
	admitAt        *string
	pages          *string
}

// visualParams is everything that shapes a visual report, for its receipt key.
type visualParams struct {
	Options visual.Options
	Method  visual.Method
	// Pages is the targeted selection: nil for a full comparison, so a
	// targeted key (even of no pages) never equals a full one.
	Pages []int
}

func bindVisualFlags(f *flag.FlagSet) cliVisualOptions {
	reference := f.String("reference", "", "reference PDF")
	candidate := f.String("candidate", "", "candidate PDF")
	dpi := f.Int("dpi", 96, "raster DPI")
	threshold := f.Int("channel-threshold", 0, "channel difference")
	allowed := f.Float64("allowed-changed-fraction", 0, "allowed changed-pixel fraction")
	report := f.String("report", "", "optional JSON output")
	method := f.String("method", string(visual.MethodRanges), "ranges (page ranges as PPM, compared byte by byte) or legacy (whole-document PNG); both give the same report")
	return cliVisualOptions{
		receipts:       bindReceiptFlags(f),
		referenceCache: f.String("reference-cache", "", "keep the reference's page raster digests in this directory, so pages the candidate reproduces need no reference raster (ranges method)"),
		method:         method,
		workers:        f.Int("workers", 2, "page ranges to rasterize and compare at once (ranges method); a second or later range starts only at or below --memory-admit-at host memory pressure"),
		pages: f.String("pages", "", "development only: compare only these pages (such as 5-12,40, or the JSON that units pages writes); "+
			"the report's scope is then targeted, which never counts as evidence for a release or an approval"),
		admitAt:   f.String("memory-admit-at", "normal", "highest host memory pressure (normal or warning) at which a second or later concurrent range starts; critical pressure never does"),
		reference: reference,
		candidate: candidate,
		dpi:       dpi,
		threshold: threshold,
		allowed:   allowed,
		report:    report,
	}
}
