package operatorcli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

// RunSQLiteMigration exposes only the reviewed one-way offline route. It
// never opens a normal source manager or retries an uncertain cutover.
func RunSQLiteMigration(args []string, out, errOut io.Writer, seed operations.SQLiteMigrationSeeder, factory operations.LocalStateProviderFactory) int {
	return runMigration(args, out, errOut, "sqlite", func(ctx context.Context, source, destination operations.OperatorConfig, stage string, resume bool) error {
		if seed == nil || factory == nil {
			return operations.ErrInvalid
		}
		if resume {
			return operations.ResumeExperimentalSQLiteActivation(ctx, source, destination, stage, factory)
		}
		return operations.MigrateExperimentalSQLite(ctx, source, destination, stage, seed, factory)
	})
}

// RemoteMigration invokes a trusted provider-specific cutover only after
// command validation; it never receives credentials from command arguments.
type RemoteMigration func(context.Context, operations.OperatorConfig, operations.OperatorConfig, string, bool) error

func RunRemoteMigration(args []string, out, errOut io.Writer, provider string, migrate RemoteMigration) int {
	if (provider != "postgres" && provider != "aws") || migrate == nil {
		return fail(errOut, "migrate", operations.ErrInvalid)
	}
	return runMigration(args, out, errOut, provider, migrate)
}

func runMigration(args []string, out, errOut io.Writer, provider string, migrate RemoteMigration) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintf(out, "Usage: bibliomatics-%s migrate <filesystem-to-%s|resume-filesystem-to-%s> [options]\n", provider, provider, provider)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	resume := args[0] == "resume-filesystem-to-"+provider
	if args[0] != "filesystem-to-"+provider && !resume {
		fmt.Fprintln(errOut, "migrate: unsupported route")
		return 2
	}
	f := flag.NewFlagSet("migrate "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindJobsFlags(f, "migration")
	stage := f.String("stage", "", "private absolute staging directory (dedicated ext4 for SQLite)")
	destination := f.String("destination", "", "absolute destination (stage + ."+provider+")")
	confirmation := "retire-filesystem-source"
	if resume {
		confirmation = "activate-retired-" + provider + "-destination"
	}
	confirm := f.String("confirm", "", "explicit authorization: "+confirmation)
	if err := f.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	c := *opts.cfg
	if f.NArg() != 0 || c.Root == "" || c.ImageID == "" || c.Entry == "" || len(*opts.inputs) == 0 || *opts.allow != "parse" ||
		(c.Backend != "" && c.Backend != "docker") || c.RuntimeMount != "" || *opts.profile != "" ||
		!filepath.IsAbs(c.Store) || filepath.Clean(c.Store) != c.Store || !filepath.IsAbs(*stage) || filepath.Clean(*stage) != *stage ||
		*destination != *stage+"."+provider || c.Store == *stage || c.Store == *destination ||
		*confirm != confirmation {
		fmt.Fprintf(errOut, "migrate: explicit Docker registration, source --store, --stage and --destination, and --confirm %s required\n", confirmation)
		return 2
	}
	c.Inputs, c.AllowParse = []string(*opts.inputs), true
	to := c
	to.Store = *destination
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := migrate(ctx, c, to, *stage, resume)
	if err != nil {
		fmt.Fprintln(errOut, "migrate: cutover not acknowledged; preserve source, stage and destination; do not retry or recreate")
		if provider != "sqlite" {
			return fail(errOut, "migrate", operations.ErrQuarantined)
		}
		return fail(errOut, "migrate", err)
	}
	if err := json.NewEncoder(out).Encode(struct {
		SchemaVersion int    `json:"schema_version"`
		Status        string `json:"status"`
	}{1, "cutover-complete"}); err != nil {
		fmt.Fprintln(errOut, "migrate: cutover committed but output failed; do not retry")
		return 1
	}
	return 0
}
