//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func daemonService(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "sudo", append([]string{"-n", "systemctl"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatal("disposable daemon service operation failed", err, string(raw))
	}
}

// This test affects the daemon itself. Never select it on a developer,
// shared, self-hosted or production machine. It runs last on a disposable
// GitHub-hosted Linux runner with explicit opt-in.
func TestDaemonOutageRecovery(t *testing.T) {
	if os.Getenv("BOOKTOOL_TEST_DAEMON_OUTAGE") != "1" {
		t.Skip("requires disposable daemon outage acceptance runner")
	}
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Fatal("daemon outage acceptance requires a disposable hosted runner")
	}
	m, cfg, req := parallelFixture(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	j, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := m.prepare(ctx, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan dispatchOutcome, 1)
	go func() {
		job, err := m.complete(attempt)
		done <- dispatchOutcome{job, err}
	}()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var running Job
wait:
	for {
		select {
		case out := <-done:
			t.Fatal("attempt ended before outage", out)
		case <-ctx.Done():
			t.Fatal("running attempt not observed")
		case <-ticker.C:
			running, err = m.store.Status(j.ID)
			if err != nil {
				t.Fatal(err)
			}
			if running.ContainerID == "" || running.DaemonSHA256 == "" {
				continue
			}
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+running.ContainerID, "--format", "{{.ID}}").Output()
			if err == nil && string(raw) == running.ContainerID+"\n" {
				break wait
			}
		}
	}
	// Suspend only the daemon main process, not the running container or
	// manager. Ensure restoration even when an assertion fails.
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_ = exec.CommandContext(c, "sudo", "-n", "systemctl", "kill", "--signal=CONT", "--kill-whom=main", "docker.service").Run()
	})
	daemonService(t, "kill", "--signal=STOP", "--kill-whom=main", "docker.service")
	if _, err := m.cancelJob(j.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case out := <-done:
		if !errors.Is(out.err, ErrQuarantined) || out.job.State != Interrupted || out.job.Reservation == nil {
			t.Fatal("outage treated as confirmed cleanup", out)
		}
	case <-time.After(40 * time.Second):
		t.Fatal("daemon outage did not reach a bounded uncertain outcome")
	}
	if _, err := m.reconcileInterrupted(ctx, j.ID); !errors.Is(err, ErrQuarantined) {
		t.Fatal("unavailable daemon acknowledged absence", err)
	}
	interrupted, err := m.store.Status(j.ID)
	if err != nil || interrupted.Recovery != nil || interrupted.Reservation == nil {
		t.Fatal(interrupted, err)
	}
	daemonService(t, "kill", "--signal=CONT", "--kill-whom=main", "docker.service")
	// Restart the same engine using its existing data root. A replaced
	// engine is rejected; absence after restart is not proof of retry safety.
	daemonService(t, "restart", "docker.service")
	if err := m.store.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	reopened, err := newManagedParserWithSlots(s, m.root, m.profile, m.names, m.limits, m.operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	obs, err := reopened.reconcileInterrupted(ctx, j.ID)
	if err != nil || !obs.Absent || obs.ContainerID != running.ContainerID {
		t.Fatal("same-engine recovery failed after restart", obs, err)
	}
	got, replay, err := reopened.admit(ctx, req)
	if err != nil || !replay || got.ID != j.ID || got.State != Interrupted || got.Recovery == nil ||
		got.DaemonSHA256 != running.DaemonSHA256 || got.Reservation == nil {
		t.Fatal(got, replay, err)
	}
	req.Idempotency = "daemon-outage-new-01"
	if _, _, err := reopened.admit(ctx, req); !errors.Is(err, ErrQuarantined) {
		t.Fatal("daemon restart lifted quarantine", err)
	}
}
