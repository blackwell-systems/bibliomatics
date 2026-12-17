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
	"sort"
)

func dependencies(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("dependencies", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindDependenciesFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	rootName := cliOpts.rootName
	configName := cliOpts.configName
	parserImage := cliOpts.parserImage
	parserAttrs := *cliOpts.parserAttrs
	entry := cliOpts.entry
	manifest := cliOpts.manifest
	if *entry == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "dependencies: --entry required")
		return 2
	}
	snapshots, e := cliOpts.snapshots.open()
	if e != nil {
		fmt.Fprintln(errOut, "dependencies:", e)
		return 2
	}
	root, e := workspace.Open(*rootName)
	if e != nil {
		return fail(errOut, "dependencies", e)
	}
	path, e := root.Resolve("", *configName)
	if e != nil {
		return fail(errOut, "dependencies", e)
	}
	c, p, e := config.Read(path)
	if e != nil {
		return fail(errOut, "dependencies", e)
	}
	resolved, e := root.Resolve("", *entry)
	if e != nil {
		return fail(errOut, "dependencies", e)
	}
	*entry, e = root.Relative(resolved)
	if e != nil {
		return fail(errOut, "dependencies", e)
	}
	c.Entries = []string{*entry}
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
	v.Manuscript(context.Background(), image, parserAttrs)
	reportSnapshotUses(errOut, v.SnapshotUses)
	report, e := policy.Evaluate(p, v.Diagnostics, nil)
	if e != nil {
		return fail(errOut, "dependencies", e)
	}
	for _, d := range report.Diagnostics {
		fmt.Fprintf(errOut, "%s [%s] %s: %s\n", d.Severity, d.Rule, d.Where, d.Message)
	}
	if report.Blocking > 0 {
		return 1
	}
	deps := []string{}
	for name := range v.Dependencies[*entry] {
		deps = append(deps, name)
	}
	sort.Strings(deps)
	var result any = deps
	if *manifest {
		required, optional := []string{}, []string{}
		for _, name := range deps {
			if v.Optional[*entry][name] {
				optional = append(optional, name)
			} else {
				required = append(required, name)
			}
		}
		result = map[string][]string{"required": required, "missing_optional": optional}
	}
	if e = json.NewEncoder(out).Encode(result); e != nil {
		return fail(errOut, "dependencies", e)
	}
	return 0
}

type cliDependenciesOptions struct {
	rootName    *string
	configName  *string
	parserImage *string
	parserAttrs *values
	entry       *string
	manifest    *bool
	snapshots   snapshotFlags
}

func bindDependenciesFlags(f *flag.FlagSet) cliDependenciesOptions {
	rootName := f.String("root", ".", "book root")
	configName := f.String("config", "bookcheck.json", "root-relative config")
	parserImage := f.String("parser-image", "", "trusted local Asciidoctor image (overrides config)")
	var parserAttrs values
	f.Var(&parserAttrs, "attribute", "parser attribute (repeatable)")
	entry := f.String("entry", "", "root-relative entry")
	manifest := f.Bool("manifest", false, "emit required and missing optional input arrays")
	return cliDependenciesOptions{
		rootName:    rootName,
		configName:  configName,
		parserImage: parserImage,
		parserAttrs: &parserAttrs,
		entry:       entry,
		manifest:    manifest,
		snapshots:   bindSnapshotFlags(f),
	}
}
