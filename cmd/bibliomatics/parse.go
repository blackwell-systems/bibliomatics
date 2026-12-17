package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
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
	snapshots, err := opts.snapshots.open()
	if err != nil {
		fmt.Fprintln(errOut, "parse:", err)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var d document.Document
	if snapshots != nil {
		var use asciidoc.SnapshotUse
		d, use, err = snapshots.Parse(ctx, *root, *entry, *image, attrs)
		reportSnapshotUses(errOut, []asciidoc.SnapshotUse{use})
	} else {
		d, err = asciidoc.Parse(ctx, *root, *entry, *image, attrs)
	}
	if err != nil {
		return fail(errOut, "parse", err)
	}
	if *opts.planned != "" {
		ws, err := workspace.Open(*root)
		if err != nil {
			return fail(errOut, "parse", err)
		}
		p, err := ws.Resolve("", *opts.planned)
		if err != nil || !workspace.Regular(p) {
			return fail(errOut, "parse", fmt.Errorf("missing or unsafe destination plan"))
		}
		plan, err := document.ReadDestinationPlan(p)
		if err != nil {
			return fail(errOut, "parse", err)
		}
		plan.Apply(&d)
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
	return reportParseFindings(errOut, d)
}

// reportParseFindings prints structural findings that make parse fail, so a
// nonzero exit always explains itself. Parser diagnostics recorded in the
// snapshot remain Asciidoctor's own messages.
func reportParseFindings(errOut io.Writer, d document.Document) int {
	findings := d.Findings()
	if len(findings) == 0 {
		return 0
	}
	for _, finding := range findings {
		fmt.Fprintln(errOut, finding)
	}
	fmt.Fprintf(errOut, "parse: %d findings; snapshot written for inspection\n", len(findings))
	return 1
}

type cliParseOptions struct {
	root      *string
	entry     *string
	image     *string
	report    *string
	attrs     *values
	planned   *string
	snapshots snapshotFlags
}

func bindParseFlags(f *flag.FlagSet) cliParseOptions {
	root := f.String("root", ".", "trusted book checkout")
	entry := f.String("entry", "", "root-relative manuscript entry")
	image := f.String("image", "", "trusted local parser image")
	report := f.String("output", "", "optional document JSON file")
	var attrs values
	f.Var(&attrs, "attribute", "parser attribute (repeatable)")
	return cliParseOptions{
		root:      root,
		entry:     entry,
		image:     image,
		report:    report,
		attrs:     &attrs,
		planned:   f.String("planned-destinations", "", "root-relative planned destination JSON"),
		snapshots: bindSnapshotFlags(f),
	}
}
