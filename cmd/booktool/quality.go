package main

import (
	"bytes"
	"flag"
	"fmt"
	"github.com/blackwell-systems/technical-book-toolkit/internal/quality"
	"io"
)

func summarizeQuality(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("quality", flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("build-dir", "build", "report directory")
	j := f.String("json", "", "JSON output")
	h := f.String("html", "", "HTML output")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *j == "" || *h == "" || f.NArg() != 0 {
		fmt.Fprintln(errOut, "quality: --json and --html required")
		return 2
	}
	r, e := quality.Summarize(*dir)
	if e != nil {
		return fail(errOut, "quality", e)
	}
	var b bytes.Buffer
	if e = quality.RenderHTML(&b, r); e != nil {
		return fail(errOut, "quality", e)
	}
	if e = writeJSON(*j, r); e != nil {
		return fail(errOut, "quality", e)
	}
	if e = writeFile(*h, b.Bytes()); e != nil {
		return fail(errOut, "quality", e)
	}
	return 0
}
