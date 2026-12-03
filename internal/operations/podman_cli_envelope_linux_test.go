//go:build linux

package operations

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A separately provisioned service runs the test owner inside the same
// aggregate slice as the payload and monitor. This observes inherited CLI
// membership, not every independently managed rootless runtime helper.
func TestPodmanCLIEnvelope(t *testing.T) {
	parent := os.Getenv("BOOKTOOL_PODMAN_AGGREGATE_CGROUP")
	if os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") != "1" || parent == "" {
		t.Skip("requires disposable user-systemd service")
	}
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil || !podmanOwnerMembership(parent, raw) {
		t.Fatal("test owner outside aggregate slice", err)
	}
	if err := checkPodmanAggregateLimits(parent); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// The CLI itself is launched directly, with the same fixed environment
	// and argv convention as the bounded command runner. Unshare runs a
	// sleeping process to allow independent kernel observations.
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	scope := podmanScope{Home: filepath.Join(fixture, "home"), GraphRoot: filepath.Join(fixture, "graph"), RunRoot: filepath.Join(fixture, "run")}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	cmd := exec.CommandContext(ctx, podmanExecutable, append(podmanLocalArgs(scope), "unshare", "/bin/sleep", "10")...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + scope.Home, "LANG=C", "LC_ALL=C",
		"XDG_RUNTIME_DIR=" + runtimeDir, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + runtimeDir + "/bus"}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = cmd.Wait()
		}
	}()
	cli, err := observePodmanProcess(cmd.Process.Pid)
	if err != nil || !podmanAggregateDescendant(parent, cli.Cgroup) {
		t.Fatal("actual CLI outside aggregate slice", cli, err)
	}
	// Follow direct children without assuming that all independently
	// managed helpers are descendants. Require a live child observation.
	deadline := time.Now().Add(5 * time.Second)
	var child podmanProcessObservation
	for time.Now().Before(deadline) {
		// Podman is multithreaded: children can belong to any task.
		tasks, err := os.ReadDir(filepath.Join("/proc", fmtPID(cli.PID), "task"))
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range tasks {
			children, err := os.ReadFile(filepath.Join("/proc", fmtPID(cli.PID), "task", task.Name(), "children"))
			if err != nil {
				continue
			}
			for _, field := range strings.Fields(string(children)) {
				pid, err := strconv.Atoi(field)
				if err != nil {
					t.Fatal(err)
				}
				observed, err := observePodmanProcess(pid)
				if err != nil {
					continue
				}
				if !podmanAggregateDescendant(parent, observed.Cgroup) {
					t.Fatal("observed CLI child outside aggregate", observed)
				}
				child = observed
			}
		}
		if child.PID != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if child.PID == 0 {
		t.Fatal("no live same-UID helper generation observed")
	}
	if err := cmd.Wait(); err != nil {
		waited = true
		t.Fatal(err)
	}
	waited = true
	for _, process := range []podmanProcessObservation{cli, child} {
		if err := waitPodmanProcessEnded(ctx, process); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("CLI and observed direct child were contained: %s %s", cli.Cgroup, child.Cgroup)
}

func fmtPID(pid int) string {
	return strconv.Itoa(pid)
}

func TestPodmanOwnerMembership(t *testing.T) {
	parent := "/user.slice/user-1000.slice/user@1000.service/bibliomatics.slice"
	path := parent + "/" + podmanOwnerService
	if !podmanOwnerMembership(parent, []byte("0::"+path+"\n")) {
		t.Fatal("exact owner service rejected")
	}
	for _, raw := range []string{"0::" + parent, "0::" + path + "-other", "0::" + path + "/nested", "0::" + parent + "/other.service", "0::" + path + "\n1:cpu:/else"} {
		if podmanOwnerMembership(parent, []byte(raw)) {
			t.Fatal("non-owner membership accepted", raw)
		}
	}
	b := podmanParserExperiment{owner: true, aggregate: podmanAggregatePolicy{Cgroup: "/not-a-real-slice", Identity: digest("a")}}
	if err := b.verifyOwner(); err == nil {
		t.Fatal("wrong live owner accepted")
	}
}
