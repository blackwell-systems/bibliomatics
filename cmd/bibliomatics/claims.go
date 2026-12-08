package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/claimsedit"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

type cliClaimsOptions struct {
	root            *string
	registry        *string
	ids             *string
	verifiedAgainst *string
	dryRun          *bool
}

func bindClaimsFlags(f *flag.FlagSet, action string) cliClaimsOptions {
	opts := cliClaimsOptions{
		root:     f.String("root", ".", "book root"),
		registry: f.String("registry", "", "claims registry, relative to the root"),
		ids:      f.String("ids", "", "comma-separated claim IDs"),
		dryRun:   f.Bool("dry-run", false, "print the change without writing"),
	}
	if action == "promote" {
		opts.verifiedAgainst = f.String("verified-against", "", "version, method or evidence revision the claims were checked against")
	}
	return opts
}

// claimsCommand records the author's claim status transitions. It edits only
// the named rows and never records review or approval.
func claimsCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "Usage: bibliomatics claims promote --registry PATH --ids A,B --verified-against TEXT [--dry-run]\n       bibliomatics claims reopen --registry PATH --ids A,B [--dry-run]")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	action := args[0]
	if action != "promote" && action != "reopen" {
		fmt.Fprintln(errOut, "claims: expected promote or reopen")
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
	if *opts.registry == "" || *opts.ids == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "claims: --registry and --ids required")
		return 2
	}
	req := claimsedit.Request{Op: claimsedit.Op(action)}
	for _, id := range strings.Split(*opts.ids, ",") {
		req.IDs = append(req.IDs, strings.TrimSpace(id))
	}
	if opts.verifiedAgainst != nil {
		req.VerifiedAgainst = *opts.verifiedAgainst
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
	edited, changes, err := claimsedit.Apply(data, req)
	if err != nil {
		return fail(errOut, "claims", err)
	}
	for _, c := range changes {
		fmt.Fprintf(out, "%s\n%s", c.ID, lineDiff(c.Before, c.After))
	}
	verb := map[string]string{"promote": "recorded as verified", "reopen": "recorded as pending"}[action]
	if *opts.dryRun {
		fmt.Fprintf(out, "claims %s: %s would be %s in %s (dry run, not written)\n", action, claimCount(len(changes)), verb, *opts.registry)
		return 0
	}
	if err := writeAtomic(path, edited, info.Mode().Perm()); err != nil {
		return fail(errOut, "claims", err)
	}
	fmt.Fprintf(out, "claims %s: %s %s in %s; this records the author's status, not review or approval\n", action, claimCount(len(changes)), verb, *opts.registry)
	return 0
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
