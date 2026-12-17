package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
	"io"
)

func checkBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("check", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindCheckFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	rootName := opts.rootName
	configName := opts.configName
	parserImage := opts.parserImage
	parserAttrs := *opts.parserAttrs
	execute := opts.execute
	release := opts.release
	report := opts.report
	editorialReport := opts.editorialReport
	dependencyReport := opts.dependencyReport
	baseline := opts.baseline
	writeBaseline := opts.writeBaseline
	changed := *opts.changed
	if f.NArg() != 0 || (*baseline != "" && *writeBaseline != "") || (*release && *writeBaseline != "") {
		fmt.Fprintln(errOut, "check: conflicting or unexpected arguments")
		return 2
	}
	// Release checks and baselines are approval inputs: they always parse fresh.
	if opts.snapshots.requested() {
		switch {
		case *release:
			fmt.Fprintln(errOut, "check: --release always parses fresh; do not combine it with --snapshot-cache")
			return 2
		case *baseline != "" || *writeBaseline != "":
			fmt.Fprintln(errOut, "check: baselines always parse fresh; do not combine --baseline or --write-baseline with --snapshot-cache")
			return 2
		case *report == "":
			fmt.Fprintln(errOut, "check: --snapshot-cache requires --report, which records the snapshots used")
			return 2
		}
	}
	root, e := workspace.Open(*rootName)
	if e != nil {
		return fail(errOut, "check", e)
	}
	path, e := root.Resolve("", *configName)
	if e != nil {
		return fail(errOut, "check", e)
	}
	c, p, e := config.Read(path)
	if e != nil {
		return fail(errOut, "check", e)
	}
	if opts.snapshots.requested() && c.Baseline != "" {
		fmt.Fprintln(errOut, "check: the configured baseline always parses fresh; do not combine it with --snapshot-cache")
		return 2
	}
	snapshots, e := opts.snapshots.open()
	if e != nil {
		fmt.Fprintln(errOut, "check:", e)
		return 2
	}
	v := validation.New(root, c, p)
	v.Snapshots = snapshots
	image := *parserImage
	if image == "" {
		image = c.ParserImage
	}
	if image == "" {
		fmt.Fprintln(errOut, "parser image required: set parser_image or --parser-image")
		return 2
	}
	ok := v.Manuscript(context.Background(), image, parserAttrs)
	reportSnapshotUses(errOut, v.SnapshotUses)
	if !ok {
		// No complete document model exists. In particular, do not interpret
		// absent IDs as missing anchors or existing baseline entries as stale.
		result, e := policy.Evaluate(p, v.Diagnostics, nil)
		if e != nil {
			return fail(errOut, "check", e)
		}
		result.CheckScope = &policy.CheckScope{ExamplesRequested: *execute, ReleaseMode: *release, ManuscriptUnavailable: true}
		for _, d := range result.Diagnostics {
			fmt.Fprintf(errOut, "%s [%s] %s: %s (%s)\n", d.Severity, d.Rule, d.Where, d.Message, d.Disposition)
		}
		fmt.Fprintln(errOut, "check: manuscript unavailable; concept, editorial, example, affected-entry and baseline checks not evaluated; no editorial, dependency or baseline output written")
		if *report != "" {
			if e = writeJSON(*report, checkReport{result, v.SnapshotUses}); e != nil {
				return fail(errOut, "check", e)
			}
		}
		return 1
	}
	pending := v.CheckPlannedReferences(*release)
	v.Concepts(*release)
	editorial := v.Editorial(*release)
	v.Reviews()
	v.Examples(context.Background(), *execute, *release)
	if len(changed) > 0 {
		entries, e := v.Affected(changed)
		if e != nil {
			return fail(errOut, "check", e)
		}
		if e = json.NewEncoder(out).Encode(map[string][]string{"affected_entries": entries}); e != nil {
			return fail(errOut, "check", e)
		}
	}
	if *writeBaseline != "" {
		path, e := root.Resolve("", *writeBaseline)
		if e != nil {
			return fail(errOut, "check", e)
		}
		if e = policy.WriteBaseline(path, p, v.Diagnostics); e != nil {
			return fail(errOut, "check", e)
		}
	}
	var b *policy.Baseline
	name := *baseline
	if name == "" {
		name = c.Baseline
	}
	if name != "" && *writeBaseline == "" {
		path, e := root.Resolve("", name)
		if e != nil {
			return fail(errOut, "check", e)
		}
		loaded, e := policy.ReadBaseline(path, p)
		if e != nil {
			return fail(errOut, "check", e)
		}
		b = &loaded
	}
	result, e := policy.Evaluate(p, v.Diagnostics, b)
	if e != nil {
		return fail(errOut, "check", e)
	}
	result.CheckScope = &policy.CheckScope{ExamplesRequested: *execute, ReleaseMode: *release}
	result.PendingReferences = pending
	for _, ref := range pending {
		fmt.Fprintln(errOut, "planned reference:", ref.Path, ref.Target)
	}
	for _, d := range result.Diagnostics {
		fmt.Fprintf(errOut, "%s [%s] %s: %s (%s)\n", d.Severity, d.Rule, d.Where, d.Message, d.Disposition)
	}
	for _, s := range result.StaleBaseline {
		fmt.Fprintf(errOut, "stale baseline entry: %s; remove fixed debt\n", s)
	}
	if *report != "" {
		if e = writeJSON(*report, checkReport{result, v.SnapshotUses}); e != nil {
			return fail(errOut, "check", e)
		}
	}
	if *editorialReport != "" {
		if e = writeJSON(*editorialReport, editorial); e != nil {
			return fail(errOut, "check", e)
		}
	}
	if *dependencyReport != "" {
		if e = writeJSON(*dependencyReport, v.DependencyGraph()); e != nil {
			return fail(errOut, "check", e)
		}
	}
	fmt.Fprintf(errOut, "check: %d IDs, %d references, %d blocking findings\n", len(v.IDs), v.ReferenceCount(), result.Blocking)
	if result.Blocking > 0 {
		return 1
	}
	return 0
}

type cliCheckOptions struct {
	rootName         *string
	configName       *string
	parserImage      *string
	parserAttrs      *values
	execute          *bool
	release          *bool
	report           *string
	editorialReport  *string
	dependencyReport *string
	baseline         *string
	writeBaseline    *string
	changed          *values
	snapshots        snapshotFlags
}

func bindCheckFlags(f *flag.FlagSet) cliCheckOptions {
	rootName := f.String("root", ".", "book root")
	configName := f.String("config", "bookcheck.json", "root-relative config")
	parserImage := f.String("parser-image", "", "trusted local Asciidoctor image (overrides config)")
	var parserAttrs values
	f.Var(&parserAttrs, "attribute", "parser attribute (repeatable)")
	execute := f.Bool("run-examples", false, "execute trusted example commands")
	release := f.Bool("release", false, "apply release validation gates")
	report := f.String("report", "", "diagnostic JSON output")
	editorialReport := f.String("editorial-report", "", "optional recorded editorial registry JSON output")
	dependencyReport := f.String("dependency-report", "", "optional recorded entry dependency graph JSON output")
	baseline := f.String("baseline", "", "root-relative approved baseline")
	writeBaseline := f.String("write-baseline", "", "explicit new baseline candidate")
	var changed values
	f.Var(&changed, "changed", "root-relative changed path (repeatable)")
	return cliCheckOptions{
		rootName:         rootName,
		configName:       configName,
		parserImage:      parserImage,
		parserAttrs:      &parserAttrs,
		execute:          execute,
		release:          release,
		report:           report,
		editorialReport:  editorialReport,
		dependencyReport: dependencyReport,
		baseline:         baseline,
		writeBaseline:    writeBaseline,
		changed:          &changed,
		snapshots:        bindSnapshotFlags(f),
	}
}
