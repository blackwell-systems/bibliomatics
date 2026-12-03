//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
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

func parallelRecoveryConfig(root workspace.Root, image string) (parserProfile, []string, SnapshotLimits, Config, error) {
	p, names, limits, cfg, err := recoveryFixture(root, image)
	cfg.MaxRunning, cfg.MaxRetained = 2, 6
	budget := parserDemand(limits)
	for i := range budget {
		budget[i] *= 2
	}
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	return p, names, limits, cfg, err
}

func TestParallelCrashHelper(t *testing.T) {
	dir := os.Getenv("BOOKTOOL_PARALLEL_CRASH_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	root, err := workspace.Open(os.Getenv("BOOKTOOL_PARALLEL_CRASH_ROOT"))
	if err != nil {
		t.Fatal(err)
	}
	p, names, limits, cfg, err := parallelRecoveryConfig(root, os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := newManagedParserWithSlots(s, root, p, names, limits, cfg.Registrations[0].Operation, 2)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	live := startLiveOperator(&OperatorSession{manager: m})
	defer live.Close()
	ctx := context.Background()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"parallel-crash-0001", "parallel-crash-0002"} {
		req := request(key)
		req.InputSHA256 = input.Digest()
		if _, err := live.Submit(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	// The parent observes both actual running containers before killing
	// this owner. No graceful close or synthetic interruption is used.
	time.Sleep(40 * time.Second)
	t.Fatal("parent did not terminate parallel owner")
}

func TestParallelProcessDeathRecovery(t *testing.T) {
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
	p, names, limits, cfg, err := parallelRecoveryConfig(root, image)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "jobs")
	cmd := exec.Command(os.Args[0], "-test.run=^TestParallelCrashHelper$")
	cmd.Env = append(os.Environ(), "BOOKTOOL_PARALLEL_CRASH_DIR="+dir, "BOOKTOOL_PARALLEL_CRASH_ROOT="+string(root))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var jobs []Job
wait:
	for {
		select {
		case <-ctx.Done():
			t.Fatal("two running persisted attempts not observed")
		case <-ticker.C:
			state, err := readStateFile(filepath.Join(dir, "state.json"))
			if err != nil || len(state.Jobs) != 2 {
				continue
			}
			a, b := state.Jobs[0].Job, state.Jobs[1].Job
			if a.State != Running || b.State != Running || a.Reservation == nil || b.Reservation == nil ||
				!digestPattern.MatchString(a.ContainerID) || !digestPattern.MatchString(b.ContainerID) || a.ContainerID == b.ContainerID {
				continue
			}
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "label=org.booktool.binding="+a.BindingSHA256, "--format", "{{.ID}}").Output()
			if err != nil {
				continue
			}
			ids := strings.Fields(string(raw))
			if len(ids) == 2 && ((ids[0] == a.ContainerID && ids[1] == b.ContainerID) || (ids[1] == a.ContainerID && ids[0] == b.ContainerID)) {
				jobs = []Job{a, b}
				break wait
			}
		}
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("parallel owner did not terminate abruptly")
	}
	s, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParserWithSlots(s, root, p, names, limits, cfg.Registrations[0].Operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, prior := range jobs {
		j, err := s.Status(prior.ID)
		if err != nil || j.State != Interrupted || j.ContainerID != prior.ContainerID || j.Reservation == nil {
			t.Fatal(j, err)
		}
		obs, err := m.reconcileInterrupted(context.Background(), j.ID)
		if err != nil || !obs.Absent || obs.ContainerID != prior.ContainerID {
			t.Fatal(obs, err)
		}
		j, err = s.Status(prior.ID)
		if err != nil || j.Recovery == nil || j.Reservation == nil || j.State != Interrupted {
			t.Fatal(j, err)
		}
		if _, err := s.readResult(j.ID); !errors.Is(err, ErrTransition) {
			t.Fatal("interrupted artifact exposed", err)
		}
	}
	used, err := reservedResources(cfg, s.ledger.jobs)
	if err != nil || used != cfg.Resources.Budget || !s.ledger.quarantined {
		t.Fatal("parallel uncertain charges lost", used, err)
	}
	seen := map[string]bool{}
	for _, key := range []string{"parallel-crash-0001", "parallel-crash-0002"} {
		req := request(key)
		req.InputSHA256 = jobs[0].InputSHA256
		j, replay, err := m.admit(context.Background(), req)
		if err != nil || !replay || j.State != Interrupted || seen[j.ID] {
			t.Fatal(j, replay, err)
		}
		seen[j.ID] = true
	}
	req := request("parallel-crash-0003")
	req.InputSHA256 = jobs[0].InputSHA256
	if _, _, err := m.admit(context.Background(), req); !errors.Is(err, ErrQuarantined) {
		t.Fatal("reconciled parallel store accepted new work", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, prior := range jobs {
		j, err := reopened.Status(prior.ID)
		if err != nil || j.Recovery == nil || j.Reservation == nil || j.State != Interrupted {
			t.Fatal("parallel recovery observation lost", j, err)
		}
	}
}

func inputMount(t *testing.T, j Job, store string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "container", "inspect", "--format", "{{json .Mounts}}", j.ContainerID).Output()
	if err != nil {
		t.Fatal(err)
	}
	var mounts []struct {
		Type        string
		Source      string
		Destination string
		RW          bool
	}
	if err := json.Unmarshal(raw, &mounts); err != nil {
		t.Fatal(err)
	}
	for _, mount := range mounts {
		if mount.Destination != "/input" {
			continue
		}
		parent := filepath.Join(store, "work-"+j.ID)
		relative, err := filepath.Rel(parent, mount.Source)
		if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || mount.RW || mount.Type != "bind" {
			t.Fatal("unexpected attempt mount", mount, err)
		}
		return mount.Source
	}
	t.Fatal("missing input mount")
	return ""
}

func TestParallelInputGenerations(t *testing.T) {
	m, cfg, req := parallelFixture(t, false)
	live := startLiveOperator(&OperatorSession{manager: m})
	defer live.Close()
	ctx := context.Background()
	a, err := live.Submit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, a.Job.ID)
	req.Idempotency = "parallel-input-0002"
	b, err := live.Submit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, b.Job.ID)
	aj, err := live.Status(a.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	bj, err := live.Status(b.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	ap, bp := inputMount(t, aj, m.store.dir), inputMount(t, bj, m.store.dir)
	if ap == bp {
		t.Fatal("attempts shared staging path")
	}
	for _, path := range []string{ap, bp} {
		stage, err := workspace.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		input, err := CaptureInputs(ctx, stage, m.names, m.limits)
		if err != nil || input.Digest() != req.InputSHA256 {
			t.Fatal("staged identity differs", err)
		}
	}
	if err := os.WriteFile(filepath.Join(string(m.root), "cancel.adoc"), []byte("= Changed generation\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{ap, bp} {
		raw, err := os.ReadFile(filepath.Join(path, "cancel.adoc"))
		if err != nil || string(raw) != "= Fixture\n" && string(raw) != "fixture" {
			t.Fatal("source mutation changed staged copy", string(raw), err)
		}
	}
	info, err := live.Input(ctx)
	if err != nil || info.InputSHA256 == req.InputSHA256 {
		t.Fatal("source mutation not detected", info, err)
	}
	req.InputSHA256, req.Idempotency = info.InputSHA256, "parallel-input-0003"
	c, err := live.Submit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := live.Cancel(a.Job.ID); err != nil {
		t.Fatal(err)
	}
	waitLive(t, live, a.Job.ID, func(j Job) bool { return j.State == Canceled })
	// Force the same admission guard directly, under the manager lock, to
	// prove incompatibility independently of dispatcher polling timing.
	m.mu.Lock()
	_, guardErr := m.store.prepareExecution(c.Job.ID, req.InputSHA256)
	m.mu.Unlock()
	if !errors.Is(guardErr, ErrCapacity) {
		t.Fatal("new generation allowed alongside old peer", guardErr)
	}
	cj, err := live.Status(c.Job.ID)
	if err != nil || cj.State != Queued || cj.Reservation != nil {
		t.Fatal(cj, err)
	}
	if _, err := live.Cancel(b.Job.ID); err != nil {
		t.Fatal(err)
	}
	bj = waitLive(t, live, b.Job.ID, func(j Job) bool { return j.State == Canceled })
	waitLiveRunningContainer(t, live, c.Job.ID)
	cj, err = live.Status(c.Job.ID)
	if err != nil || cj.History[1].Revision <= bj.History[len(bj.History)-1].Revision {
		t.Fatal("new generation started before prior cleanup", cj, err)
	}
	cp := inputMount(t, cj, m.store.dir)
	raw, err := os.ReadFile(filepath.Join(cp, "cancel.adoc"))
	if err != nil || string(raw) != "= Changed generation\n" {
		t.Fatal("new attempt did not stage new generation", string(raw), err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, j := range []Job{aj, bj, cj} {
		got, err := s.Status(j.ID)
		if err != nil || got.State != Canceled || got.Reservation != nil {
			t.Fatal(got, err)
		}
		if _, err := os.Stat(filepath.Join(s.dir, "work-"+j.ID)); !os.IsNotExist(err) {
			t.Fatal("attempt scratch remained", err)
		}
	}
}

func TestParallelAgentContention(t *testing.T) {
	m, cfg, req := parallelFixture(t, false)
	live := startLiveOperator(&OperatorSession{manager: m})
	defer live.Close()
	ctx := context.Background()
	a, err := live.Submit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, a.Job.ID)
	req.Idempotency = "contention-running-02"
	b, err := live.Submit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, b.Job.ID)
	type reply struct {
		admission Admission
		err       error
	}
	burst := func(shared bool) []reply {
		var wg sync.WaitGroup
		replies := make(chan reply, 32)
		for i := 0; i < cap(replies); i++ {
			r := req
			r.Idempotency = "contention-shared-01"
			if !shared {
				r.Idempotency = fmt.Sprintf("contention-unique-%04d", i)
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				admitted, err := live.Submit(ctx, r)
				replies <- reply{admitted, err}
			}()
		}
		wg.Wait()
		close(replies)
		out := make([]reply, 0, cap(replies))
		for r := range replies {
			out = append(out, r)
		}
		return out
	}
	sharedID, uniqueID := "", ""
	fresh := 0
	for _, r := range burst(true) {
		if r.err != nil || r.admission.Job.State != Queued {
			t.Fatal(r)
		}
		if sharedID == "" {
			sharedID = r.admission.Job.ID
		}
		if r.admission.Job.ID != sharedID {
			t.Fatal("duplicate shared admission")
		}
		if !r.admission.Replay {
			fresh++
		}
	}
	if fresh != 1 {
		t.Fatal("expected one shared admission", fresh)
	}
	denied := 0
	for _, r := range burst(false) {
		if errors.Is(r.err, ErrCapacity) {
			denied++
			continue
		}
		if r.err != nil || r.admission.Replay || uniqueID != "" || r.admission.Job.State != Queued {
			t.Fatal("queue overcommitted", r)
		}
		uniqueID = r.admission.Job.ID
	}
	if uniqueID == "" || denied != 31 {
		t.Fatal("unexpected contention outcomes", uniqueID, denied)
	}
	conflict := req
	conflict.Idempotency, conflict.InputSHA256 = "contention-shared-01", digest("f")
	if _, err := live.Submit(ctx, conflict); !errors.Is(err, ErrConflict) {
		t.Fatal("changed replay accepted under contention", err)
	}
	list, err := live.List()
	if err != nil || len(list.Jobs) != 4 || list.Quarantined {
		t.Fatal(list, err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, id := range []string{a.Job.ID, b.Job.ID, sharedID, uniqueID} {
		j, err := s.Status(id)
		if err != nil || j.State != Canceled || j.Reservation != nil {
			t.Fatal(j, err)
		}
	}
	for _, id := range []string{sharedID, uniqueID} {
		j, err := s.Status(id)
		if err != nil || j.ExecutionName != "" {
			t.Fatal("queued job launched during shutdown", j, err)
		}
	}
}

func TestParallelSuccessfulArtifacts(t *testing.T) {
	testParallelSuccessfulArtifacts(t, "", false)
}

func TestParallelBoundedStorageArtifacts(t *testing.T) {
	mount := os.Getenv("BOOKTOOL_TEST_STORAGE_MOUNT")
	if mount == "" {
		t.Skip("requires disposable dedicated ext4 mount")
	}
	testParallelSuccessfulArtifacts(t, mount, false)
}

func TestCombinedEnvelopeArtifacts(t *testing.T) {
	mount := os.Getenv("BOOKTOOL_TEST_COMBINED_ENVELOPE")
	if mount == "" {
		t.Skip("requires disposable combined resource envelopes")
	}
	testParallelSuccessfulArtifacts(t, mount, true)
}

func testParallelSuccessfulArtifacts(t *testing.T, mount string, combined bool) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires reviewed parser fixture image")
	}
	root, err := workspace.Open("../../examples/quickstart")
	if err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: image, entry: "book.adoc", hostEnvelope: combined}
	names := []string{"book.adoc", "hello.go"}
	limits := SnapshotLimits{Files: 2, FileBytes: 1 << 20, Bytes: 2 << 20}
	binding, reg, err := parserRegistration(root, p, names, limits, "refresh_snapshot")
	if err != nil {
		t.Fatal(err)
	}
	budget := parserDemand(limits)
	for i := range budget {
		budget[i] *= 2
	}
	cfg := Config{BindingSHA256: binding, Allowed: Parse, Registrations: []Registration{reg},
		MaxQueued: 2, MaxRunning: 2, MaxRetained: 4,
		Resources: &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}}
	var dir string
	if mount == "" {
		dir = filepath.Join(t.TempDir(), "jobs")
	} else {
		obs, err := inspectStorageEnvelope(mount)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Storage = &obs.storageEnvelope
		cfg.StorageNodes = storageInputNodes(names)
		cfg.Supervisor = combined
		dir = filepath.Join(mount, "jobs-parallel-success")
		defer os.RemoveAll(dir)
	}
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParserWithSlots(s, root, p, names, limits, reg.Operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("parallel-success-0001")
	req.InputSHA256 = input.Digest()
	a, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Idempotency = "parallel-success-0002"
	b, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	first, err := m.prepare(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if mount != "" {
		// The first reservation is durable but neither attempt has staged
		// files yet. Artificially consume free blocks until only one
		// worst-case attempt fits. The second start must be atomic.
		obs, err := inspectStorageEnvelope(mount)
		if err != nil {
			t.Fatal(err)
		}
		need, _, err := storagePeakHeadroom(cfg.Resources.Demand, cfg.Resources.Demand, cfg.StorageNodes)
		if err != nil || obs.AvailableBytes <= need || need < 1<<20 {
			t.Fatal("fixture cannot exercise headroom contention", obs, need, err)
		}
		fill := filepath.Join(mount, "parallel-headroom-fill")
		f, err := os.OpenFile(fill, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(fill)
		err = syscall.Fallocate(int(f.Fd()), 0, 0, int64(obs.AvailableBytes-need+(1<<20)))
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
		rev := s.revision
		if _, err := m.prepare(ctx, b.ID); !errors.Is(err, ErrCapacity) || s.revision != rev {
			t.Fatal("storage overcommit or partial transition", err)
		}
		j, err := s.Status(b.ID)
		if err != nil || j.State != Queued || j.Reservation != nil || j.ExecutionName != "" {
			t.Fatal("refused start changed durable identity", j, err)
		}
		if err := os.Remove(fill); err != nil {
			t.Fatal(err)
		}
	}
	second, err := m.prepare(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Both reservations are durable before either execution begins.
	used, err := reservedResources(cfg, s.ledger.jobs)
	if err != nil || used != budget {
		t.Fatal("both attempts were not reserved", used, err)
	}
	done := make(chan dispatchOutcome, 2)
	for _, attempt := range []preparedAttempt{first, second} {
		attempt := attempt
		go func() {
			job, err := m.complete(attempt)
			done <- dispatchOutcome{job: job, err: err}
		}()
	}
	var receipts []ParserInspection
	for i := 0; i < 2; i++ {
		select {
		case out := <-done:
			if out.err != nil || out.job.State != Succeeded || out.job.Reservation != nil {
				t.Fatal(out.job, out.err)
			}
			receipt, err := m.inspectResult(ctx, out.job.ID)
			if err != nil || receipt.Status != "current" || receipt.Receipt == nil {
				t.Fatal(receipt.Status, err)
			}
			receipts = append(receipts, receipt)
		case <-ctx.Done():
			t.Fatal("parallel parser did not complete")
		}
	}
	x, y := receipts[0], receipts[1]
	if x.JobID == y.JobID || x.ReceiptSHA256 == y.ReceiptSHA256 ||
		x.Receipt.ResultSHA256 == y.Receipt.ResultSHA256 ||
		x.Receipt.ContainerID == y.Receipt.ContainerID ||
		x.Receipt.DocumentSHA256 != y.Receipt.DocumentSHA256 ||
		string(x.Document) != string(y.Document) {
		t.Fatal("parallel result identity or deterministic bytes differ")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	m, err = newManagedParserWithSlots(reopened, root, p, names, limits, reg.Operation, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, prior := range receipts {
		got, err := m.inspectResult(ctx, prior.JobID)
		if err != nil || got.Status != "current" || got.ReceiptSHA256 != prior.ReceiptSHA256 {
			t.Fatal("parallel receipt changed across restart", got.Status, err)
		}
	}
	used, err = reservedResources(cfg, reopened.ledger.jobs)
	if err != nil || used != (resourceVector{}) || reopened.ledger.quarantined {
		t.Fatal("successful parallel attempts retained charges", used, err)
	}
}
