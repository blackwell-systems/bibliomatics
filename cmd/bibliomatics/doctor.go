package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
)

type cliDoctorOptions struct {
	parserImage *string
	report      *string
}

func bindDoctorFlags(f *flag.FlagSet) cliDoctorOptions {
	return cliDoctorOptions{
		parserImage: f.String("parser-image", "", "optional trusted local parser image for synthetic mount probe"),
		report:      f.String("report", "", "optional JSON report"),
	}
}

func doctorCommand(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("doctor", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindDoctorFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 {
		fmt.Fprintln(errOut, "doctor: unexpected positional arguments")
		return 2
	}
	r := asciidoc.Doctor(context.Background(), *opts.parserImage)
	if *opts.report != "" {
		if err := writeJSON(*opts.report, r); err != nil {
			return fail(errOut, "doctor", err)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return fail(errOut, "doctor", err)
	}
	for _, c := range r.Checks {
		if c.Status == "failed" {
			fmt.Fprintf(errOut, "doctor: %s: %s; %s\n", c.Name, c.Detail, c.Fix)
		}
	}
	if !r.Passed {
		return 1
	}
	return 0
}
