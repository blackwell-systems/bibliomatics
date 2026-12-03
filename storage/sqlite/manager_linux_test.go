//go:build linux && cgo

package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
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

// This dedicated disposable mount fixture measures the actual manager's
// retained filesystem allocation, including the optional state provider.
// It does not enable the existing bounded manager profile.
func TestSQLiteManagerDedicatedMount(t *testing.T) {
	mount := os.Getenv("BIBLIOMATICS_SQLITE_MANAGER_MOUNT")
	image := os.Getenv("BIBLIOMATICS_SQLITE_PARSER_IMAGE")
	if mount == "" || image == "" {
		t.Skip("requires disposable dedicated ext4 and reviewed Docker image")
	}
	var before syscall.Statfs_t
	if err := syscall.Statfs(mount, &before); err != nil {
		t.Fatal(err)
	}
	if before.Type != 0xef53 || before.Frsize != 4096 || before.Blocks*uint64(before.Frsize) > 512<<20 {
		t.Fatal("unexpected fixture mount")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Dedicated store fixture\n\n== Verification\n\nVerified parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cfg := operations.OperatorConfig{Root: root, Store: filepath.Join(mount, "manager"), ImageID: image,
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true}
	info, err := operations.InitExperimentalBoundedLocalProvider(ctx, cfg, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	if wrong, err := operations.OpenExperimentalLocalProvider(ctx, cfg, LocalFactory); err == nil {
		wrong.Close()
		t.Fatal("bounded store opened with unbounded configuration")
	}
	s, err := operations.OpenExperimentalBoundedLocalProvider(ctx, cfg, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	out, err := s.Run(ctx, info.InputSHA256, "sqlite-dedicated-mount-0001")
	if err != nil || out.Replay || out.Job.State != operations.Succeeded {
		t.Fatal(out, err)
	}
	result, err := s.Result(ctx, out.Job.ID)
	if err != nil || result.Receipt == nil {
		t.Fatal("missing receipt", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var after syscall.Statfs_t
	if err := syscall.Statfs(mount, &after); err != nil {
		t.Fatal(err)
	}
	if before.Bavail <= after.Bavail || before.Ffree <= after.Ffree {
		t.Fatal("no retained physical allocation observed")
	}
	t.Logf("retained_bytes=%d retained_inodes=%d", (before.Bavail-after.Bavail)*uint64(before.Frsize), before.Ffree-after.Ffree)
	reopened, err := operations.OpenExperimentalBoundedLocalProvider(ctx, cfg, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replay, err := reopened.Run(ctx, info.InputSHA256, "sqlite-dedicated-mount-0001")
	if err != nil || !replay.Replay || replay.Job.ID != out.Job.ID {
		t.Fatal("replay mismatch", replay, err)
	}
	pressure := filepath.Join(mount, "admission-pressure")
	f, err := os.OpenFile(pressure, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(pressure)
	var free syscall.Statfs_t
	if err := syscall.Statfs(mount, &free); err != nil {
		f.Close()
		t.Fatal(err)
	}
	freeBytes := int64(free.Bavail) * int64(free.Frsize)
	if freeBytes <= 128<<20 {
		f.Close()
		t.Fatal("fixture starts below admission budget")
	}
	if err := syscall.Fallocate(int(f.Fd()), 0, 0, freeBytes-(64<<20)); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Run(ctx, info.InputSHA256, "sqlite-dedicated-mount-0002"); !errors.Is(err, operations.ErrCapacity) {
		t.Fatal("new admission accepted under physical pressure", err)
	}
	replay, err = reopened.Run(ctx, info.InputSHA256, "sqlite-dedicated-mount-0001")
	if err != nil || !replay.Replay || replay.Job.ID != out.Job.ID {
		t.Fatal("pressure lost exact replay", replay, err)
	}
	list, err := reopened.List()
	if err != nil || list.Quarantined || len(list.Jobs) != 1 {
		t.Fatal("pressure changed durable history", list, err)
	}
	if err := os.Remove(pressure); err != nil {
		t.Fatal(err)
	}
	newRun, err := reopened.Run(ctx, info.InputSHA256, "sqlite-dedicated-mount-0002")
	if err != nil || newRun.Replay || newRun.Job.State != operations.Succeeded {
		t.Fatal("reviewed fresh admission after pressure removal failed", newRun, err)
	}
	again, err := reopened.Result(ctx, out.Job.ID)
	if err != nil || again.ReceiptSHA256 != result.ReceiptSHA256 {
		t.Fatal("receipt changed", err)
	}
}
