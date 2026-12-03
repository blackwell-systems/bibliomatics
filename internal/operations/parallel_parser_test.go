//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

// Deliberately not an operator configuration path. Only the disposable
// integration test can construct a two-slot manager with the probe image.
func TestTwoSlotParserOverlap(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE")
	if image == "" {
		t.Skip("requires disposable isolation probe image")
	}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "cancel.adoc"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	p, names, limits, cfg, err := recoveryFixture(root, image)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxRunning, cfg.MaxRetained = 2, 4
	budget := parserDemand(limits)
	for i := range budget {
		budget[i] *= 2
	}
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := newManagedParser(s, root, p, names, limits, cfg.Registrations[0].Operation); !errors.Is(err, ErrDenied) {
		t.Fatal("single-slot constructor accepted parallel config", err)
	}
	m, err := newManagedParserWithSlots(s, root, p, names, limits, cfg.Registrations[0].Operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("parallel-fixture-0001")
	req.InputSHA256 = input.Digest()
	a, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Idempotency = "parallel-fixture-0002"
	b, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		job Job
		err error
	}
	done := make(chan outcome, 2)
	for _, j := range []Job{a, b} {
		id := j.ID
		go func() {
			job, err := m.run(ctx, id)
			done <- outcome{job, err}
		}()
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var first, second Job
wait:
	for {
		select {
		case out := <-done:
			t.Fatal("attempt ended before overlap", out.job, out.err)
		case <-ctx.Done():
			t.Fatal("two simultaneous containers were not observed")
		case <-ticker.C:
			first, err = s.Status(a.ID)
			if err != nil {
				t.Fatal(err)
			}
			second, err = s.Status(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			if first.State != Running || second.State != Running || first.ContainerID == "" || second.ContainerID == "" {
				continue
			}
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "label=org.booktool.binding="+first.BindingSHA256, "--format", "{{.ID}}").Output()
			if err == nil {
				ids := strings.Fields(string(raw))
				if len(ids) == 2 && ((ids[0] == first.ContainerID && ids[1] == second.ContainerID) || (ids[1] == first.ContainerID && ids[0] == second.ContainerID)) {
					break wait
				}
			}
		}
	}
	if first.Reservation == nil || second.Reservation == nil || first.ContainerID == second.ContainerID || first.ExecutionName == second.ExecutionName {
		t.Fatal("attempts do not have distinct durable identities", first, second)
	}
	if err := s.Close(); !errors.Is(err, ErrCapacity) {
		t.Fatal("released ownership during parallel work", err)
	}
	if err := s.holdRecovery(); !errors.Is(err, ErrCapacity) {
		t.Fatal("recovery raced active execution", err)
	}
	if _, err := m.cancelJob(a.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case out := <-done:
		if out.job.ID != a.ID || out.job.State != Canceled || out.job.Reservation != nil || errors.Is(out.err, ErrQuarantined) {
			t.Fatal("wrong attempt canceled", out.job, out.err)
		}
	case <-ctx.Done():
		t.Fatal("cancellation did not complete")
	}
	second, err = s.Status(b.ID)
	if err != nil || second.State != Running || second.CancelRequested || second.Reservation == nil {
		t.Fatal("peer attempt was affected by cancellation", second, err)
	}
	raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+second.ContainerID, "--format", "{{.ID}}").Output()
	if err != nil || strings.TrimSpace(string(raw)) != second.ContainerID {
		t.Fatal("peer container not still running", err)
	}
	if _, err := m.cancelJob(b.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case out := <-done:
		if out.job.ID != b.ID || out.job.State != Canceled || out.job.Reservation != nil || errors.Is(out.err, ErrQuarantined) {
			t.Fatal(out.job, out.err)
		}
	case <-ctx.Done():
		t.Fatal("peer cancellation did not complete")
	}
	for _, j := range []Job{first, second} {
		raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "-a", "--no-trunc", "--filter", "id="+j.ContainerID, "--format", "{{.ID}}").Output()
		if err != nil || len(raw) != 0 {
			t.Fatal("container remained", err)
		}
		if _, err := os.Stat(filepath.Join(s.dir, "work-"+j.ID)); !os.IsNotExist(err) {
			t.Fatal("scratch remained", err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	used, err := reservedResources(cfg, reopened.ledger.jobs)
	if err != nil || used != (resourceVector{}) || reopened.ledger.quarantined {
		t.Fatal("confirmed cancellation retained charges", used, err)
	}
}

// Exercise counted leases without needing a Docker daemon.
func TestTwoSlotLeaseExclusion(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxRunning, cfg.MaxRetained = 2, 4
	budget, limits := reservationFixture(t, 2)
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := 0; i < 2; i++ {
		if err := s.holdAttempt(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.holdAttempt(); !errors.Is(err, ErrCapacity) {
		t.Fatal("third lease accepted", err)
	}
	s.releaseAttempt()
	if err := s.Close(); !errors.Is(err, ErrCapacity) {
		t.Fatal("remaining lease did not retain owner", err)
	}
	if err := s.holdRecovery(); !errors.Is(err, ErrCapacity) {
		t.Fatal("recovery allowed during remaining lease", err)
	}
	s.releaseAttempt()
	if err := s.holdRecovery(); err != nil {
		t.Fatal(err)
	}
	if err := s.holdAttempt(); !errors.Is(err, ErrCapacity) {
		t.Fatal("attempt allowed during recovery", err)
	}
	if err := s.Close(); !errors.Is(err, ErrCapacity) {
		t.Fatal("recovery did not retain owner", err)
	}
	s.releaseRecovery()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}
