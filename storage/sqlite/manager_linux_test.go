//go:build linux && cgo

package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func TestSQLiteManagerIntegration(t *testing.T) {
	image := os.Getenv("BIBLIOMATICS_SQLITE_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires a disposable reviewed Docker parser image")
	}
	testSQLiteManager(t, image, "")
}

func TestSQLiteManagerPodmanIntegration(t *testing.T) {
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" {
		t.Skip("requires disposable rootless owner service")
	}
	image, mount := os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE"), os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	if image == "" || mount == "" {
		t.Fatal("incomplete rootless fixture")
	}
	testSQLiteManager(t, image, mount)
}

func testSQLiteManager(t *testing.T, image, mount string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= SQLite fixture\n\n== Verification\n\nVerified parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := operations.OperatorConfig{Root: root, Store: filepath.Join(t.TempDir(), "jobs"), ImageID: image,
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true}
	if mount != "" {
		cfg.Backend, cfg.RuntimeMount = "podman", mount
		report, err := operations.InspectPodmanOperator(ctx, operations.PodmanPreflightConfig{Mount: mount, ImageID: image})
		if err != nil {
			t.Fatal(err)
		}
		cfg.PodmanReport = &report
	}
	info, err := operations.InitExperimentalLocalProvider(ctx, cfg, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := operations.OpenOperator(cfg); err == nil {
		other.Close()
		t.Fatal("SQLite store opened with filesystem provider")
	}
	s, err := operations.OpenExperimentalLocalProvider(ctx, cfg, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if other, err := operations.OpenExperimentalLocalProvider(ctx, cfg, LocalFactory); !errors.Is(err, operations.ErrConflict) {
		if other != nil {
			other.Close()
		}
		t.Fatal("second manager accepted", err)
	}
	const key = "sqlite-manager-fixture-0001"
	out, err := s.Run(ctx, info.InputSHA256, key)
	if err != nil || out.Replay || out.Job.State != operations.Succeeded {
		t.Fatal(out, err)
	}
	receipt, err := s.Result(ctx, out.Job.ID)
	if err != nil || receipt.Receipt == nil {
		t.Fatal("missing receipt", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"state.json", "state.next"} {
		if _, err := os.Lstat(filepath.Join(cfg.Store, name)); !os.IsNotExist(err) {
			t.Fatal("filesystem state was written", name, err)
		}
	}
	s, err = operations.OpenExperimentalLocalProvider(ctx, cfg, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	replay, err := s.Run(ctx, info.InputSHA256, key)
	if err != nil || !replay.Replay || replay.Job.ID != out.Job.ID {
		t.Fatal("exact replay failed", replay, err)
	}
	again, err := s.Result(ctx, out.Job.ID)
	if err != nil || again.ReceiptSHA256 != receipt.ReceiptSHA256 {
		t.Fatal("receipt changed after database reopen", err)
	}
	list, err := s.List()
	if err != nil || len(list.Jobs) != 1 || list.Quarantined {
		t.Fatal(list, err)
	}
}
