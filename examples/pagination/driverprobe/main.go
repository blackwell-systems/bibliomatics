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
	"path/filepath"
	"sync"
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
	tabs := flag.Int("tabs", 0, "optional: render the entry this many times concurrently in one browser and report timings and process counts")
	isolated := flag.Bool("isolated", false, "with --tabs: give each render a browser context of its own")
	shown := flag.Bool("shown-targets", false, "inspect with driver.ShownTargetsScript (every target's top on its page)")
	single := flag.Bool("single-doc", false, "render only the entry (bookMode=false), as the CLI's --single-doc")
	flag.Parse()
	if *browser == "" || *viewerLib == "" || *entry == "" || *out == "" || *report == "" {
		fmt.Fprintln(os.Stderr, "driverprobe: --browser, --viewer-lib, --entry, --out and --report are required")
		os.Exit(2)
	}
	opts := driver.Options{Entry: *entry, Port: *port, ViewerLib: *viewerLib, SingleDocument: *single}
	if *shown {
		opts.Inspect = driver.ShownTargetsScript
	}
	if *inspect != "" {
		b, err := os.ReadFile(*inspect)
		if err != nil {
			fail(err)
		}
		opts.Inspect = string(b)
	}
	ctx := context.Background()
	if *tabs > 0 {
		concurrency(ctx, *browser, *viewerLib, *entry, *port, *tabs, *isolated, *out, *report)
		return
	}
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

// concurrency renders entry tabs times sequentially, then tabs times at
// once, in one browser with one shared server, sampling the browser's
// process types while the concurrent renders run.
func concurrency(ctx context.Context, browser, viewerLib, entry string, port, tabs int, isolated bool, out, report string) {
	b, err := driver.Launch(ctx, browser)
	if err != nil {
		fail(err)
	}
	defer b.Close()
	abs, err := filepath.Abs(entry)
	if err != nil {
		fail(err)
	}
	srv, err := driver.StartServer(port, filepath.Dir(abs), viewerLib)
	if err != nil {
		fail(err)
	}
	defer srv.Close()
	render := func() (float64, error) {
		began := time.Now()
		res, err := driver.Render(ctx, b, driver.Options{Entry: abs, Server: srv, IsolatedContext: isolated})
		if err != nil {
			return 0, err
		}
		if out != "" {
			if err := driver.WriteFile(out, res.PDF); err != nil {
				return 0, err
			}
		}
		return time.Since(began).Seconds(), nil
	}
	// One warm-up render, then the sequential baseline.
	if _, err := render(); err != nil {
		fail(err)
	}
	var sequential []float64
	for i := 0; i < tabs; i++ {
		sec, err := render()
		if err != nil {
			fail(err)
		}
		sequential = append(sequential, sec)
	}
	idle, _ := b.ProcessTypes()
	peak := map[string]int{}
	stop := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		for {
			if counts, err := b.ProcessTypes(); err == nil {
				for k, v := range counts {
					peak[k] = max(peak[k], v)
				}
			}
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	began := time.Now()
	concurrent := make([]float64, tabs)
	errs := make([]error, tabs)
	var wg sync.WaitGroup
	for i := 0; i < tabs; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			concurrent[i], errs[i] = render()
		}(i)
	}
	wg.Wait()
	wall := time.Since(began).Seconds()
	close(stop)
	<-sampled
	for _, e := range errs {
		if e != nil {
			fail(e)
		}
	}
	rec := map[string]any{"tabs": tabs, "isolated": isolated, "sequential_seconds": sequential,
		"concurrent_seconds": concurrent, "concurrent_wall_seconds": wall, "process_types_idle": idle,
		"process_types_peak": peak, "browser_args": b.Args}
	data, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(report, append(data, '\n'), 0o644); err != nil {
		fail(err)
	}
}
