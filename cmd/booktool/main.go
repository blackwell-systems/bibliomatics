// booktool is the native technical-publication toolkit.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/blackwell-systems/technical-book-toolkit/internal/asciidoc"
	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
)

type values []string

func (v *values) String() string     { return fmt.Sprint([]string(*v)) }
func (v *values) Set(s string) error { *v = append(*v, s); return nil }
func main()                          { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		usage(errOut)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(out)
		return 0
	case "document":
		return checkDocument(args[1:], out, errOut)
	case "assets":
		return assets(args[1:], out, errOut)
	case "index":
		return buildIndex(args[1:], out, errOut)
	case "concepts":
		return conceptGraph(args[1:], out, errOut)
	case "inventory":
		return inventoryBook(args[1:], out, errOut)
	case "coverage":
		return coverageBook(args[1:], out, errOut)
	case "inspect":
		return inspectBook(args[1:], out, errOut)
	case "jobs":
		return jobsCommand(args[1:], out, errOut)
	case "serve":
		return serveStudio(args[1:], out, errOut)
	case "evidence":
		return evidenceCommand(args[1:], out, errOut)
	case "quality":
		return summarizeQuality(args[1:], out, errOut)
	case "check":
		return checkBook(args[1:], out, errOut)
	case "render-cache":
		return renderCache(args[1:], out, errOut)
	case "pdf-compare":
		return comparePDF(args[1:], out, errOut)
	case "pdf-verify":
		return verifyPDF(args[1:], out, errOut)
	case "visual":
		return compareVisual(args[1:], out, errOut)
	case "parse":
		return parseBook(args[1:], out, errOut)
	case "audit":
		return auditBook(args[1:], out, errOut)
	case "dependencies":
		return dependencies(args[1:], out, errOut)
	default:
		fmt.Fprintf(errOut, "booktool: unknown command %q\n", args[0])
		usage(errOut)
		return 2
	}
}
func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: booktool <document|assets|index|concepts|inventory|coverage|inspect|serve|jobs|evidence|quality|check|render-cache|pdf-verify|pdf-compare|visual|parse|audit|dependencies> [options]\n  document  validate parser output and registry anchors\n  assets    extract embedded Asciidoctor resources\n  index     build curated reference indexes\n  concepts  analyze explicit concept prerequisites\n  inventory validate API inventory and emit declaration fingerprints\n  coverage  reconcile API coverage with editorial evidence\n  inspect   query current sealed evidence and reports\n  serve     open local read-only Studio workbench\n  jobs      manage explicitly authorized foreground parser jobs (Linux preview)\n  evidence  run trusted verification and recheck artifact integrity\n  quality   summarize supplied reports\n  check     validate manuscript and trusted examples\n  render-cache  run cached trusted rendering\n  pdf-verify  preflight PDF pages, text, fonts and named destinations\n  pdf-compare compare edition content or exact PDF bytes\n  visual    compare rasterized PDF pages\n  parse     extract a semantic document snapshot in Docker\n  audit     inspect a disposable checkout in Docker\n  dependencies  report validated entry inputs")
}
func checkDocument(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("document", flag.ContinueOnError)
	f.SetOutput(errOut)
	input := f.String("input", "", "document JSON")
	report := f.String("report", "", "optional JSON report")
	includes := f.Bool("includes", false, "emit only entry and consumed local includes as JSON")
	var registries values
	f.Var(&registries, "registry", "registry JSON array (repeatable)")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *input == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "document: --input required; unexpected positional arguments are not allowed")
		return 2
	}
	d, err := document.Read(*input)
	if err != nil {
		return fail(errOut, "document", err)
	}
	if *includes {
		if len(registries) != 0 || *report != "" {
			fmt.Fprintln(errOut, "document: --includes cannot be combined with --registry or --report")
			return 2
		}
		paths, err := d.IncludePaths()
		if err != nil {
			return fail(errOut, "document", err)
		}
		if findings := d.Findings(); len(findings) != 0 {
			for _, finding := range findings {
				fmt.Fprintln(errOut, finding)
			}
			return 1
		}
		if err := json.NewEncoder(out).Encode(paths); err != nil {
			return fail(errOut, "document", err)
		}
		return 0
	}
	rows := []document.RegistryRow{}
	for _, p := range registries {
		b, e := os.ReadFile(p)
		if e != nil {
			return fail(errOut, "document", e)
		}
		var r []document.RegistryRow
		if e = json.Unmarshal(b, &r); e != nil {
			return fail(errOut, "document", e)
		}
		if r == nil {
			return fail(errOut, "document", fmt.Errorf("registry must contain a row array: %s", p))
		}
		rows = append(rows, r...)
	}
	r := d.Validate(rows)
	if *report != "" {
		b, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			return fail(errOut, "document", e)
		}
		if e = os.MkdirAll(filepath.Dir(*report), 0755); e != nil {
			return fail(errOut, "document", e)
		}
		if e = os.WriteFile(*report, append(b, '\n'), 0644); e != nil {
			return fail(errOut, "document", e)
		}
	}
	for _, s := range r.Findings {
		fmt.Fprintln(errOut, s)
	}
	fmt.Fprintf(out, "document: %d nodes, %d anchors, %d findings\n", r.Nodes, len(r.Anchors), len(r.Findings))
	if len(r.Findings) > 0 {
		return 1
	}
	return 0
}
func assets(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("assets", flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("dir", "", "new output directory")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *dir == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "assets: --dir required")
		return 2
	}
	if e := asciidoc.ExtractAssets(*dir); e != nil {
		return fail(errOut, "assets", e)
	}
	fmt.Fprintln(out, *dir)
	return 0
}
func fail(w io.Writer, cmd string, e error) int { fmt.Fprintf(w, "%s: %v\n", cmd, e); return 1 }
