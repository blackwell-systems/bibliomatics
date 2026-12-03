package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/indexing"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
)

func readJSON[T any](path string, dst *T) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(b, '\n'))
}
func buildIndex(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("index", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindIndexFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	input := cliOpts.input
	concepts := cliOpts.concepts
	subjects := cliOpts.subjects
	coverage := cliOpts.coverage
	report := cliOpts.report
	adoc := cliOpts.adoc
	if *input == "" || *concepts == "" || *subjects == "" || *report == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "index: --input, --concepts, --subjects, --json required")
		return 2
	}
	doc, err := document.Read(*input)
	if err != nil {
		return fail(errOut, "index", err)
	}
	var c map[string]indexing.Concept
	var s []indexing.Subject
	var cov []indexing.Coverage
	if err = readJSON(*concepts, &c); err != nil {
		return fail(errOut, "index", err)
	}
	if err = readJSON(*subjects, &s); err != nil {
		return fail(errOut, "index", err)
	}
	if c == nil || s == nil {
		return fail(errOut, "index", fmt.Errorf("concept object and subject array required"))
	}
	if *coverage != "" {
		r, e := inventory.ReadReport(*coverage)
		if e != nil {
			return fail(errOut, "index", e)
		}
		if r.DocumentFingerprint != inventory.DocumentFingerprint(doc) {
			return fail(errOut, "index", fmt.Errorf("coverage report belongs to a different document snapshot"))
		}
		if len(r.Errors) != 0 {
			return fail(errOut, "index", fmt.Errorf("coverage report contains findings"))
		}
		for _, row := range r.Rows {
			if row.Status == "excluded" || row.Status == "unplanned" || row.Section == "" {
				continue
			}
			status := row.Status
			cov = append(cov, indexing.Coverage{ID: row.ID, Section: row.Section, Status: &status, Kind: row.Kind})
		}
	}
	idx := indexing.Build(doc, c, s, cov)
	if err = writeJSON(*report, idx); err != nil {
		return fail(errOut, "index", err)
	}
	for _, s := range idx.Errors {
		fmt.Fprintln(errOut, s)
	}
	if len(idx.Errors) > 0 {
		return 1
	}
	if *adoc != "" {
		text, e := idx.AsciiDoc()
		if e != nil {
			return fail(errOut, "index", e)
		}
		if e = writeFile(*adoc, []byte(text)); e != nil {
			return fail(errOut, "index", e)
		}
	}
	fmt.Fprintf(out, "index: %d glossary, %d subjects, %d packages, %d APIs\n", len(idx.Glossary), len(idx.Subjects), len(idx.Packages), len(idx.APIs))
	return 0
}

type cliIndexOptions struct {
	input    *string
	concepts *string
	subjects *string
	coverage *string
	report   *string
	adoc     *string
}

func bindIndexFlags(f *flag.FlagSet) cliIndexOptions {
	input := f.String("input", "", "document JSON")
	concepts := f.String("concepts", "", "concept registry JSON")
	subjects := f.String("subjects", "", "subject registry JSON")
	coverage := f.String("coverage", "", "optional API coverage JSON")
	report := f.String("json", "", "output JSON")
	adoc := f.String("adoc", "", "optional AsciiDoc output")
	return cliIndexOptions{
		input:    input,
		concepts: concepts,
		subjects: subjects,
		coverage: coverage,
		report:   report,
		adoc:     adoc,
	}
}
