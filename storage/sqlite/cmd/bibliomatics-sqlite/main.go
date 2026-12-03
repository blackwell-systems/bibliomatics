//go:build linux && cgo

// bibliomatics-sqlite is a separate experimental foreground operator.
// The default Bibliomatics executable never imports the SQLite driver.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/blackwell-systems/bibliomatics/internal/operatorcli"
	"github.com/blackwell-systems/bibliomatics/storage/sqlite"
)

func run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: bibliomatics-sqlite <jobs|migrate> [options]")
		return 2
	}
	switch args[0] {
	case "help", "--help", "-h":
		return operatorcli.RunSQLite([]string{"--help"}, out, errOut, sqlite.LocalFactory)
	case "jobs":
		return operatorcli.RunSQLite(args[1:], out, errOut, sqlite.LocalFactory)
	case "migrate":
		return operatorcli.RunSQLiteMigration(args[1:], out, errOut, sqlite.SeedMigration, sqlite.LocalFactory)
	default:
		fmt.Fprintln(errOut, "bibliomatics-sqlite: only experimental jobs and offline migration are available")
		return 2
	}
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
