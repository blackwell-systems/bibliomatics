package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/blackwell-systems/technical-book-toolkit/internal/service"
	"github.com/blackwell-systems/technical-book-toolkit/mcp/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	os.Exit(run())
}

func run() int {
	f := flag.NewFlagSet("booktool-mcp", flag.ContinueOnError)
	f.SetOutput(os.Stderr)
	root := f.String("root", "", "absolute trusted workspace root")
	plan := f.String("plan", "", "root-relative evidence plan")
	runDir := f.String("run-dir", "", "root-relative evidence run")
	edition := f.String("edition", "", "expected receipt edition")
	allow := f.String("allow", "", "explicit comma-separated MCP tool names or all-read")
	if err := f.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 || !filepath.IsAbs(*root) || *plan == "" || *runDir == "" || *edition == "" || *allow == "" {
		fmt.Fprintln(os.Stderr, "booktool-mcp: --root, --plan, --run-dir, --edition and --allow required")
		return 2
	}
	s, err := server.New(server.Config{Binding: service.Binding{Root: *root, Plan: *plan, Run: *runDir, Edition: *edition}, Allow: *allow})
	if err != nil {
		fmt.Fprintln(os.Stderr, "booktool-mcp:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := s.Run(ctx, &mcp.StdioTransport{MaxLineLength: server.MaxFrameBytes}); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "booktool-mcp:", err)
		return 1
	}
	return 0
}
