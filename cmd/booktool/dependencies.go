package main

import (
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
	v.Manuscript()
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
