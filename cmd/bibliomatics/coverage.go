package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/goinventory"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
)

func coverageBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("coverage", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindCoverageFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	input := opts.input
	plan := opts.plan
	doc := opts.doc
	report := opts.report
	release := opts.release
	if *input == "" || *plan == "" || *doc == "" || *report == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "coverage: --inventory, --plan, --document and --report required")
		return 2
	}
	v, err := inventory.ReadInventory(*input)
	if err != nil {
		return fail(errOut, "coverage", err)
	}
	p, err := inventory.ReadPlan(*plan)
	if err != nil {
		return fail(errOut, "coverage", err)
	}
	d, err := document.Read(*doc)
	if err != nil {
		return fail(errOut, "coverage", err)
	}
	r := inventory.Reconcile(v, p, d)
	if err = writeJSON(*report, r); err != nil {
		return fail(errOut, "coverage", err)
	}
	for _, s := range r.Errors {
		fmt.Fprintln(errOut, s)
	}
	fmt.Fprintf(out, "coverage: %d total, %d complete, %d excluded, %d unplanned\n", r.Total, r.States["complete"], r.States["excluded"], r.Unplanned)
	if len(r.Errors) != 0 || (*release && !r.Complete) {
		return 1
	}
	return 0
}

func inventoryBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("inventory", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindInventoryFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	input := opts.input
	output := opts.output
	packages := *opts.packages
	if f.NArg() != 0 || (*input == "" && len(packages) == 0) || (*input != "" && (len(packages) != 0 || *output != "")) {
		fmt.Fprintln(errOut, "inventory: use --input or --go-package (repeatable) with optional --output")
		return 2
	}
	if len(packages) != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		v, err := goinventory.Generate(ctx, packages)
		if err != nil {
			return fail(errOut, "inventory", err)
		}
		if *output != "" {
			if err = writeJSON(*output, v); err != nil {
				return fail(errOut, "inventory", err)
			}
		} else {
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			if err = enc.Encode(v); err != nil {
				return fail(errOut, "inventory", err)
			}
		}
		return 0
	}
	v, err := inventory.ReadInventory(*input)
	if err != nil {
		return fail(errOut, "inventory", err)
	}
	sort.Slice(v.Symbols, func(i, j int) bool { return v.Symbols[i].ID < v.Symbols[j].ID })
	type entry struct {
		inventory.Symbol
		Fingerprint string `json:"fingerprint"`
	}
	rows := make([]entry, 0, len(v.Symbols))
	for _, s := range v.Symbols {
		rows = append(rows, entry{s, inventory.Fingerprint(v.Scope, s)})
	}
	result := struct {
		Scope inventory.Scope `json:"scope"`
		Rows  []entry         `json:"rows"`
	}{v.Scope, rows}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(result); err != nil {
		return fail(errOut, "inventory", err)
	}
	return 0
}

type cliInventoryOptions struct {
	input    *string
	output   *string
	packages *values
}

func bindInventoryFlags(f *flag.FlagSet) cliInventoryOptions {
	input := f.String("input", "", "versioned API inventory JSON")
	output := f.String("output", "", "generated inventory destination")
	var packages values
	f.Var(&packages, "go-package", "explicit installed standard-library package (repeatable)")
	return cliInventoryOptions{
		input:    input,
		output:   output,
		packages: &packages,
	}
}

type cliCoverageOptions struct {
	input   *string
	plan    *string
	doc     *string
	report  *string
	release *bool
}

func bindCoverageFlags(f *flag.FlagSet) cliCoverageOptions {
	input := f.String("inventory", "", "versioned API inventory JSON")
	plan := f.String("plan", "", "editorial coverage plan JSON")
	doc := f.String("document", "", "parsed document JSON")
	report := f.String("report", "", "coverage report JSON")
	release := f.Bool("release", false, "require every API complete or excluded")
	return cliCoverageOptions{
		input:   input,
		plan:    plan,
		doc:     doc,
		report:  report,
		release: release,
	}
}
