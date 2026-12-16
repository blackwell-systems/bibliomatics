package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/service"
	"github.com/blackwell-systems/bibliomatics/internal/studio"
)

func serveStudio(args []string, out, errOut io.Writer) (code int) {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindServeFlags(f)
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	root := opts.root
	plan := opts.plan
	runDir := opts.runDir
	edition := opts.edition
	allow := opts.allow
	if f.NArg() != 0 || *root == "" || *plan == "" || *runDir == "" || *edition == "" || *allow != "all-read" {
		fmt.Fprintln(errOut, "serve: --root, --plan, --run-dir, --edition and --allow all-read required")
		return 2
	}
	if (*opts.jobBinding == "") != (*opts.allowJobs == "") || (*opts.allowJobs != "" && *opts.allowJobs != "supervise") {
		fmt.Fprintln(errOut, "serve: --job-binding and --allow-jobs supervise must be supplied together")
		return 2
	}
	inspection, err := service.Bind(service.Binding{Root: *root, Plan: *plan, Run: *runDir, Edition: *edition, Capabilities: service.AllReadCapabilities})
	if err != nil {
		return fail(errOut, "serve", err)
	}
	if *opts.largeKnowledge {
		inspection = inspection.WithLargeKnowledge()
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fail(errOut, "serve", err)
	}
	defer listener.Close()
	var owner *operations.LiveOperator
	var handler *studio.Handler
	if *opts.jobBinding == "" {
		handler, err = studio.New(listener.Addr().String(), inspection)
	} else {
		cfg, bindingErr := readStudioJobBinding(*root, *opts.jobBinding)
		if bindingErr != nil {
			return fail(errOut, "serve", bindingErr)
		}
		owner, err = operations.OpenLiveOperator(cfg)
		if err != nil {
			return fail(errOut, "serve", err)
		}
		defer func() {
			if closeErr := owner.Close(); closeErr != nil {
				fmt.Fprintln(errOut, "serve: job owner shutdown requires operator attention")
				code = 1
			}
		}()
		jobs, bindErr := service.BindJobs(owner, service.AllJobCapabilities)
		if bindErr != nil {
			return fail(errOut, "serve", bindErr)
		}
		handler, err = studio.NewWithJobs(listener.Addr().String(), inspection, jobs)
	}
	if err != nil {
		return fail(errOut, "serve", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	if owner == nil {
		fmt.Fprintln(out, "Bibliomatics Studio (read-only). Open this private launch URL in your browser:")
	} else {
		fmt.Fprintln(out, "Bibliomatics Studio (explicit parser job supervision). Open this private inspection URL:")
	}
	fmt.Fprintln(out, handler.LaunchURL())
	fmt.Fprintln(out, "Keep the URL private. Ctrl+C stops Studio.")
	if owner != nil {
		fmt.Fprintln(out, "Private job credential (paste into Job supervision; do not share):")
		fmt.Fprintln(out, handler.JobLaunchToken())
		fmt.Fprintln(out, "Parser-only authority. Stopping Studio drains its job owner; interrupted cleanup requires recovery.")
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = server.Close()
		case <-done:
		}
	}()
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fail(errOut, "serve", err)
	}
	return 0
}

type cliServeOptions struct {
	largeKnowledge *bool
	root           *string
	plan           *string
	runDir         *string
	edition        *string
	allow          *string
	jobBinding     *string
	allowJobs      *string
}

func bindServeFlags(f *flag.FlagSet) cliServeOptions {
	largeKnowledge := f.Bool("large-knowledge", false, "use bounded large-document knowledge projection (higher memory use)")
	root := f.String("root", "", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	runDir := f.String("run-dir", "", "root-relative evidence run")
	edition := f.String("edition", "", "expected receipt edition")
	allow := f.String("allow", "", "explicit read-only authorization: all-read")
	jobBinding := f.String("job-binding", "", "trusted local parser job binding JSON (optional)")
	allowJobs := f.String("allow-jobs", "", "explicit parser job authority: supervise")
	return cliServeOptions{
		largeKnowledge: largeKnowledge,
		root:           root,
		plan:           plan,
		runDir:         runDir,
		edition:        edition,
		allow:          allow,
		jobBinding:     jobBinding,
		allowJobs:      allowJobs,
	}
}
