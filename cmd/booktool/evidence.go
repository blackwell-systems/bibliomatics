package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/service"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func evidenceCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "Usage: booktool evidence run|verify --root DIR --plan PATH --run-dir PATH")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	mode := args[0]
	if mode != "run" && mode != "verify" {
		fmt.Fprintln(errOut, "evidence: expected run or verify")
		return 2
	}
	f := flag.NewFlagSet("evidence "+mode, flag.ContinueOnError)
	f.SetOutput(errOut)
	rootName := f.String("root", ".", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	dir := f.String("run-dir", "", "root-relative run directory")
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *plan == "" || *dir == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "evidence: plan and run-dir required; command is defined by the trusted plan")
		return 2
	}
	root, err := workspace.Open(*rootName)
	if err != nil {
		return fail(errOut, "evidence", err)
	}
	if mode == "run" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := evidence.Run(ctx, root, *plan, *dir, out, errOut); err != nil {
			return fail(errOut, "evidence", err)
		}
	}
	s, err := service.Open(service.Binding{Root: *rootName, Plan: *plan, Run: *dir, Capabilities: []service.Capability{service.ReadEvidence}})
	if err != nil {
		return fail(errOut, "evidence", err)
	}
	result, err := s.Evidence(context.Background())
	if err != nil {
		return fail(errOut, "evidence", err)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(result); err != nil {
		return fail(errOut, "evidence", err)
	}
	if result.Status != "current" {
		return 1
	}
	return 0
}
