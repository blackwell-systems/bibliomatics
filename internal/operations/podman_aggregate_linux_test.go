//go:build linux

package operations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const podmanAggregateSlice = "bibliomatics.slice"

// This is an acceptance-only experiment, not a selectable profile. Verify
// kernel membership and limits independently of Podman's requested flags.
func podmanAggregateDescendant(parent, child string) bool {
	return parent != "/" && filepath.IsAbs(parent) && filepath.Clean(parent) == parent &&
		filepath.IsAbs(child) && filepath.Clean(child) == child &&
		strings.HasPrefix(child, parent+"/")
}

func checkPodmanAggregateLimits(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" ||
		filepath.Base(path) != podmanAggregateSlice {
		return ErrInvalid
	}
	dir := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(path, "/"))
	for name, want := range map[string]string{"memory.max": "1073741824", "memory.swap.max": "0", "pids.max": "128"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || strings.TrimSpace(string(raw)) != want {
			return fmt.Errorf("aggregate controller %s: unexpected value %q: %v", name, raw, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cpu.max"))
	if err != nil {
		return err
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 {
		return ErrInvalid
	}
	quota, err := strconv.ParseUint(fields[0], 10, 64)
	period, err2 := strconv.ParseUint(fields[1], 10, 64)
	if err != nil || err2 != nil || period == 0 || quota%period != 0 || quota/period != 2 {
		return fmt.Errorf("aggregate CPU quota mismatch: %q", raw)
	}
	return nil
}

func TestPodmanAggregateAncestry(t *testing.T) {
	parent := "/user.slice/user-1000.slice/user@1000.service/bibliomatics.slice"
	if !podmanAggregateDescendant(parent, parent+"/libpod-abc.scope") {
		t.Fatal("valid descendant rejected")
	}
	for _, child := range []string{parent, parent+"-other/libpod.scope", parent+"/../libpod.scope", "/libpod.scope", "relative"} {
		if podmanAggregateDescendant(parent, child) {
			t.Fatal("accepted unrelated cgroup", child)
		}
	}
}

func TestPodmanAggregateSlice(t *testing.T) {
	parent := os.Getenv("BOOKTOOL_PODMAN_AGGREGATE_CGROUP")
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if parent == "" || fixture == "" {
		t.Skip("requires disposable user-systemd aggregate slice")
	}
	if err := checkPodmanAggregateLimits(parent); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := podmanScope{Home: filepath.Join(fixture, "home"), GraphRoot: filepath.Join(fixture, "graph"), RunRoot: filepath.Join(fixture, "run")}
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := observePodmanScope(ctx, scope, executable)
	if err != nil {
		t.Fatal(err)
	}
	b := podmanParserExperiment{scope: scope, executable: executable, identity: identity}
	lock, err := b.lockScope()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if current, err := b.list(ctx); err != nil || current != "" {
		t.Fatal("nonempty runtime", current, err)
	}
	stage := t.TempDir()
	if err := os.WriteFile(filepath.Join(stage, "cancel.adoc"), []byte("= Aggregate probe\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE"), entry: "cancel.adoc"}
	args, err := podmanCreateArgs(p, stage, os.Geteuid(), os.Getegid())
	if err != nil {
		t.Fatal(err)
	}
	args = append([]string{"create", "--cgroups=enabled", "--cgroup-parent=" + podmanAggregateSlice}, args[1:]...)
	raw, err := b.command(ctx, controlLimit, args...)
	id := strings.TrimSpace(string(raw))
	if err != nil || !digestPattern.MatchString(id) {
		t.Fatal("aggregate probe create failed", err)
	}
	removed := false
	defer func() {
		if !removed {
			if err := b.remove(id); err != nil {
				t.Error("aggregate probe cleanup failed", err)
			}
		}
	}()
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		_, err := b.command(runCtx, parserOutputLimit, "start", "--attach", id)
		done <- err
	}()
	joined := false
	defer func() {
		cancel()
		if !joined {
			<-done
		}
	}()
	deadline, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	for {
		select {
		case err := <-done:
			joined = true
			t.Fatal("aggregate workload ended before observation", err)
		case <-deadline.Done():
			t.Fatal("aggregate workload did not start")
		default:
		}
		raw, err := b.command(deadline, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
		if err == nil && strings.TrimSpace(string(raw)) == id {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	payload, monitor, err := observePodmanWorkload(deadline, b, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("aggregate=%s payload=%s conmon=%s", parent, payload.Cgroup, monitor.Cgroup)
	if !podmanAggregateDescendant(parent, payload.Cgroup) || !podmanAggregateDescendant(parent, monitor.Cgroup) {
		t.Fatal("actual payload or conmon escaped the requested aggregate slice")
	}
	if err := checkPodmanAggregateLimits(parent); err != nil {
		t.Fatal(err)
	}
	cancel()
	err = <-done
	joined = true
	if err == nil || !errors.Is(err, ErrBackendUnavailable) {
		t.Fatal("unexpected attachment outcome on cancellation", err)
	}
	if err := b.remove(id); err != nil {
		t.Fatal(err)
	}
	removed = true
	cleanup, stopCleanup := context.WithTimeout(ctx, 10*time.Second)
	defer stopCleanup()
	for _, observed := range []podmanProcessObservation{payload, monitor} {
		if err := waitPodmanProcessEnded(cleanup, observed); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkPodmanAggregateLimits(parent); err != nil {
		t.Fatal(err)
	}
}
