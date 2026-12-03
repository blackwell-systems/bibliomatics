//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func managedFixture(t *testing.T, image string) (*managedParser, Config) {
	t.Helper()
	root, err := workspace.Open("../../examples/quickstart")
	if err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: image, entry: "book.adoc"}
	names := []string{"book.adoc", "hello.go"}
	limits := SnapshotLimits{Files: 2, FileBytes: 1 << 20, Bytes: 2 << 20}
	binding, reg, err := parserRegistration(root, p, names, limits, "refresh_snapshot")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{BindingSHA256: binding, Allowed: Parse, Registrations: []Registration{reg},
		MaxQueued: 2, MaxRunning: 1, MaxRetained: 3,
		Resources: &ResourcePolicy{Budget: parserDemand(limits), Demand: parserDemand(limits)}}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	m, err := newManagedParser(s, root, p, names, limits, reg.Operation)
	if err != nil {
		t.Fatal(err)
	}
	return m, cfg
}

func TestManagedParserBinding(t *testing.T) {
	m, _ := managedFixture(t, "sha256:"+digest("a"))
	p := m.profile
	p.imageID = "sha256:" + digest("b")
	if _, err := newManagedParser(m.store, m.root, p, m.names, m.limits, m.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("accepted changed toolchain", err)
	}
	if _, err := newManagedParser(m.store, m.root, m.profile, []string{"book.adoc"}, m.limits, m.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("accepted changed allowlist", err)
	}
	ctx := context.Background()
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, replay, err := m.admit(ctx, req)
	if err != nil || replay || j.State != Queued {
		t.Fatal(j, replay, err)
	}
	j, err = m.store.prepareExecution(j.ID, input.Digest())
	if err != nil || j.ExecutionName != "booktool-job-"+j.ID {
		t.Fatal(j, err)
	}
	j, err = m.store.recordContainer(j.ID, digest("c"))
	if err != nil || j.ContainerID != digest("c") {
		t.Fatal(j, err)
	}
	if _, err := m.store.recordContainer(j.ID, digest("d")); !errors.Is(err, ErrTransition) {
		t.Fatal("container identity overwritten", err)
	}
}

func TestManagedParserIntegration(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires the reviewed parser fixture image")
	}
	m, cfg := managedFixture(t, image)
	ctx := context.Background()
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, replay, err := m.admit(ctx, req)
	if err != nil || replay {
		t.Fatal(j, replay, err)
	}
	done, err := m.run(ctx, j.ID)
	if err != nil || done.State != Succeeded || done.Reservation != nil || !digestPattern.MatchString(done.ContainerID) {
		t.Fatal(done, err)
	}
	if _, err := os.Stat(filepath.Join(m.store.dir, "work-"+j.ID)); !os.IsNotExist(err) {
		t.Fatal("attempt scratch remained", err)
	}
	firstReceipt, err := m.inspectResult(ctx, j.ID)
	if err != nil || firstReceipt.Status != "current" || firstReceipt.Receipt.Scope != "controlled-parser-only" {
		t.Fatal(firstReceipt.Status, err)
	}
	if err := m.store.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(m.store.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	recovered, replay, err := s.Admit(req, "")
	if err != nil || !replay || recovered.ID != j.ID || recovered.ContainerID != done.ContainerID || recovered.State != Succeeded {
		t.Fatal(recovered, replay, err)
	}
	a, err := s.readResult(j.ID)
	if err != nil || validateParserDocument(a.Document, m.profile.entry, m.names) != nil {
		t.Fatal("missing durable real parser artifact", err)
	}
	reopened, err := newManagedParser(s, m.root, m.profile, m.names, m.limits, m.operation)
	if err != nil {
		t.Fatal(err)
	}
	secondReceipt, err := reopened.inspectResult(ctx, j.ID)
	if err != nil || secondReceipt.Status != "current" || secondReceipt.ReceiptSHA256 != firstReceipt.ReceiptSHA256 {
		t.Fatal("receipt identity changed across restart", err)
	}
}

func recoveryFixture(root workspace.Root, image string) (parserProfile, []string, SnapshotLimits, Config, error) {
	p := parserProfile{imageID: image, entry: "cancel.adoc"}
	names := []string{"cancel.adoc"}
	limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
	binding, reg, err := parserRegistration(root, p, names, limits, "refresh_snapshot")
	cfg := Config{BindingSHA256: binding, Allowed: Parse, Registrations: []Registration{reg},
		MaxQueued: 2, MaxRunning: 1, MaxRetained: 3,
		Resources: &ResourcePolicy{Budget: parserDemand(limits), Demand: parserDemand(limits)}}
	return p, names, limits, cfg, err
}

func TestManagedParserCrashHelper(t *testing.T) {
	dir := os.Getenv("BOOKTOOL_MANAGED_CRASH_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	root, err := workspace.Open(os.Getenv("BOOKTOOL_MANAGED_CRASH_ROOT"))
	if err != nil {
		t.Fatal(err)
	}
	p, names, limits, cfg, err := recoveryFixture(root, os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParser(s, root, p, names, limits, cfg.Registrations[0].Operation)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	// The parent kills this process only after observing a persisted ID
	// and an actually running container on the disposable daemon.
	_, err = m.run(ctx, j.ID)
	t.Fatal("manager exited before process-death probe", err)
}

func TestManagedParserProcessDeath(t *testing.T) {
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
	dir := filepath.Join(t.TempDir(), "jobs")
	p, names, limits, cfg, err := recoveryFixture(root, image)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestManagedParserCrashHelper$")
	cmd.Env = append(os.Environ(), "BOOKTOOL_MANAGED_CRASH_DIR="+dir, "BOOKTOOL_MANAGED_CRASH_ROOT="+string(root))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var job Job
wait:
	for {
		select {
		case <-ctx.Done():
			t.Fatal("running persisted attempt not observed")
		case <-ticker.C:
			state, err := readStateFile(filepath.Join(dir, "state.json"))
			if err != nil || len(state.Jobs) != 1 {
				continue
			}
			candidate := state.Jobs[0].Job
			if candidate.State != Running || candidate.Reservation == nil || !digestPattern.MatchString(candidate.ContainerID) {
				continue
			}
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+candidate.ContainerID, "--format", "{{.ID}}").Output()
			if err == nil && string(raw) == candidate.ContainerID+"\n" {
				job = candidate
				break wait
			}
		}
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("manager did not terminate abruptly")
	}
	s, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	recovered, err := s.Status(job.ID)
	if err != nil || recovered.State != Interrupted || recovered.Reservation == nil || *recovered.Reservation != cfg.Resources.Demand || recovered.ContainerID != job.ContainerID {
		t.Fatal(recovered, err)
	}
	m, err := newManagedParser(s, root, p, names, limits, cfg.Registrations[0].Operation)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := m.reconcileInterrupted(context.Background(), job.ID)
	if err != nil || !observation.Absent || observation.ContainerID != job.ContainerID {
		t.Fatal(observation, err)
	}
	recovered, err = s.Status(job.ID)
	if err != nil || recovered.Reservation == nil || recovered.Recovery == nil || !recovered.Recovery.Absent || recovered.History[len(recovered.History)-1].Kind != "reconciled" {
		t.Fatal("cleanup observation was not committed", err)
	}
	revision := s.revision
	if again, err := m.reconcileInterrupted(context.Background(), job.ID); err != nil || !again.Absent || again.Removed || s.revision != revision {
		t.Fatal("cleanup replay changed durable history", again, err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = job.InputSHA256
	replayed, replay, err := m.admit(context.Background(), req)
	if err != nil || !replay || replayed.ID != job.ID || replayed.State != Interrupted {
		t.Fatal(replayed, replay, err)
	}
	req.Idempotency = "ffffffffffffffff"
	if _, _, err := m.admit(context.Background(), req); !errors.Is(err, ErrQuarantined) {
		t.Fatal("cleanup observation lifted quarantine", err)
	}
	if _, err := s.readResult(job.ID); !errors.Is(err, ErrTransition) {
		t.Fatal("interrupted result exposed", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err = reopened.Status(job.ID)
	if err != nil || recovered.State != Interrupted || recovered.Reservation == nil || recovered.Recovery == nil || recovered.Recovery.Revision != revision {
		t.Fatal("recovery observation did not survive restart", err)
	}
}

func TestManagedParserStaleAdmission(t *testing.T) {
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(string(root), "cancel.adoc")
	if err := os.WriteFile(filename, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	p, names, limits, cfg, err := recoveryFixture(root, "sha256:"+digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParser(s, root, p, names, limits, cfg.Registrations[0].Operation)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.run(ctx, j.ID); !errors.Is(err, ErrStale) {
		t.Fatal("executed stale admitted input", err)
	}
	queued, err := s.Status(j.ID)
	if err != nil || queued.State != Queued || queued.ExecutionName != "" {
		t.Fatal(queued, err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "work-"+j.ID)); !os.IsNotExist(err) {
		t.Fatal("stale attempt created scratch", err)
	}
	canceled, err := m.cancelJob(j.ID)
	if err != nil || canceled.State != Canceled {
		t.Fatal(canceled, err)
	}
	if _, err := m.run(ctx, j.ID); !errors.Is(err, ErrTransition) {
		t.Fatal("executed canceled job", err)
	}
}

func TestManagedParserCancellation(t *testing.T) {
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
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParser(s, root, p, names, limits, cfg.Registrations[0].Operation)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	req.InputSHA256 = input.Digest()
	j, _, err := m.admit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		job Job
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		job, err := m.run(ctx, j.ID)
		done <- outcome{job, err}
	}()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var running Job
wait:
	for {
		select {
		case out := <-done:
			t.Fatal("manager completed before cancellation", out.err)
		case <-ctx.Done():
			t.Fatal("running attempt not observed")
		case <-ticker.C:
			job, err := s.Status(j.ID)
			if err != nil || job.State != Running || job.ContainerID == "" {
				continue
			}
			raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+job.ContainerID, "--format", "{{.ID}}").Output()
			if err == nil && string(raw) == job.ContainerID+"\n" {
				running = job
				break wait
			}
		}
	}
	if err := s.Close(); !errors.Is(err, ErrCapacity) {
		t.Fatal("released ownership while container running", err)
	}
	pending, err := m.cancelJob(j.ID)
	if err != nil || !pending.CancelRequested || pending.State != Running {
		t.Fatal(pending, err)
	}
	select {
	case out := <-done:
		if out.job.State != Canceled || out.job.Reservation != nil || errors.Is(out.err, ErrQuarantined) {
			t.Fatal(out.job, out.err)
		}
	case <-time.After(45 * time.Second):
		t.Fatal("manager cancellation did not complete")
	}
	raw, err := exec.Command("/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "-a", "--no-trunc", "--filter", "id="+running.ContainerID, "--format", "{{.ID}}").Output()
	if err != nil || len(raw) != 0 {
		t.Fatal("canceled container remained", err)
	}
	if _, err := s.readResult(j.ID); !errors.Is(err, ErrTransition) {
		t.Fatal("canceled result exposed", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replayed, replay, err := reopened.Admit(req, "")
	if err != nil || !replay || replayed.State != Canceled {
		t.Fatal(replayed, replay, err)
	}
}
