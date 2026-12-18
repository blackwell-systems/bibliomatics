package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/blackwell-systems/bibliomatics/internal/units"
)

const unitsUsage = `Usage: bibliomatics units check --config PATH [--report PATH]
       bibliomatics units render --config PATH --manifest PATH   (research preview)
       bibliomatics units verify --config PATH --manifest PATH [--report PATH]
       bibliomatics units pages --manifest PATH [--previous PATH] [--appearance NAME] [--out PATH]   (development)`

func unitsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, unitsUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	if action == "pages" {
		return unitsPages(args[1:], out, errOut)
	}
	if action != "check" && action != "render" && action != "verify" {
		fmt.Fprintln(errOut, "units: expected check, render, verify or pages")
		return 2
	}
	f := flag.NewFlagSet("units "+action, flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindUnitsFlags(f, action)
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.config == "" || f.NArg() != 0 || (action != "check" && *opts.manifest == "") {
		fmt.Fprintln(errOut, "units: --config required (and --manifest for render and verify)")
		return 2
	}
	config, err := units.ReadConfig(*opts.config)
	if err != nil {
		fmt.Fprintf(errOut, "units: %v\n", err)
		return 2
	}
	switch action {
	case "render":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		manifest, err := units.Render(ctx, config, *opts.manifest, errOut)
		if manifest != nil {
			if code := encodeIndented(out, errOut, manifest); code != 0 {
				return code
			}
		}
		if err != nil {
			fmt.Fprintf(errOut, "units: %v\n", err)
			return 1
		}
		return 0
	case "verify":
		report, err := units.Verify(config, *opts.manifest)
		if err != nil {
			fmt.Fprintf(errOut, "units: %v\n", err)
			return 2
		}
		if *opts.report != "" {
			if err := writeJSON(*opts.report, report); err != nil {
				fmt.Fprintf(errOut, "units: %v\n", err)
				return 2
			}
		}
		if code := encodeIndented(out, errOut, report); code != 0 {
			return code
		}
		if !report.Passed {
			return 1
		}
		return 0
	}
	report, err := units.Check(config)
	if err != nil {
		fmt.Fprintf(errOut, "units: %v\n", err)
		return 2
	}
	if *opts.report != "" {
		if err := writeJSON(*opts.report, report); err != nil {
			fmt.Fprintf(errOut, "units: %v\n", err)
			return 2
		}
	}
	if code := encodeIndented(out, errOut, report); code != 0 {
		return code
	}
	if !report.Passed {
		return 1
	}
	return 0
}

type cliUnitsOptions struct {
	config   *string
	report   *string
	manifest *string
}

func bindUnitsFlags(f *flag.FlagSet, action string) cliUnitsOptions {
	o := cliUnitsOptions{config: f.String("config", "", "trusted units configuration (JSON)")}
	switch action {
	case "check":
		o.report = f.String("report", "", "also write the contract report to this file")
	case "render":
		o.manifest = f.String("manifest", "", "write the render manifest to this file")
	case "verify":
		o.manifest = f.String("manifest", "", "render manifest to re-check")
		o.report = f.String("report", "", "also write the verification report to this file")
	}
	return o
}

// unitsPages writes the targeted page selection of a units build against a
// previous passing build (#54 item 6): the pages to give visual --pages
// during development. Never evidence for a release or an approval.
func unitsPages(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("units pages", flag.ContinueOnError)
	f.SetOutput(errOut)
	manifest := f.String("manifest", "", "the units render manifest of the build to verify")
	previous := f.String("previous", "", "the manifest of the last fully verified, passing build (without it every page is targeted)")
	appearance := f.String("appearance", "", "an appearance's output instead of the primary output")
	outPath := f.String("out", "", "also write the page selection to this file")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *manifest == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "units pages: --manifest required")
		return 2
	}
	cur, sum, err := units.ReadManifest(*manifest)
	if err != nil {
		fmt.Fprintf(errOut, "units pages: %v\n", err)
		return 2
	}
	var prev *units.Manifest
	var prevSum string
	if *previous != "" {
		if prev, prevSum, err = units.ReadManifest(*previous); err != nil {
			fmt.Fprintf(errOut, "units pages: %v\n", err)
			return 2
		}
	}
	set, err := units.TargetedPages(cur, prev, *appearance)
	if err != nil {
		fmt.Fprintf(errOut, "units pages: %v\n", err)
		return 2
	}
	set.ManifestSHA256, set.PreviousManifestSHA256 = sum, prevSum
	if *outPath != "" {
		if err := writeJSON(*outPath, set); err != nil {
			fmt.Fprintf(errOut, "units pages: %v\n", err)
			return 2
		}
	}
	fmt.Fprintf(errOut, "units pages: %d of %d pages targeted (development only)\n", len(set.Pages), set.TotalPages)
	return encodeIndented(out, errOut, set)
}
