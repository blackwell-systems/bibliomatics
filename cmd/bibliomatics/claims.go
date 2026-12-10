package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/claimsedit"
	"github.com/blackwell-systems/bibliomatics/internal/document"
	"github.com/blackwell-systems/bibliomatics/internal/inventory"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

type cliClaimsOptions struct {
	root            *string
	registry        *string
	ids             *string
	verifiedAgainst *string
	dryRun          *bool
	document        *string
	config          *string
	revision        *string
	allVerified     *bool
	rebind          *bool
	report          *string
}

func bindClaimsFlags(f *flag.FlagSet, action string) cliClaimsOptions {
	opts := cliClaimsOptions{
		root:     f.String("root", ".", "book root"),
		registry: f.String("registry", "", "claims registry, relative to the root"),
	}
	if action != "status" {
		opts.ids = f.String("ids", "", "comma-separated claim IDs")
		opts.dryRun = f.Bool("dry-run", false, "print the change without writing")
	}
	if action == "promote" {
		opts.verifiedAgainst = f.String("verified-against", "", "version, method or evidence revision the claims were checked against")
	}
	if action == "promote" || action == "bind" || action == "status" {
		opts.document = f.String("document", "", "document snapshot of the verified content, to bind claims to it")
		opts.config = f.String("config", "", "book configuration, relative to the root, for dependency rules and the example registry")
	}
	if action == "promote" || action == "bind" {
		opts.revision = f.String("revision", "", "commit ID of the verified content, recorded as a label")
	}
	if action == "bind" {
		opts.allVerified = f.Bool("all-verified", false, "bind every verified claim that has no binding")
		opts.rebind = f.Bool("rebind", false, "replace existing bindings")
	}
	if action == "status" {
		opts.report = f.String("report", "", "optional JSON output")
	}
	return opts
}

const claimsUsage = `Usage: bibliomatics claims promote --registry PATH --ids A,B --verified-against TEXT [--document PATH [--config PATH] [--revision SHA]] [--dry-run]
       bibliomatics claims reopen  --registry PATH --ids A,B [--dry-run]
       bibliomatics claims bind    --registry PATH --document PATH --revision SHA (--ids A,B | --all-verified) [--config PATH] [--rebind] [--dry-run]
       bibliomatics claims status  --registry PATH --document PATH [--config PATH] [--report PATH]`

// claimsCommand records the author's claim status transitions and content
// bindings, and reports claim freshness. It edits only the named rows and
// never records review or approval.
func claimsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, claimsUsage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	if action != "promote" && action != "reopen" && action != "bind" && action != "status" {
		fmt.Fprintln(errOut, "claims: expected promote, reopen, bind or status")
		return 2
	}
	f := flag.NewFlagSet("claims "+action, flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindClaimsFlags(f, action)
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	usage := func(msg string) int { fmt.Fprintln(errOut, "claims: "+msg); return 2 }
	if *opts.registry == "" || f.NArg() != 0 {
		return usage("--registry required")
	}
	switch action {
	case "promote", "reopen":
		if *opts.ids == "" {
			return usage("--ids required")
		}
	case "bind":
		if *opts.document == "" || *opts.revision == "" || (*opts.ids == "") == !*opts.allVerified {
			return usage("bind needs --document, --revision and exactly one of --ids or --all-verified")
		}
	case "status":
		if *opts.document == "" {
			return usage("status needs --document")
		}
	}
	if opts.revision != nil && *opts.revision != "" && !validation.ValidRevision(*opts.revision) {
		return usage(fmt.Sprintf("--revision %q must be a commit ID of 7 to 64 lowercase hexadecimal characters, such as the output of git rev-parse --short HEAD", *opts.revision))
	}
	root, err := workspace.Open(*opts.root)
	if err != nil {
		return fail(errOut, "claims", err)
	}
	path, err := root.Resolve("", *opts.registry)
	if err != nil {
		return fail(errOut, "claims", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fail(errOut, "claims", err)
	}
	if !info.Mode().IsRegular() {
		return fail(errOut, "claims", fmt.Errorf("registry is not a regular file: %s", *opts.registry))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(errOut, "claims", err)
	}
	var entries []validation.EditorialEntry
	if err = json.Unmarshal(data, &entries); err != nil || entries == nil {
		return fail(errOut, "claims", fmt.Errorf("claims registry must contain a row array: %v", err))
	}
	// Content inputs, when binding or reporting against a snapshot.
	var d document.Document
	var inputs validation.SectionInputs
	fs := validation.RootFS{Root: root}
	if opts.document != nil && *opts.document != "" {
		if d, err = document.Read(*opts.document); err != nil {
			return fail(errOut, "claims", err)
		}
		deps, err := dependencyInputs(root, *opts.config)
		if err != nil {
			return fail(errOut, "claims", err)
		}
		inputs = validation.ResolveSectionInputs(d, deps, fs)
	}
	if action == "status" {
		r := validation.ClaimFreshness(d, entries, inputs, fs)
		r.DocumentFingerprint = inventory.DocumentFingerprint(d)
		if *opts.report != "" {
			if err = writeJSON(*opts.report, r); err != nil {
				return fail(errOut, "claims", err)
			}
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err = enc.Encode(r); err != nil {
			return fail(errOut, "claims", err)
		}
		fmt.Fprintf(errOut, "claims status: %s; %d missing linked tests\n", countsLine(r.Counts), r.MissingTests)
		return 0
	}
	req := claimsedit.Request{Op: claimsedit.Op(action)}
	if *opts.ids != "" {
		for _, id := range strings.Split(*opts.ids, ",") {
			req.IDs = append(req.IDs, strings.TrimSpace(id))
		}
	}
	if opts.allVerified != nil && *opts.allVerified {
		for _, e := range entries {
			if e.Status == "verified" && (e.VerifiedBinding == nil || *opts.rebind) {
				req.IDs = append(req.IDs, e.ID)
			}
		}
		if len(req.IDs) == 0 {
			fmt.Fprintln(out, "claims bind: no verified claims without a binding")
			return 0
		}
	}
	if opts.verifiedAgainst != nil {
		req.VerifiedAgainst = *opts.verifiedAgainst
	}
	if opts.rebind != nil {
		req.Rebind = *opts.rebind
	}
	if opts.document != nil && *opts.document != "" {
		byID := map[string]validation.EditorialEntry{}
		for _, e := range entries {
			byID[e.ID] = e
		}
		req.Bindings = map[string]json.RawMessage{}
		failed := 0
		for _, id := range req.IDs {
			e, ok := byID[id]
			if !ok {
				continue // claimsedit reports unknown IDs
			}
			revision := ""
			if opts.revision != nil {
				revision = *opts.revision
			}
			b, err := validation.BindClaim(d, e, inputs, fs, revision)
			if err != nil {
				failed++
				fmt.Fprintln(errOut, "claims:", err)
				continue
			}
			raw, _ := json.Marshal(b)
			req.Bindings[id] = raw
		}
		if failed > 0 {
			return fail(errOut, "claims", fmt.Errorf("%d claims cannot be bound; nothing written", failed))
		}
	}
	edited, changes, err := claimsedit.Apply(data, req)
	if err != nil {
		return fail(errOut, "claims", err)
	}
	for _, c := range changes {
		fmt.Fprintf(out, "%s\n%s", c.ID, lineDiff(c.Before, c.After))
	}
	verb := map[string]string{"promote": "recorded as verified", "reopen": "recorded as pending"}[action]
	if action == "bind" {
		verb = "bound to the content at " + *opts.revision + "; this is your statement that this content is what was verified"
	}
	if *opts.dryRun {
		fmt.Fprintf(out, "claims %s: %s would be %s in %s (dry run, not written)\n", action, claimCount(len(changes)), verb, *opts.registry)
		return 0
	}
	if err := writeAtomic(path, edited, info.Mode().Perm()); err != nil {
		return fail(errOut, "claims", err)
	}
	fmt.Fprintf(out, "claims %s: %s %s in %s; this records the author's statement, not review or approval\n", action, claimCount(len(changes)), verb, *opts.registry)
	return 0
}

func countsLine(c map[string]int) string {
	parts := []string{}
	for _, k := range []string{"fresh", "stale", "unknown", "missing", "unbound", "pending"} {
		if c[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, c[k]))
		}
	}
	if len(parts) == 0 {
		return "no claims"
	}
	return strings.Join(parts, ", ")
}

func claimCount(n int) string {
	if n == 1 {
		return "1 claim"
	}
	return fmt.Sprintf("%d claims", n)
}

// writeAtomic replaces path with data through a temporary file in the same
// directory, so a failure leaves the original registry intact.
func writeAtomic(path string, data []byte, mode os.FileMode) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

// lineDiff prints changed lines of one small row with - and + markers.
func lineDiff(before, after string) string {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	// Longest common subsequence over lines; rows are small.
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var s strings.Builder
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]):
			s.WriteString("- " + a[i] + "\n")
			i++
		default:
			s.WriteString("+ " + b[j] + "\n")
			j++
		}
	}
	return s.String()
}
