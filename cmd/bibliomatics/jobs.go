package main

import (
	"flag"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/operatorcli"
)

func jobsCommand(args []string, out, errOut io.Writer) int {
	return operatorcli.RunFilesystem(args, out, errOut)
}

func bindJobsFlags(f *flag.FlagSet, action string) { operatorcli.BindJobsFlags(f, action) }
func bindPreflightFlags(f *flag.FlagSet)           { operatorcli.BindPreflightFlags(f) }
