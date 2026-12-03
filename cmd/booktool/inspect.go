package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/technical-book-toolkit/internal/service"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func inspectBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("inspect", flag.ContinueOnError)
	f.SetOutput(errOut)
	root := f.String("root", ".", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	dir := f.String("run-dir", "", "root-relative evidence run")
	snapshot := f.String("snapshot", "", "receipt digest for pagination")
	offset := f.Int("offset", 0, "section offset")
	limit := f.Int("limit", 50, "section count, 1–100")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *plan == "" || *dir == "" || *limit < 1 || *limit > service.MaxSectionPage || f.NArg() != 0 {
		fmt.Fprintln(errOut, "inspect: --plan and --run-dir required")
		return 2
	}
	bound, err := workspace.Open(*root)
	if err != nil {
		return fail(errOut, "inspect", err)
	}
	s, err := service.NewInspectionWithCapabilities(bound, *plan, *dir, service.ReadEvidence|service.ReadSections)
	if err != nil {
		return fail(errOut, "inspect", err)
	}
	r, err := s.ListSections(context.Background(), service.SectionRequest{Snapshot: *snapshot, Offset: *offset, Limit: *limit})
	if err != nil {
		return fail(errOut, "inspect", err)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(r); err != nil {
		return fail(errOut, "inspect", err)
	}
	if r.Status != "current" {
		return 1
	}
	return 0
}
