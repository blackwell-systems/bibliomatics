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

func parallelFixture(t *testing.T, constrained bool) (*managedParser, Config, StartRequest) {
	t.Helper()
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
	cfg.MaxRunning, cfg.MaxRetained = 2, 6
	budget := parserDemand(limits)
	for i := range budget {
		budget[i] *= 2
	}
	if constrained {
		budget[resourceMemory] = parserDemand(limits)[resourceMemory]
	}
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	m, err := newManagedParserWithSlots(s, root, p, names, limits, cfg.Registrations[0].Operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	input, err := CaptureInputs(context.Background(), root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("parallel-live-0001")
	req.InputSHA256 = input.Digest()
	return m, cfg, req
}

func TestParallelLiveDispatch(t *testing.T) {
	for _, constrained := range []bool{false, true} {
		name := "two-slots"
		if constrained {
			name = "memory-constrained"
		}
		t.Run(name, func(t *testing.T) {
			m, cfg, req := parallelFixture(t, constrained)
			live := startLiveOperator(&OperatorSession{manager: m})
			defer live.Close()
			a, err := live.Submit(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			waitLiveRunningContainer(t, live, a.Job.ID)
			req.Idempotency = "parallel-live-0002"
			b, err := live.Submit(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if !constrained {
				waitLiveRunningContainer(t, live, b.Job.ID)
			}
			req.Idempotency = "parallel-live-0003"
			c, err := live.Submit(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			// Observe the queue while the first container remains active.
			for _, id := range []string{b.Job.ID, c.Job.ID} {
				j, err := live.Status(id)
				if err != nil {
					t.Fatal(err)
				}
				if (id == c.Job.ID || constrained) && (j.State != Queued || j.Reservation != nil) {
					t.Fatal("capacity refusal did not retain queued job", j)
				}
			}
			if _, err := live.Cancel(a.Job.ID); err != nil {
				t.Fatal(err)
			}
			waitLive(t, live, a.Job.ID, func(j Job) bool { return j.State == Canceled })
			waitLiveRunningContainer(t, live, b.Job.ID)
			if !constrained {
				waitLiveRunningContainer(t, live, c.Job.ID)
			} else {
				j, err := live.Status(c.Job.ID)
				if err != nil || j.State != Queued {
					t.Fatal(j, err)
				}
			}
			if _, err := live.Cancel(b.Job.ID); err != nil {
				t.Fatal(err)
			}
			waitLive(t, live, b.Job.ID, func(j Job) bool { return j.State == Canceled })
			waitLiveRunningContainer(t, live, c.Job.ID)
			bj, err := live.Status(b.Job.ID)
			if err != nil {
				t.Fatal(err)
			}
			cj, err := live.Status(c.Job.ID)
			if err != nil || len(bj.History) < 2 || len(cj.History) < 2 || bj.History[1].Revision >= cj.History[1].Revision {
				t.Fatal("FIFO preparation order violated", bj.History, cj.History, err)
			}
			if err := live.Close(); err != nil {
				t.Fatal(err)
			}
			s, err := openStore(m.store.dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, id := range []string{a.Job.ID, b.Job.ID, c.Job.ID} {
				j, err := s.Status(id)
				if err != nil || j.State != Canceled || j.Reservation != nil {
					t.Fatal(j, err)
				}
			}
			if s.ledger.quarantined {
				t.Fatal("confirmed shutdown quarantined store")
			}
		})
	}
}

func TestParallelUncertainAttemptStopsPeer(t *testing.T) {
	m, cfg, req := parallelFixture(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Idempotency = "parallel-live-0002"
	b, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	first, err := m.prepare(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan dispatchOutcome, 1)
	go func() {
		j, err := m.complete(first)
		done <- dispatchOutcome{job: j, err: err}
	}()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var running Job
wait:
	for {
		select {
		case out := <-done:
			t.Fatal("peer ended before fault", out)
		case <-ctx.Done():
			t.Fatal("peer not observed running")
		case <-ticker.C:
			running, err = m.store.Status(a.ID)
			if err != nil {
				t.Fatal(err)
			}
			if running.ContainerID == "" {
				continue
			}
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+running.ContainerID, "--format", "{{.ID}}").Output()
			if err == nil && strings.TrimSpace(string(raw)) == running.ContainerID {
				break wait
			}
		}
	}
	second, err := m.prepare(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	// An unexpected existing attempt directory is an uncertainty fault.
	// Preserve it and retain the reservation, never overwrite it.
	if err := os.Mkdir(filepath.Join(m.store.dir, "work-"+b.ID), 0700); err != nil {
		t.Fatal(err)
	}
	fault, err := m.complete(second)
	if !errors.Is(err, ErrQuarantined) || fault.State != Interrupted || fault.Reservation == nil {
		t.Fatal(fault, err)
	}
	select {
	case peer := <-done:
		if peer.job.ID != a.ID || peer.job.State != Canceled || peer.job.Reservation != nil || errors.Is(peer.err, ErrQuarantined) {
			t.Fatal("peer cleanup failed", peer)
		}
	case <-ctx.Done():
		t.Fatal("peer was not stopped")
	}
	req.Idempotency = "parallel-live-0003"
	if _, _, err := m.admit(ctx, req); !errors.Is(err, ErrQuarantined) {
		t.Fatal("fresh admission allowed after uncertainty", err)
	}
	req.Idempotency = "parallel-live-0002"
	if j, replay, err := m.admit(ctx, req); err != nil || !replay || j.ID != b.ID || j.State != Interrupted {
		t.Fatal("interrupted replay lost", j, replay, err)
	}
	raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "-a", "--no-trunc", "--filter", "id="+running.ContainerID, "--format", "{{.ID}}").Output()
	if err != nil || len(raw) != 0 {
		t.Fatal("peer container remained", err)
	}
	if err := m.store.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	used, err := reservedResources(cfg, s.ledger.jobs)
	if err != nil || used != cfg.Resources.Demand || !s.ledger.quarantined {
		t.Fatal("uncertain reservation lost", used, err)
	}
}

func TestLiveDependencyFailure(t *testing.T) {
	m, cfg, req := parallelFixture(t, false)
	live := startLiveOperator(&OperatorSession{manager: m})
	defer live.Close()
	a, err := live.Submit(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, a.Job.ID)
	req.Idempotency = "parallel-live-0002"
	b, err := live.submitAfter(context.Background(), req, []string{a.Job.ID})
	if err != nil {
		t.Fatal(err)
	}
	// The second slot is free but the predecessor is still running.
	j, err := live.Status(b.Job.ID)
	if err != nil || j.State != Queued || j.Reservation != nil {
		t.Fatal(j, err)
	}
	req.Idempotency = "parallel-live-0003"
	c, err := live.submitAfter(context.Background(), req, []string{b.Job.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := live.Cancel(a.Job.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{b.Job.ID, c.Job.ID} {
		j := waitLive(t, live, id, func(j Job) bool { return j.State.Terminal() })
		if j.State != Canceled || j.ExecutionName != "" || j.Reservation != nil || len(j.History) != 2 {
			t.Fatal("dependent attempt started despite canceled ancestor", j)
		}
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, replay, err := s.admitAfter(req, "", []string{b.Job.ID})
	if err != nil || !replay || got.ID != c.Job.ID || got.State != Canceled {
		t.Fatal(got, replay, err)
	}
}
