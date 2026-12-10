package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inlinesubs"
)

type cliLintOptions struct {
	document    *string
	proseDashes *bool
	report      *string
	gate        *bool
}

func bindLintFlags(f *flag.FlagSet) cliLintOptions {
	return cliLintOptions{
		document:    f.String("document", "", "document snapshot JSON"),
		proseDashes: f.Bool("prose-dashes", false, "also report double hyphens in prose, which render as em dashes"),
		report:      f.String("report", "", "optional JSON output"),
		gate:        f.Bool("gate", false, "exit 1 when there are findings (default: advisory)"),
	}
}

type lintFinding struct {
	Path   string `json:"path"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	Block  string `json:"block"`
	inlinesubs.Trap
}

type lintReport struct {
	SchemaVersion int            `json:"schema_version"`
	Entry         string         `json:"entry"`
	ProseDashes   bool           `json:"prose_dashes"`
	Findings      []lintFinding  `json:"findings"`
	Constructs    map[string]int `json:"constructs"`
	Files         map[string]int `json:"files"`
	Passed        bool           `json:"passed"`
	Limits        string         `json:"limits"`
}

const lintLimits = "Simulates Asciidoctor 2.0 normal inline substitutions on recorded block source. Block-level subs overrides, attribute substitution and custom extensions are not modelled. A block title is reported at its block's line. Listings and literal blocks are not substituted by default and are not scanned."

// lintCommand reports inline constructs Asciidoctor rewrites in technical
// text. It reads a snapshot only and is advisory unless --gate is given.
func lintCommand(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("lint", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindLintFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *opts.document == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "lint: --document required")
		return 2
	}
	d, err := document.Read(*opts.document)
	if err != nil {
		return fail(errOut, "lint", err)
	}
	r := lintDocument(d, inlinesubs.Options{ProseDashes: *opts.proseDashes})
	if *opts.report != "" {
		if err = writeJSON(*opts.report, r); err != nil {
			return fail(errOut, "lint", err)
		}
	}
	for _, x := range r.Findings {
		where := x.Path
		if x.Line > 0 {
			where = fmt.Sprintf("%s:%d:%d", x.Path, x.Line, x.Column)
		}
		fmt.Fprintf(errOut, "%s: %s %s %q renders as %s; %s\n", where, x.Context, x.Construct, x.Text, x.Renders, x.Suggestion)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(r); err != nil {
		return fail(errOut, "lint", err)
	}
	mode := "advisory"
	if *opts.gate {
		mode = "gated"
	}
	fmt.Fprintf(errOut, "lint: %d findings (%s)\n", len(r.Findings), mode)
	if *opts.gate && !r.Passed {
		return 1
	}
	return 0
}

func lintDocument(d document.Document, opts inlinesubs.Options) lintReport {
	r := lintReport{SchemaVersion: 1, Entry: d.Entry, ProseDashes: opts.ProseDashes, Findings: []lintFinding{}, Constructs: map[string]int{}, Files: map[string]int{}, Limits: lintLimits}
	scan := func(n document.Node, src string, allCode bool, block string) {
		for _, t := range inlinesubs.Scan(src, allCode, opts) {
			x := lintFinding{Path: n.Path, Block: block, Trap: t}
			if n.Line != nil {
				before := src[:t.Offset]
				x.Line = *n.Line + strings.Count(before, "\n")
				x.Column = utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:]) + 1
			}
			r.Findings = append(r.Findings, x)
			r.Constructs[t.Construct]++
			r.Files[n.Path]++
		}
	}
	for _, n := range d.Nodes {
		if n.Kind == "listing" || n.Kind == "literal" {
			if title, _ := n.Attributes["title_source"].(string); title != "" {
				scan(n, title, false, n.Kind+" title")
			}
			continue
		}
		if prose, _ := n.Attributes["prose_source"].(string); prose != "" {
			style, _ := n.Attributes["style"].(string)
			scan(n, prose, n.Kind == "table_cell" && style == "monospaced", n.Kind)
		}
		if title, _ := n.Attributes["title_source"].(string); title != "" {
			scan(n, title, false, n.Kind+" title")
		}
	}
	r.Passed = len(r.Findings) == 0
	return r
}
