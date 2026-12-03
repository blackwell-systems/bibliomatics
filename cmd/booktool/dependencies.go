package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/blackwell-systems/technical-book-toolkit/internal/config"
	"github.com/blackwell-systems/technical-book-toolkit/internal/policy"
	"github.com/blackwell-systems/technical-book-toolkit/internal/validation"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
	"io"
	"sort"
)

func dependencies(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("dependencies", flag.ContinueOnError)
	f.SetOutput(errOut)
	rootName := f.String("root", ".", "book root")
	configName := f.String("config", "bookcheck.json", "root-relative config")
	parserImage := f.String("parser-image", "", "trusted local Asciidoctor image; no source-scanner fallback")
	var parserAttrs values
	f.Var(&parserAttrs, "attribute", "parser attribute (repeatable; requires --parser-image)")
	entry := f.String("entry", "", "root-relative entry")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *entry == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "dependencies: --entry required")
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
	c.Entries = []string{*entry}
	v := validation.New(root, c, p)
	if *parserImage != "" {
		v.ParsedManuscript(context.Background(), *parserImage, parserAttrs)
	} else {
		if len(parserAttrs) != 0 {
			fmt.Fprintln(errOut, "--attribute requires --parser-image")
			return 2
		}
		v.Manuscript()
	}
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
	if e = json.NewEncoder(out).Encode(deps); e != nil {
		return fail(errOut, "dependencies", e)
	}
	return 0
}
