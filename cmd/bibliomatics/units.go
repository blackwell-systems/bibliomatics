package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/units"
)

const unitsUsage = `Usage: bibliomatics units check --config PATH [--report PATH]`

func unitsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, unitsUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	if args[0] != "check" {
		fmt.Fprintln(errOut, "units: expected check")
		return 2
	}
	f := flag.NewFlagSet("units check", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindUnitsFlags(f, "check")
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.config == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "units: --config required")
		return 2
	}
	config, err := units.ReadConfig(*opts.config)
	if err != nil {
		fmt.Fprintf(errOut, "units: %v\n", err)
		return 2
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
	config *string
	report *string
}

func bindUnitsFlags(f *flag.FlagSet, _ string) cliUnitsOptions {
	return cliUnitsOptions{
		config: f.String("config", "", "trusted units configuration (JSON)"),
		report: f.String("report", "", "also write the contract report to this file"),
	}
}
