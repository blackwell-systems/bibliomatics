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

	"github.com/blackwell-systems/bibliomatics/internal/service"
	"github.com/blackwell-systems/bibliomatics/internal/studio"
)

func serveStudio(args []string, out, errOut io.Writer) int {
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
	inspection, err := service.Bind(service.Binding{Root: *root, Plan: *plan, Run: *runDir, Edition: *edition, Capabilities: service.AllReadCapabilities})
	if err != nil {
		return fail(errOut, "serve", err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fail(errOut, "serve", err)
	}
	defer listener.Close()
	handler, err := studio.New(listener.Addr().String(), inspection)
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
	fmt.Fprintln(out, "Bibliomatics Studio (read-only). Open this private launch URL in your browser:")
	fmt.Fprintln(out, handler.LaunchURL())
	fmt.Fprintln(out, "Keep the URL private. Ctrl+C stops Studio.")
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
	root    *string
	plan    *string
	runDir  *string
	edition *string
	allow   *string
}

func bindServeFlags(f *flag.FlagSet) cliServeOptions {
	root := f.String("root", "", "trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	runDir := f.String("run-dir", "", "root-relative evidence run")
	edition := f.String("edition", "", "expected receipt edition")
	allow := f.String("allow", "", "explicit read-only authorization: all-read")
	return cliServeOptions{
		root:    root,
		plan:    plan,
		runDir:  runDir,
		edition: edition,
		allow:   allow,
	}
}
