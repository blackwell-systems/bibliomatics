package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/blackwell-systems/technical-book-toolkit/internal/cache"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
	"io"
)

func renderCache(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("render-cache", flag.ContinueOnError)
	f.SetOutput(errOut)
	rootName := f.String("root", ".", "book root")
	output := f.String("output", "", "root-relative output")
	identity := f.String("identity", "", "toolchain identity")
	force := f.Bool("force", false, "ignore cache")
	var inputs, optional values
	f.Var(&inputs, "input", "root-relative input (repeatable)")
	f.Var(&optional, "optional-input", "root-relative optional regular file (repeatable)")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *output == "" || *identity == "" || len(inputs) == 0 || f.NArg() == 0 {
		fmt.Fprintln(errOut, "render-cache: --input, --output, --identity and command after -- required")
		return 2
	}
	root, e := workspace.Open(*rootName)
	if e != nil {
		return fail(errOut, "render-cache", e)
	}
	changed, e := cache.Render(context.Background(), root, cache.Request{Inputs: inputs, OptionalInputs: optional, Output: *output, Command: f.Args(), Identity: *identity, Force: *force}, out, errOut)
	if e != nil {
		return fail(errOut, "render-cache", e)
	}
	if changed {
		fmt.Fprintln(out, "rendered", *output)
	} else {
		fmt.Fprintln(out, "cache hit", *output)
	}
	return 0
}
