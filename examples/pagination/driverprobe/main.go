// Command driverprobe renders one HTML entry with the research renderer
// driver (internal/driver) and records what it read from the viewer. It is
// the D0 spike tool of docs/architecture/renderer-driver-design.md; run it
// on a hosted runner only (.github/workflows/driver-spike.yml).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

func main() {
	browser := flag.String("browser", "", "Chrome for Testing executable")
	viewerLib := flag.String("viewer-lib", "", "installed @vivliostyle/viewer/lib directory")
	entry := flag.String("entry", "", "entry HTML file")
	port := flag.Int("port", 14571, "port; destination names embed it")
	out := flag.String("out", "", "post-processed PDF")
	raw := flag.String("raw", "", "optional: the browser's PDF before post-processing")
	report := flag.String("report", "", "JSON report")
	inspect := flag.String("inspect", "", "optional: file with a JavaScript expression evaluated after layout")
	flag.Parse()
	if *browser == "" || *viewerLib == "" || *entry == "" || *out == "" || *report == "" {
		fmt.Fprintln(os.Stderr, "driverprobe: --browser, --viewer-lib, --entry, --out and --report are required")
		os.Exit(2)
	}
	opts := driver.Options{Entry: *entry, Port: *port, ViewerLib: *viewerLib}
	if *inspect != "" {
		b, err := os.ReadFile(*inspect)
		if err != nil {
			fail(err)
		}
		opts.Inspect = string(b)
	}
	ctx := context.Background()
	began := time.Now()
	b, err := driver.Launch(ctx, *browser)
	if err != nil {
		fail(err)
	}
	launched := time.Since(began).Seconds()
	res, err := driver.Render(ctx, b, opts)
	b.Close()
	if err != nil {
		fail(err)
	}
	if err := driver.WriteFile(*out, res.PDF); err != nil {
		fail(err)
	}
	if *raw != "" {
		if err := driver.WriteFile(*raw, res.RawPDF); err != nil {
			fail(err)
		}
	}
	rec := map[string]any{"result": res, "seconds": res.Seconds, "launch_seconds": launched,
		"total_seconds": time.Since(began).Seconds(), "browser_args": b.Args, "viewer_url": driver.ViewerURL(*port, *entry)}
	data, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(*report, append(data, '\n'), 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "driverprobe:", err)
	os.Exit(1)
}
