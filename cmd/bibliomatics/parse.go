package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
)

func parseBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("parse", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindParseFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	root := opts.root
	entry := opts.entry
	image := opts.image
	report := opts.report
	attrs := *opts.attrs
	if *entry == "" || *image == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "parse: --entry and --image required")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	d, err := asciidoc.Parse(ctx, *root, *entry, *image, attrs)
	if err != nil {
		return fail(errOut, "parse", err)
	}
	if *report != "" {
		if err := writeJSON(*report, d); err != nil {
			return fail(errOut, "parse", err)
		}
	} else {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(d); err != nil {
			return fail(errOut, "parse", err)
		}
	}
	if len(d.Findings()) != 0 {
		return 1
	}
	return 0
}

type cliParseOptions struct {
	root   *string
	entry  *string
	image  *string
	report *string
	attrs  *values
}

func bindParseFlags(f *flag.FlagSet) cliParseOptions {
	root := f.String("root", ".", "trusted book checkout")
	entry := f.String("entry", "", "root-relative manuscript entry")
	image := f.String("image", "", "trusted local parser image")
	report := f.String("output", "", "optional document JSON file")
	var attrs values
	f.Var(&attrs, "attribute", "parser attribute (repeatable)")
	return cliParseOptions{
		root:   root,
		entry:  entry,
		image:  image,
		report: report,
		attrs:  &attrs,
	}
}
