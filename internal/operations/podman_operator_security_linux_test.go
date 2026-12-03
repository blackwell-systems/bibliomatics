//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An independently created, unowned container is never a cleanup target
// of discovery or initialization. The disposable fixture creates and
// removes its own full ID solely to exercise that denial.
func TestPodmanOperatorForeignInventory(t *testing.T) {
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" {
		t.Skip("requires disposable owner-service fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	mount := os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	image := os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE")
	preflight := PodmanPreflightConfig{Mount: mount, ImageID: image}
	report, err := InspectPodmanOperator(ctx, preflight)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Foreign inventory fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := OperatorConfig{
		Root: root, Store: filepath.Join(t.TempDir(), "jobs"), ImageID: image,
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true,
		Backend: "podman", RuntimeMount: mount, PodmanReport: &report,
	}
	binding, err := bindOperator(c)
	if err != nil {
		t.Fatal(err)
	}
	b := selectedParserBackend(binding.profile).(podmanParserExperiment)
	lock, err := b.lockScope()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectPodmanOperator(ctx, preflight); !errors.Is(err, ErrCapacity) {
		lock.Close()
		t.Fatal("diagnostic admitted during scope ownership", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	args, err := podmanCreateArgs(binding.profile, root, os.Geteuid(), os.Getegid())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := b.command(ctx, controlLimit, args...)
	id := strings.TrimSpace(string(raw))
	if err != nil || !digestPattern.MatchString(id) {
		t.Fatal("foreign fixture create ambiguous", err)
	}
	defer func() {
		if err := b.remove(id); err != nil {
			t.Error("fixture exact cleanup failed", err)
		}
	}()
	if _, err := InspectPodmanOperator(ctx, preflight); !errors.Is(err, ErrQuarantined) {
		t.Fatal("foreign inventory admitted by preflight", err)
	}
	if _, err := InitOperator(ctx, c); !errors.Is(err, ErrQuarantined) {
		t.Fatal("foreign inventory admitted by initialization", err)
	}
	if _, err := os.Stat(c.Store); !os.IsNotExist(err) {
		t.Fatal("denied initialization created durable store", err)
	}
	if current, err := b.list(ctx); err != nil || current != id {
		t.Fatal("diagnostic altered foreign inventory", current, err)
	}
}
