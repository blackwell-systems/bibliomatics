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
       bibliomatics units verify --config PATH --manifest PATH [--report PATH]`

func unitsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, unitsUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	if action != "check" && action != "render" && action != "verify" {
		fmt.Fprintln(errOut, "units: expected check, render or verify")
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
