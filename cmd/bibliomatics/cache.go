package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func renderCache(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("render-cache", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindRenderCacheFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	rootName := cliOpts.rootName
	output := cliOpts.output
	identity := cliOpts.identity
	force := cliOpts.force
	inputs := *cliOpts.inputs
	optional := *cliOpts.optional
	if *cliOpts.plan != "" {
		if *output != "" || *identity != "" || len(inputs) != 0 || len(optional) != 0 || f.NArg() != 0 {
			fmt.Fprintln(errOut, "render-cache: --plan cannot be combined with single-output flags or command")
			return 2
		}
		root, e := workspace.Open(*rootName)
		if e != nil {
			return fail(errOut, "render-cache", e)
		}
		path, e := root.Resolve("", *cliOpts.plan)
		if e != nil {
			return fail(errOut, "render-cache", e)
		}
		if !workspace.Regular(path) {
			return fail(errOut, "render-cache", fmt.Errorf("plan must be a regular file"))
		}
		file, e := os.Open(path)
		if e != nil {
			return fail(errOut, "render-cache", e)
		}
		defer file.Close()
		const maxPlan = 4 << 20
		b, e := io.ReadAll(io.LimitReader(file, maxPlan+1))
		if e != nil {
			return fail(errOut, "render-cache", e)
		}
		if len(b) > maxPlan {
			return fail(errOut, "render-cache", fmt.Errorf("plan exceeds 4 MiB"))
		}
		decoder := json.NewDecoder(bytes.NewReader(b))
		decoder.DisallowUnknownFields()
		var plan cache.BatchPlan
		if e := decoder.Decode(&plan); e != nil {
			return fail(errOut, "render-cache", e)
		}
		var extra any
		if e := decoder.Decode(&extra); e != io.EOF {
			return fail(errOut, "render-cache", fmt.Errorf("unexpected trailing plan data"))
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		report, e := cache.RunBatch(ctx, root, plan, *cliOpts.workers, *force, errOut)
		if encodeErr := json.NewEncoder(out).Encode(report); encodeErr != nil {
			return fail(errOut, "render-cache", encodeErr)
		}
		if e != nil {
			return fail(errOut, "render-cache", e)
		}
		return 0
	}
	if *cliOpts.workers != 1 {
		fmt.Fprintln(errOut, "render-cache: --workers requires --plan")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	changed, e := cache.Render(ctx, root, cache.Request{Inputs: inputs, OptionalInputs: optional, Output: *output, Command: f.Args(), Identity: *identity, Force: *force}, out, errOut)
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

type cliRenderCacheOptions struct {
	plan     *string
	workers  *int
	rootName *string
	output   *string
	identity *string
	force    *bool
	inputs   *values
	optional *values
}

func bindRenderCacheFlags(f *flag.FlagSet) cliRenderCacheOptions {
	rootName := f.String("root", ".", "book root")
	output := f.String("output", "", "root-relative output")
	identity := f.String("identity", "", "toolchain identity")
	force := f.Bool("force", false, "ignore cache")
	plan := f.String("plan", "", "trusted root-relative batch plan JSON")
	workers := f.Int("workers", 1, "batch worker limit (1–16)")
	var inputs, optional values
	f.Var(&inputs, "input", "root-relative input (repeatable)")
	f.Var(&optional, "optional-input", "root-relative optional regular file (repeatable)")
	return cliRenderCacheOptions{
		plan:     plan,
		workers:  workers,
		rootName: rootName,
		output:   output,
		identity: identity,
		force:    force,
		inputs:   &inputs,
		optional: &optional,
	}
}
