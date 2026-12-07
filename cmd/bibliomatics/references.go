package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
)

type cliReferencesOptions struct {
	input            *string
	planned          *string
	target           *string
	class            *string
	owner            *string
	unassigned       *bool
	report           *string
	baseline         *string
	failOnRegression *bool
}

func bindReferencesFlags(f *flag.FlagSet) cliReferencesOptions {
	return cliReferencesOptions{
		input:            f.String("input", "", "parser-backed document snapshot JSON"),
		planned:          f.String("planned-destinations", "", "optional destination plan to apply to a snapshot that records none"),
		target:           f.String("target", "", "list only this exact target ID (totals remain complete)"),
		class:            f.String("class", "", "list only this class: resolved, pending, unresolved, interdocument or unclassified"),
		owner:            f.String("owner", "", "list only targets whose declared owner has this ID (destination plan schema 2)"),
		unassigned:       f.Bool("unassigned", false, "list only declared targets without an owner"),
		report:           f.String("report", "", "also write the reference report JSON to this file"),
		baseline:         f.String("baseline", "", "unfiltered prior reference report; emit a comparison instead of the report"),
		failOnRegression: f.Bool("fail-on-regression", false, "exit 1 when the comparison contains regressed targets (requires --baseline)"),
	}
}

// references projects cross-reference events per destination from a document
// snapshot and optionally compares the result with a prior report. It reads
// local files only and never changes release gating, which remains in check.
func referencesCommand(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("references", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindReferencesFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.input == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "references: --input required; unexpected positional arguments are not allowed")
		return 2
	}
	if *opts.failOnRegression && *opts.baseline == "" {
		fmt.Fprintln(errOut, "references: --fail-on-regression requires --baseline")
		return 2
	}
	d, err := document.Read(*opts.input)
	if err != nil {
		return fail(errOut, "references", err)
	}
	if *opts.planned != "" {
		if len(d.PlannedDestinations) != 0 {
			return fail(errOut, "references", fmt.Errorf("snapshot already records planned destinations; omit --planned-destinations"))
		}
		b, err := os.ReadFile(*opts.planned)
		if err != nil {
			return fail(errOut, "references", err)
		}
		plan, err := document.DecodeDestinationPlan(b)
		if err != nil {
			return fail(errOut, "references", err)
		}
		plan.Apply(&d)
	}
	full, err := d.References(document.ReferenceIdentity{Kind: "document", Digest: inventory.DocumentFingerprint(d)})
	if err != nil {
		return fail(errOut, "references", err)
	}
	report, err := full.Select(document.ReferenceFilter{Target: *opts.target, Class: *opts.class, Owner: *opts.owner, Unassigned: *opts.unassigned})
	if err != nil {
		return fail(errOut, "references", err)
	}
	if *opts.report != "" {
		if err := writeJSON(*opts.report, report); err != nil {
			return fail(errOut, "references", err)
		}
	}
	var result any = report
	regressed := 0
	if *opts.baseline != "" {
		b, err := os.ReadFile(*opts.baseline)
		if err != nil {
			return fail(errOut, "references", fmt.Errorf("baseline: %w", err))
		}
		before, err := document.DecodeReferenceReport(b)
		if err != nil {
			return fail(errOut, "references", fmt.Errorf("baseline: %w", err))
		}
		c, err := document.CompareReferences(before, full)
		if err != nil {
			return fail(errOut, "references", err)
		}
		result, regressed = c, c.Transitions[document.TransitionRegressed]
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		return fail(errOut, "references", err)
	}
	if *opts.failOnRegression && regressed > 0 {
		fmt.Fprintf(errOut, "references: %d regressed targets\n", regressed)
		return 1
	}
	return 0
}
