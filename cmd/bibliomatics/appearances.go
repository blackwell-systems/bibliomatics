package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
	"github.com/blackwell-systems/bibliomatics/internal/cache"
)

const appearancesUsage = `Usage: bibliomatics appearances check --config PATH [--report PATH]
       bibliomatics appearances render --config PATH --manifest PATH [--no-fallback] [--release]
                                       [--gate-workers N] [--memory-admit-at normal|warning]
       bibliomatics appearances verify --config PATH --manifest PATH [--report PATH] [--release]`

func appearancesCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, appearancesUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	if action != "check" && action != "render" && action != "verify" {
		fmt.Fprintln(errOut, "appearances: expected check, render or verify")
		return 2
	}
	f := flag.NewFlagSet("appearances "+action, flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindAppearancesFlags(f, action)
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.config == "" || f.NArg() != 0 || (action != "check" && *opts.manifest == "") {
		fmt.Fprintln(errOut, "appearances: --config required (and --manifest for render and verify)")
		return 2
	}
	var workers int
	var admitAt cache.PressureLevel
	if action == "render" {
		workers = *opts.gates
		if flagSet(f, "compare-workers") && !flagSet(f, "gate-workers") {
			// --compare-workers is the former name of --gate-workers.
			workers = *opts.compare
		}
		if workers < 1 || workers > 16 {
			fmt.Fprintln(errOut, "appearances: --gate-workers must be between 1 and 16")
			return 2
		}
		var err error
		if admitAt, err = cache.ParseAdmitAt(*opts.admitAt); err != nil {
			fmt.Fprintln(errOut, "appearances: --memory-admit-at must be normal or warning")
			return 2
		}
	}
	config, err := appearance.ReadConfig(*opts.config)
	if err != nil {
		fmt.Fprintf(errOut, "appearances: %v\n", err)
		return 2
	}
	if action == "check" {
		report, err := appearance.Check(config)
		if err != nil {
			fmt.Fprintf(errOut, "appearances: %v\n", err)
			return 2
		}
		if *opts.report != "" {
			if err := writeJSON(*opts.report, report); err != nil {
				fmt.Fprintf(errOut, "appearances: %v\n", err)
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
	if action == "verify" {
		report, err := appearance.Verify(config, *opts.manifest, *opts.release)
		if err != nil {
			fmt.Fprintf(errOut, "appearances: %v\n", err)
			return 2
		}
		if *opts.report != "" {
			if err := writeJSON(*opts.report, report); err != nil {
				fmt.Fprintf(errOut, "appearances: %v\n", err)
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
	// The driver's browser runs in its own process group, so a terminal
	// interrupt or a scheduler's SIGTERM reaches it only through this
	// context.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	manifest, err := appearance.Render(ctx, config, appearance.Options{
		NoFallback: *opts.noFallback, Release: *opts.release, Log: errOut, GateWorkers: workers, AdmitAt: admitAt})
	if err != nil {
		fmt.Fprintf(errOut, "appearances: %v\n", err)
		return 2
	}
	if err := writeJSON(*opts.manifest, manifest); err != nil {
		fmt.Fprintf(errOut, "appearances: %v\n", err)
		return 2
	}
	if code := encodeIndented(out, errOut, manifest); code != 0 {
		return code
	}
	if !manifest.Passed {
		return 1
	}
	return 0
}

func encodeIndented(out, errOut io.Writer, v any) int {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(errOut, "appearances: %v\n", err)
		return 2
	}
	return 0
}

type cliAppearancesOptions struct {
	config     *string
	report     *string
	manifest   *string
	noFallback *bool
	release    *bool
	compare    *int
	gates      *int
	admitAt    *string
}

// flagSet reports whether the named flag was given on the command line.
func flagSet(f *flag.FlagSet, name string) bool {
	set := false
	f.Visit(func(fl *flag.Flag) { set = set || fl.Name == name })
	return set
}

func bindAppearancesFlags(f *flag.FlagSet, action string) cliAppearancesOptions {
	o := cliAppearancesOptions{config: f.String("config", "", "trusted appearances configuration (JSON)")}
	if action == "check" {
		o.report = f.String("report", "", "also write the contract report to this file")
		return o
	}
	if action == "verify" {
		o.manifest = f.String("manifest", "", "render manifest to re-check")
		o.report = f.String("report", "", "also write the verification report to this file")
		o.release = f.Bool("release", false, "release profile: refuse a draft-untagged manifest")
		return o
	}
	o.manifest = f.String("manifest", "", "write the render manifest to this file")
	o.noFallback = f.Bool("no-fallback", false, "fail instead of rendering refused appearances separately")
	o.gates = f.Int("gate-workers", appearance.DefaultGateWorkers,
		"verification gates (preflight, edition comparison) of different appearances to run at once, each PDF tool processes, never a browser; a second or later gate starts only at or below --memory-admit-at host memory pressure")
	o.compare = f.Int("compare-workers", appearance.DefaultGateWorkers, "former name of --gate-workers")
	o.admitAt = f.String("memory-admit-at", "normal", "highest host memory pressure (normal or warning) at which a second or later concurrent gate starts; critical pressure never does")
	o.release = f.Bool("release", false, "release profile: refuse draft-untagged output")
	return o
}
