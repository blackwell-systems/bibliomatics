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
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "Usage: bibliomatics-sqlite migrate <filesystem-to-sqlite|resume-filesystem-to-sqlite> [options]")
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	resume := args[0] == "resume-filesystem-to-sqlite"
	if args[0] != "filesystem-to-sqlite" && !resume {
		fmt.Fprintln(errOut, "migrate: unsupported route")
		return 2
	}
	f := flag.NewFlagSet("migrate "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	opts := bindJobsFlags(f, "migration")
	stage := f.String("stage", "", "new private absolute staging directory on dedicated ext4 mount")
	destination := f.String("destination", "", "new absolute destination (stage + .sqlite)")
	confirmation := "retire-filesystem-source"
	if resume {
		confirmation = "activate-retired-sqlite-destination"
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
		*destination != *stage+".sqlite" || c.Store == *stage || c.Store == *destination ||
		*confirm != confirmation {
		fmt.Fprintf(errOut, "migrate: explicit Docker registration, source --store, --stage and --destination, and --confirm %s required\n", confirmation)
		return 2
	}
	if seed == nil || factory == nil {
		return fail(errOut, "migrate", operations.ErrInvalid)
	}
	c.Inputs, c.AllowParse = []string(*opts.inputs), true
	to := c
	to.Store = *destination
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	if resume {
		err = operations.ResumeExperimentalSQLiteActivation(ctx, c, to, *stage, factory)
	} else {
		err = operations.MigrateExperimentalSQLite(ctx, c, to, *stage, seed, factory)
	}
	if err != nil {
		fmt.Fprintln(errOut, "migrate: cutover not acknowledged; preserve source, stage and destination; do not retry or recreate")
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
