package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
)

type commandHandler func([]string, io.Writer, io.Writer) int

// Command descriptions are discovery metadata, not permission checks.
// A command can have multiple effects; the category is conservative.
type commandDescription struct {
	Name          string               `json:"name"`
	Summary       string               `json:"summary"`
	Group         string               `json:"group"`
	Authority     string               `json:"authority"`
	Children      []commandDescription `json:"children,omitempty"`
	FlagsComplete bool                 `json:"flags_complete"`
	Flags         []flagDescription    `json:"flags,omitempty"`
}

type commandEntry struct {
	description commandDescription
	run         commandHandler
	bind        func(*flag.FlagSet, string)
}

// The registry owns top-level routing and metadata. Existing handlers
// still own flag parsing, validation, permission checks and exit codes.
func commandRegistry() []commandEntry {
	return []commandEntry{
		{description: commandDescription{Name: "document", Summary: "validate parser output and registry anchors", Group: "analysis", Authority: "local-read-write"}, run: checkDocument, bind: func(f *flag.FlagSet, _ string) { bindDocumentFlags(f) }},
		{description: commandDescription{Name: "lint", Summary: "report inline constructs Asciidoctor silently rewrites in technical text", Group: "analysis", Authority: "local-read-write"}, run: lintCommand, bind: func(f *flag.FlagSet, _ string) { bindLintFlags(f) }},
		{description: commandDescription{Name: "references", Summary: "project and compare cross-reference obligations per target", Group: "analysis", Authority: "local-read-write"}, run: referencesCommand, bind: func(f *flag.FlagSet, _ string) { bindReferencesFlags(f) }},
		{description: commandDescription{Name: "assets", Summary: "extract embedded Asciidoctor resources", Group: "setup", Authority: "local-write"}, run: assets, bind: func(f *flag.FlagSet, _ string) { bindAssetsFlags(f) }},
		{description: commandDescription{Name: "doctor", Summary: "diagnose Docker and optionally probe parser scratch mounts", Group: "setup", Authority: "trusted-toolchain"}, run: doctorCommand, bind: func(f *flag.FlagSet, _ string) { bindDoctorFlags(f) }},
		{description: commandDescription{Name: "index", Summary: "build curated reference indexes", Group: "analysis", Authority: "local-read-write"}, run: buildIndex, bind: func(f *flag.FlagSet, _ string) { bindIndexFlags(f) }},
		{description: commandDescription{Name: "concepts", Summary: "analyze explicit concept prerequisites", Group: "analysis", Authority: "local-read-write"}, run: conceptGraph, bind: func(f *flag.FlagSet, _ string) { bindConceptsFlags(f) }},
		{description: commandDescription{Name: "inventory", Summary: "validate API inventory and emit declaration fingerprints", Group: "analysis", Authority: "trusted-toolchain"}, run: inventoryBook, bind: func(f *flag.FlagSet, _ string) { bindInventoryFlags(f) }},
		{description: commandDescription{Name: "coverage", Summary: "reconcile API coverage with editorial evidence", Group: "analysis", Authority: "local-read-write"}, run: coverageBook, bind: func(f *flag.FlagSet, _ string) { bindCoverageFlags(f) }},
		{description: commandDescription{Name: "claims", Summary: "record the author's claim status transitions in a registry", Group: "editorial", Authority: "local-read-write", Children: []commandDescription{
			{Name: "promote", Summary: "record pending claims as verified with verified_against", Group: "editorial", Authority: "local-read-write"},
			{Name: "reopen", Summary: "record verified claims as pending again", Group: "editorial", Authority: "local-read-write"},
			{Name: "bind", Summary: "bind verified claims to the content they were verified against", Group: "editorial", Authority: "local-read-write"},
			{Name: "status", Summary: "report whether verified claims still match their bound content", Group: "editorial", Authority: "local-read-write"},
		}}, run: claimsCommand, bind: func(f *flag.FlagSet, action string) {
			if action != "" {
				bindClaimsFlags(f, action)
			}
		}},
		{description: commandDescription{Name: "reviews", Summary: "fingerprint reviewed sections and report recorded review freshness", Group: "editorial", Authority: "local-read-write", Children: []commandDescription{
			{Name: "fingerprint", Summary: "print section and file digests for a review record", Group: "editorial", Authority: "read-only"},
			{Name: "status", Summary: "report which recorded reviews match current content", Group: "editorial", Authority: "local-read-write"},
			{Name: "dependencies", Summary: "list the files each section depends on beyond its text", Group: "editorial", Authority: "read-only"},
		}}, run: reviewsCommand, bind: func(f *flag.FlagSet, action string) {
			if action != "" {
				bindReviewsFlags(f, action)
			}
		}},
		{description: commandDescription{Name: "inspect", Summary: "query current sealed evidence and reports", Group: "inspection", Authority: "read-only"}, run: inspectBook, bind: func(f *flag.FlagSet, _ string) { bindInspectFlags(f) }},
		{description: commandDescription{Name: "serve", Summary: "open local read-only Studio workbench", Group: "inspection", Authority: "local-service"}, run: serveStudio, bind: func(f *flag.FlagSet, _ string) { bindServeFlags(f) }},
		{description: commandDescription{Name: "jobs", Summary: "manage explicitly authorized foreground parser jobs (Linux preview)", Group: "operations", Authority: "operator-controlled", Children: []commandDescription{
			{Name: "init", Summary: "initialize a private job store", Group: "operations", Authority: "operator-controlled"},
			{Name: "input", Summary: "measure the bound input", Group: "operations", Authority: "operator-controlled"},
			{Name: "run", Summary: "admit and execute a bound parser job", Group: "operations", Authority: "operator-controlled"},
			{Name: "list", Summary: "list durable jobs", Group: "operations", Authority: "operator-controlled"},
			{Name: "status", Summary: "inspect exact job state", Group: "operations", Authority: "operator-controlled"},
			{Name: "result", Summary: "read a committed job result", Group: "operations", Authority: "operator-controlled"},
			{Name: "reconcile", Summary: "reconcile interrupted work", Group: "operations", Authority: "operator-controlled"},
			{Name: "preflight", Summary: "inspect the explicit rootless Podman profile", Group: "operations", Authority: "operator-controlled"},
		}}, run: jobsCommand, bind: func(f *flag.FlagSet, action string) {
			if action == "preflight" {
				bindPreflightFlags(f)
			} else if action != "" {
				bindJobsFlags(f, action)
			}
		}},
		{description: commandDescription{Name: "evidence", Summary: "run trusted verification and recheck artifact integrity", Group: "verification", Authority: "trusted-execution", Children: []commandDescription{
			{Name: "run", Summary: "execute a trusted verification plan", Group: "verification", Authority: "trusted-execution"},
			{Name: "verify", Summary: "recheck recorded evidence", Group: "verification", Authority: "read-only"},
		}}, run: evidenceCommand, bind: func(f *flag.FlagSet, action string) {
			if action != "" {
				bindEvidenceFlags(f)
			}
		}},
		{description: commandDescription{Name: "quality", Summary: "summarize supplied reports", Group: "verification", Authority: "local-read-write"}, run: summarizeQuality, bind: func(f *flag.FlagSet, _ string) { bindQualityFlags(f) }},
		{description: commandDescription{Name: "check", Summary: "validate manuscript and trusted examples", Group: "verification", Authority: "trusted-execution"}, run: checkBook, bind: func(f *flag.FlagSet, _ string) { bindCheckFlags(f) }},
		{description: commandDescription{Name: "render-cache", Summary: "run cached trusted rendering", Group: "rendering", Authority: "trusted-execution"}, run: renderCache, bind: func(f *flag.FlagSet, _ string) { bindRenderCacheFlags(f) }},
		{description: commandDescription{Name: "appearances", Summary: "derive several appearances of one edition from one layout, with verification", Group: "rendering", Authority: "trusted-execution", Children: []commandDescription{
			{Name: "check", Summary: "check which appearances share the primary layout (no browser)", Group: "rendering", Authority: "local-read-write"},
			{Name: "render", Summary: "lay out once, print every derivable appearance, render the rest separately", Group: "rendering", Authority: "trusted-execution"},
			{Name: "verify", Summary: "re-check a render manifest's outputs, gates and identity", Group: "rendering", Authority: "local-read-write"},
		}}, run: appearancesCommand, bind: func(f *flag.FlagSet, action string) {
			if action != "" {
				bindAppearancesFlags(f, action)
			}
		}},
		{description: commandDescription{Name: "units", Summary: "build one edition from incremental layout units (check; render and verify are a research preview)", Group: "rendering", Authority: "trusted-execution", Children: []commandDescription{
			{Name: "check", Summary: "check the static unit contract of a converted edition (no browser)", Group: "rendering", Authority: "local-read-write"},
			{Name: "render", Summary: "research preview: build the edition from cached units on the renderer driver", Group: "rendering", Authority: "trusted-execution"},
			{Name: "verify", Summary: "re-check a units render manifest's outputs, gates and identity", Group: "rendering", Authority: "local-read-write"},
		}}, run: unitsCommand, bind: func(f *flag.FlagSet, action string) {
			if action != "" {
				bindUnitsFlags(f, action)
			}
		}},
		{description: commandDescription{Name: "pdf-verify", Summary: "preflight PDF pages, text, fonts and named destinations", Group: "rendering", Authority: "trusted-toolchain"}, run: verifyPDF, bind: func(f *flag.FlagSet, _ string) { bindPdfVerifyFlags(f) }},
		{description: commandDescription{Name: "pdf-review", Summary: "review one entry rendered in several themes: parity, links, raw IDs, expected text and index pages", Group: "rendering", Authority: "trusted-toolchain"}, run: reviewPDF, bind: func(f *flag.FlagSet, _ string) { bindPdfReviewFlags(f) }},
		{description: commandDescription{Name: "pdf-compare", Summary: "compare edition content or exact PDF bytes", Group: "rendering", Authority: "trusted-toolchain"}, run: comparePDF, bind: func(f *flag.FlagSet, _ string) { bindPdfCompareFlags(f) }},
		{description: commandDescription{Name: "visual", Summary: "compare rasterized PDF pages", Group: "rendering", Authority: "trusted-toolchain"}, run: compareVisual, bind: func(f *flag.FlagSet, _ string) { bindVisualFlags(f) }},
		{description: commandDescription{Name: "parse", Summary: "extract a semantic document snapshot in Docker", Group: "analysis", Authority: "trusted-toolchain"}, run: parseBook, bind: func(f *flag.FlagSet, _ string) { bindParseFlags(f) }},
		{description: commandDescription{Name: "audit", Summary: "inspect a disposable checkout in Docker", Group: "analysis", Authority: "trusted-toolchain"}, run: auditBook, bind: func(f *flag.FlagSet, _ string) { bindAuditFlags(f) }},
		{description: commandDescription{Name: "dependencies", Summary: "report validated entry inputs", Group: "analysis", Authority: "trusted-toolchain"}, run: dependencies, bind: func(f *flag.FlagSet, _ string) { bindDependenciesFlags(f) }},
		{description: commandDescription{Name: "commands", Summary: "emit static command discovery metadata", Group: "discovery", Authority: "metadata-only"}, run: describeCommands, bind: func(f *flag.FlagSet, _ string) { bindCommandsFlags(f) }},
		{description: commandDescription{Name: "completion", Summary: "generate static shell completion", Group: "discovery", Authority: "metadata-only"}, run: completionCommand, bind: func(f *flag.FlagSet, _ string) { bindCompletionFlags(f) }},
	}
}

func run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		usage(errOut)
		return 2
	}
	switch args[0] {
	case "help":
		if len(args) > 1 {
			return commandHelp(args[1:], out, errOut)
		}
		usage(out)
		return 0
	case "-h", "--help":
		usage(out)
		return 0
	}
	for _, command := range commandRegistry() {
		if command.description.Name == args[0] {
			return command.run(args[1:], out, errOut)
		}
	}
	fmt.Fprintf(errOut, "bibliomatics: unknown command %q\n", args[0])
	usage(errOut)
	return 2
}

func usage(w io.Writer) {
	entries := commandRegistry()
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.description.Name)
	}
	fmt.Fprintf(w, "Usage: bibliomatics <%s> [options]\n", strings.Join(names, "|"))
	for _, entry := range entries {
		fmt.Fprintf(w, "  %-13s %s\n", entry.description.Name, entry.description.Summary)
	}
}

type commandCatalog struct {
	SchemaVersion int                  `json:"schema_version"`
	Commands      []commandDescription `json:"commands"`
}

func catalog() commandCatalog {
	c := commandCatalog{SchemaVersion: 1, Commands: []commandDescription{}}
	for _, entry := range commandRegistry() {
		d := entry.description
		if entry.bind != nil {
			d.FlagsComplete = true
			d.Flags = describeFlags(entry, "")
			for i := range d.Children {
				d.Children[i].FlagsComplete = true
				d.Children[i].Flags = describeFlags(entry, d.Children[i].Name)
			}
		}
		c.Commands = append(c.Commands, d)
	}
	return c
}

func catalogMarkdown() string {
	var b strings.Builder
	b.WriteString("# Command catalog\n\nGenerated by bibliomatics commands --format markdown. Do not edit by hand.\n\n")
	b.WriteString("Descriptions are conservative effect categories, not grants of authority. See the CLI reference for usage and prerequisites.\n\n")
	b.WriteString("| Command | Group | Authority category | Description |\n| --- | --- | --- | --- |\n")
	for _, command := range catalog().Commands {
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", command.Name, command.Group, command.Authority, command.Summary)
		for _, child := range command.Children {
			fmt.Fprintf(&b, "| `%s %s` | %s | %s | %s |\n", command.Name, child.Name, child.Group, child.Authority, child.Summary)
		}
	}
	return b.String()
}

func describeCommands(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("commands", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindCommandsFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	format := opts.format
	if f.NArg() != 0 {
		fmt.Fprintln(errOut, "commands: unexpected positional arguments")
		return 2
	}
	switch *format {
	case "json":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(catalog()); err != nil {
			return fail(errOut, "commands", err)
		}
	case "markdown":
		if _, err := io.WriteString(out, catalogMarkdown()); err != nil {
			return fail(errOut, "commands", err)
		}
	case "reference":
		if _, err := io.WriteString(out, referenceMarkdown()); err != nil {
			return fail(errOut, "commands", err)
		}
	default:
		fmt.Fprintln(errOut, "commands: format must be json, markdown or reference")
		return 2
	}
	return 0
}

type cliCommandsOptions struct {
	format *string
}

func bindCommandsFlags(f *flag.FlagSet) cliCommandsOptions {
	format := f.String("format", "json", "output format: json, markdown or reference")
	return cliCommandsOptions{
		format: format,
	}
}

type flagDescription struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Default    string `json:"default"`
	Usage      string `json:"usage"`
	Repeatable bool   `json:"repeatable"`
}

func describeFlags(entry commandEntry, action string) []flagDescription {
	f := flag.NewFlagSet(entry.description.Name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	entry.bind(f, action)
	flags := []flagDescription{}
	f.VisitAll(func(v *flag.Flag) {
		kind, repeatable := "value", false
		if _, ok := v.Value.(interface{ RepeatableString() }); ok {
			kind, repeatable = "string", true
		} else if getter, ok := v.Value.(flag.Getter); ok {
			switch getter.Get().(type) {
			case string:
				kind = "string"
			case bool:
				kind = "bool"
			case int:
				kind = "int"
			case float64:
				kind = "float64"
			}
		}
		flags = append(flags, flagDescription{Name: v.Name, Type: kind, Default: v.DefValue, Usage: v.Usage, Repeatable: repeatable})
	})
	return flags
}

func commandHelp(path []string, out, errOut io.Writer) int {
	for _, entry := range commandRegistry() {
		d := entry.description
		if d.Name != path[0] {
			continue
		}
		if len(path) == 1 && len(d.Children) > 0 {
			fmt.Fprintf(out, "%s: %s\n\nSubcommands:\n", d.Name, d.Summary)
			for _, child := range d.Children {
				fmt.Fprintf(out, "  %-12s %s\n", child.Name, child.Summary)
			}
			return 0
		}
		action := ""
		if len(path) == 2 {
			for _, child := range d.Children {
				if child.Name == path[1] {
					action = child.Name
				}
			}
		}
		if len(path) > 2 || (len(path) == 2 && action == "") || entry.bind == nil {
			break
		}
		f := flag.NewFlagSet(strings.Join(path, " "), flag.ContinueOnError)
		f.SetOutput(out)
		entry.bind(f, action)
		fmt.Fprintf(out, "Usage: bibliomatics %s [options]\n", strings.Join(path, " "))
		f.PrintDefaults()
		return 0
	}
	fmt.Fprintln(errOut, "help: unknown command path")
	return 2
}

func referenceMarkdown() string {
	var b strings.Builder
	b.WriteString("# CLI flag reference\n\nGenerated from the native flag registrations. Defaults are flag defaults, not evidence of authorization or complete invocation requirements. See the CLI guide for conditional rules.\n")
	write := func(path string, d commandDescription) {
		fmt.Fprintf(&b, "\n## bibliomatics %s\n\n%s.\n", path, d.Summary)
		if len(d.Children) != 0 {
			b.WriteString("\nSelect a subcommand.\n")
			return
		}
		for _, f := range d.Flags {
			fmt.Fprintf(&b, "\n- `--%s` (%s", f.Name, f.Type)
			if f.Repeatable {
				b.WriteString(", repeatable")
			}
			fmt.Fprintf(&b, ", default `%q`): %s\n", f.Default, f.Usage)
		}
	}
	for _, d := range catalog().Commands {
		write(d.Name, d)
		for _, child := range d.Children {
			write(d.Name+" "+child.Name, child)
		}
	}
	return b.String()
}
