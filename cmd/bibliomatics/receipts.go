package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/receipt"
)

type cliReceiptOptions struct {
	dir   *string
	fresh *bool
}

func bindReceiptFlags(f *flag.FlagSet) cliReceiptOptions {
	return cliReceiptOptions{
		dir:   f.String("receipts", "", "reuse a stored result when inputs, parameters and tools are unchanged; store results in this directory"),
		fresh: f.Bool("fresh", false, "with --receipts, run the check even when a receipt exists (and store the new result)"),
	}
}

// withReceipt runs check (which fills result) unless a verified receipt for
// key exists in the receipt directory, in which case result is decoded from
// it. Without a directory it simply runs. It reports reuse on errOut; the
// result itself is the same either way.
func withReceipt(errOut io.Writer, name string, o cliReceiptOptions, key func() (receipt.Key, error), result any, check func() error) error {
	if o.dir == nil || *o.dir == "" {
		return check()
	}
	store, err := receipt.Open(*o.dir)
	if err != nil {
		return err
	}
	k, err := key()
	if err != nil {
		return err
	}
	digest, err := k.Digest()
	if err != nil {
		return err
	}
	if !*o.fresh {
		ok, err := store.Load(k, result)
		switch {
		case errors.Is(err, receipt.ErrCorrupt):
			fmt.Fprintf(errOut, "%s: receipt %s failed verification; running the check\n", name, digest)
		case err != nil:
			return err
		case ok:
			fmt.Fprintf(errOut, "%s: reused receipt %s\n", name, digest)
			return nil
		}
	}
	if err := check(); err != nil {
		return err
	}
	if err := store.Save(k, result); err != nil {
		return err
	}
	fmt.Fprintf(errOut, "%s: stored receipt %s\n", name, digest)
	return nil
}
