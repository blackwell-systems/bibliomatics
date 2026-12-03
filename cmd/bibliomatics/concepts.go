package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/concepts"
	"github.com/blackwell-systems/bibliomatics/internal/document"
)

func conceptGraph(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("concepts", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindConceptsFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	input := cliOpts.input
	registry := cliOpts.registry
	report := cliOpts.report
	dot := cliOpts.dot
	release := cliOpts.release
	if *input == "" || *registry == "" || *report == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "concepts: --document, --registry and --report required")
		return 2
	}
	d, err := document.Read(*input)
	if err != nil {
		return fail(errOut, "concepts", err)
	}
	c, err := concepts.Read(*registry)
	if err != nil {
		return fail(errOut, "concepts", err)
	}
	anchors := map[string]string{}
	for _, id := range d.Anchors() {
		anchors[id] = d.Entry
	}
	r := concepts.Analyze(c, anchors, concepts.Events(d, 0), *release)
	for _, finding := range d.Findings() {
		r.Findings = append(r.Findings, concepts.Finding{Where: d.Entry, Message: finding})
	}
	if err = writeJSON(*report, r); err != nil {
		return fail(errOut, "concepts", err)
	}
	if *dot != "" {
		if err = writeFile(*dot, []byte(r.DOT())); err != nil {
			return fail(errOut, "concepts", err)
		}
	}
	for _, f := range r.Findings {
		fmt.Fprintf(errOut, "%s: %s\n", f.Where, f.Message)
	}
	fmt.Fprintf(out, "concepts: %d vertices, %d edges, %d findings\n", len(r.Vertices), len(r.Edges), len(r.Findings))
	if len(r.Findings) != 0 {
		return 1
	}
	return 0
}

type cliConceptsOptions struct {
	input    *string
	registry *string
	report   *string
	dot      *string
	release  *bool
}

func bindConceptsFlags(f *flag.FlagSet) cliConceptsOptions {
	input := f.String("document", "", "document snapshot JSON")
	registry := f.String("registry", "", "concept registry JSON")
	report := f.String("report", "", "concept graph JSON output")
	dot := f.String("dot", "", "optional Graphviz DOT output")
	release := f.Bool("release", false, "require every concept explicitly defined")
	return cliConceptsOptions{
		input:    input,
		registry: registry,
		report:   report,
		dot:      dot,
		release:  release,
	}
}
