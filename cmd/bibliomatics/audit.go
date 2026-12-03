package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
	"io"
)

func auditBook(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("audit", flag.ContinueOnError)
	f.SetOutput(errOut)
	cliOpts := bindAuditFlags(f)
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	root := cliOpts.root
	entry := cliOpts.entry
	image := cliOpts.image
	attrs := *cliOpts.attrs
	if *root == "" || *entry == "" || *image == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "audit: --root, --entry and --image required")
		return 2
	}
	r, e := asciidoc.Audit(context.Background(), *root, *entry, *image, attrs)
	if e != nil {
		fmt.Fprintln(errOut, "audit:", e)
		return 2
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(r); e != nil {
		return fail(errOut, "audit", e)
	}
	if len(r.Findings) > 0 {
		return 1
	}
	return 0
}

type cliAuditOptions struct {
	root  *string
	entry *string
	image *string
	attrs *values
}

func bindAuditFlags(f *flag.FlagSet) cliAuditOptions {
	root := f.String("root", "", "prepared disposable checkout")
	entry := f.String("entry", "", "root-relative manuscript")
	image := f.String("image", "", "trusted local parser image")
	var attrs values
	f.Var(&attrs, "attribute", "parser attribute (repeatable)")
	return cliAuditOptions{
		root:  root,
		entry: entry,
		image: image,
		attrs: &attrs,
	}
}
