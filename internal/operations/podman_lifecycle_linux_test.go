//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func TestPodmanCreateProfile(t *testing.T) {
	p := parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc"}
	args, err := podmanCreateArgs(p, "/private/stage", 1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--pull=never", "--network=none", "--userns=keep-id", "--read-only", "--read-only-tmpfs=false", "--image-volume=ignore", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--cgroupns=private", "--memory=256m", "--memory-swap=256m", "--cpus=1", "--pids-limit=64", "--log-driver=none", "type=bind,source=/private/stage,destination=/input,ro,bind-nonrecursive"} {
		if !slices.Contains(args, flag) {
			t.Fatal("missing restriction", flag)
		}
	}
	if !slices.Equal(args[len(args)-4:], []string{p.imageID, "/opt/booktool/asciidoc_ast.rb", "/input", p.entry}) {
		t.Fatal("unexpected parser invocation", args)
	}
	if _, err := podmanCreateArgs(p, "/private/stage", 0, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted root")
	}
	p.hostEnvelope = true
	if _, err := podmanCreateArgs(p, "/private/stage", 1000, 1000); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted unsupported aggregate envelope")
	}
}

func TestPodmanParserLifecycle(t *testing.T) {
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if fixture == "" {
		t.Skip("requires disposable local Podman images")
	}
	scope := podmanScope{Home: filepath.Join(fixture, "home"), GraphRoot: filepath.Join(fixture, "graph"), RunRoot: filepath.Join(fixture, "run")}
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	identity, err := observePodmanScope(ctx, scope, executable)
	if err != nil {
		t.Fatal(err)
	}
	b := podmanParserExperiment{scope: scope, executable: executable, identity: identity}
	image := os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE")
	probe := os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE")
	for _, tc := range []struct {
		entry, image string
		want         error
	}{
		{"book.adoc", image, nil},
		{"probe.adoc", probe, nil},
		{"stdout.adoc", probe, ErrCapacity},
		{"stderr.adoc", probe, ErrCapacity},
		{"invalid.adoc", probe, ErrParserOutput},
		{"failed.adoc", probe, ErrParserOutput},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			root, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			input := "= Fixture\n\nHello.\n"
			if err := os.WriteFile(filepath.Join(string(root), tc.entry), []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			parent, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			names := []string{tc.entry}
			limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
			m, err := CaptureInputs(ctx, root, names, limits)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("BOOKTOOL_PROBE_HOST_SECRET", "host-only-marker")
			p := parserProfile{imageID: tc.image, entry: tc.entry}
			out, err := runParserAttemptWithBackend(ctx, b, p, root, parent, names, limits, m.Digest(), nil)
			if !errors.Is(err, tc.want) || errors.Is(err, ErrQuarantined) {
				t.Fatal("unexpected parser outcome", err, "want", tc.want)
			}
			if (len(out.Document) > 0) != (tc.want == nil) {
				t.Fatal("unexpected result")
			}
			if current, err := b.list(ctx); err != nil || current != "" {
				t.Fatal("container remained", current, err)
			}
			if entries, err := os.ReadDir(string(parent)); err != nil || len(entries) != 0 {
				t.Fatal("staged scratch remained", entries, err)
			}
			if raw, err := os.ReadFile(filepath.Join(string(root), tc.entry)); err != nil || string(raw) != input {
				t.Fatal("source changed", err)
			}
		})
	}
}

func TestPodmanScopeLock(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires nonroot owner")
	}
	b := podmanParserExperiment{scope: podmanTestScope(t)}
	first, err := b.lockScope()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if second, err := b.lockScope(); !errors.Is(err, ErrCapacity) {
		if second != nil {
			second.Close()
		}
		t.Fatal("concurrent owner acquired scope", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := b.lockScope()
	if err != nil {
		t.Fatal("scope not released", err)
	}
	second.Close()
	path := filepath.Join(b.scope.Home, ".bibliomatics-scope.lock")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", path); err != nil {
		t.Fatal(err)
	}
	if f, err := b.lockScope(); !errors.Is(err, ErrBackendUnavailable) {
		if f != nil {
			f.Close()
		}
		t.Fatal("symlink lock accepted", err)
	}
}

func TestPodmanLiveCancellation(t *testing.T) {
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if fixture == "" {
		t.Skip("requires disposable local Podman images")
	}
	scope := podmanScope{Home: filepath.Join(fixture, "home"), GraphRoot: filepath.Join(fixture, "graph"), RunRoot: filepath.Join(fixture, "run")}
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	identity, err := observePodmanScope(ctx, scope, executable)
	if err != nil {
		t.Fatal(err)
	}
	b := podmanParserExperiment{scope: scope, executable: executable, identity: identity}
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"cancel.adoc"}
	if err := os.WriteFile(filepath.Join(string(root), names[0]), []byte("= Cancel\n"), 0600); err != nil {
		t.Fatal(err)
	}
	limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
	input, err := CaptureInputs(ctx, root, names, limits)
	if err != nil {
		t.Fatal(err)
	}
	p := parserProfile{imageID: os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE"), entry: names[0]}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		result parserResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := runParserAttemptWithBackend(runCtx, b, p, root, parent, names, limits, input.Digest(), nil)
		done <- outcome{result, err}
	}()
	// Observe a running workload, not merely a created container.
	deadline, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	running := ""
	for running == "" {
		select {
		case result := <-done:
			t.Fatal("attempt ended before cancellation", result.err)
		case <-deadline.Done():
			cancel()
			<-done
			t.Fatal("no running workload observed")
		default:
		}
		raw, err := b.command(deadline, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
		if err == nil {
			id := strings.TrimSpace(string(raw))
			if digestPattern.MatchString(id) {
				running = id
			}
		}
		if running == "" {
			time.Sleep(100 * time.Millisecond)
		}
	}
	payload, monitor, err := observePodmanWorkload(deadline, b, running)
	if err != nil {
		cancel()
		<-done
		t.Fatal("live payload/monitor observation failed", err)
	}
	t.Logf("actual rootless payload cgroup: %s; conmon cgroup: %s", payload.Cgroup, monitor.Cgroup)
	if f, err := b.lockScope(); !errors.Is(err, ErrCapacity) {
		if f != nil {
			f.Close()
		}
		cancel()
		<-done
		t.Fatal("active scope admitted another owner", err)
	}
	cancel()
	select {
	case result := <-done:
		if !errors.Is(result.err, context.Canceled) || len(result.result.Document) != 0 || errors.Is(result.err, ErrQuarantined) {
			t.Fatal("cancellation not clean", result.err)
		}
	case <-time.After(100 * time.Second):
		t.Fatal("cancellation cleanup exceeded deadline")
	}
	if id, err := b.list(ctx); err != nil || id != "" {
		t.Fatal("canceled container remained", id, err)
	}
	cleanup, stopCleanup := context.WithTimeout(ctx, 10*time.Second)
	defer stopCleanup()
	for _, observed := range []podmanProcessObservation{payload, monitor} {
		if err := waitPodmanProcessEnded(cleanup, observed); err != nil {
			t.Fatal("observed process survived cancellation", err)
		}
	}
	if entries, err := os.ReadDir(string(parent)); err != nil || len(entries) != 0 {
		t.Fatal("canceled staging remained", entries, err)
	}
	lock, err := b.lockScope()
	if err != nil {
		t.Fatal("scope lock not released after cleanup", err)
	}
	lock.Close()
}

// Exercise the exact terminal gate independently of the attachment path.
func TestPodmanExitObservation(t *testing.T) {
	if err := validatePodmanExit([]byte("exited 0 false\n")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "running 0 false", "stopping 0 false", "stopped 0 false", "exited 1 false", "exited 0 true", "exited 0 false extra", "unknown 0 false"} {
		if err := validatePodmanExit([]byte(bad)); !errors.Is(err, ErrParserOutput) {
			t.Fatal("accepted invalid exit observation", bad, err)
		}
	}
}

// TestPodmanOwnerDeath is an experimental process-death observation, not a
// durable reconciliation API. The trusted parent observes the exact running
// ID before killing the owner. Never discover authority from a name alone.
func TestPodmanOwnerDeath(t *testing.T) {
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if fixture == "" {
		t.Skip("requires disposable local Podman images")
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
	names := []string{"cancel.adoc"}
	limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
	p := parserProfile{imageID: os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE"), entry: names[0]}
	if os.Getenv("BOOKTOOL_PODMAN_OWNER_CHILD") == "1" {
		root, err := workspace.Open(os.Getenv("BOOKTOOL_PODMAN_OWNER_INPUT"))
		if err != nil {
			t.Fatal(err)
		}
		parent, err := workspace.Open(os.Getenv("BOOKTOOL_PODMAN_OWNER_SCRATCH"))
		if err != nil {
			t.Fatal(err)
		}
		input, err := CaptureInputs(ctx, root, names, limits)
		if err != nil {
			t.Fatal(err)
		}
		_, err = runParserAttemptWithBackend(ctx, b, p, root, parent, names, limits, input.Digest(), nil)
		t.Fatal("owner returned instead of being killed", err)
	}
	root := t.TempDir()
	parent := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, names[0]), []byte("= Owner death\n"), 0600); err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestPodmanOwnerDeath$", "-test.v")
	cmd.Env = append(os.Environ(), "BOOKTOOL_PODMAN_OWNER_CHILD=1",
		"BOOKTOOL_PODMAN_OWNER_INPUT="+root, "BOOKTOOL_PODMAN_OWNER_SCRATCH="+parent)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	id := ""
	defer func() {
		if !waited {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
		// Disposable test cleanup, only for the exact observed container.
		if id != "" {
			if lock, err := b.lockScope(); err == nil {
				_ = b.remove(id)
				lock.Close()
			}
		}
	}()
	deadline, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	for id == "" && deadline.Err() == nil {
		raw, err := b.command(deadline, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
		if candidate := strings.TrimSpace(string(raw)); err == nil && digestPattern.MatchString(candidate) {
			id = candidate
		} else {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if id == "" {
		t.Fatal("no running owner workload observed")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	waited = true
	if err == nil {
		t.Fatal("owner unexpectedly exited successfully")
	}
	lock, err := b.lockScope()
	if err != nil {
		t.Fatal("owner death did not release scope lock", err)
	}
	defer lock.Close()
	if err := b.verifyScope(ctx); err != nil {
		t.Fatal("scope changed after owner death", err)
	}
	if current, err := b.list(ctx); err != nil || current != id {
		t.Fatal("lost exact interrupted container", current, err)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
		t.Fatal("owner death did not retain staged scratch", entries, err)
	}
	wrong := b
	wrong.identity = digest("0")
	if err := wrong.remove(id); !errors.Is(err, ErrQuarantined) {
		t.Fatal("wrong scope accepted cleanup", err)
	}
	if current, err := b.list(ctx); err != nil || current != id {
		t.Fatal("wrong scope changed runtime", current, err)
	}
	if err := b.remove(id); err != nil {
		t.Fatal("exact interrupted container cleanup failed", err)
	}
	id = ""
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
		t.Fatal("cleanup silently removed uncommitted scratch", entries, err)
	}
	t.Log("owner killed; exact same-scope cleanup verified; interrupted scratch retained")
}

// This tests the actual registered manager, not just the standalone probe.
func TestPodmanManagedIntegration(t *testing.T) {
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if fixture == "" {
		t.Skip("requires disposable local Podman images")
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
	legacy, cfg := managedFixture(t, os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE"))
	p := legacy.profile
	p.backend = backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: executable, RuntimeScopeSHA256: identity}
	p.podman = scope
	applyPodmanAggregateFixture(t, &p)
	_, reg, err := parserRegistration(legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil || reg.PlanSHA256 == cfg.Registrations[0].PlanSHA256 {
		t.Fatal("Podman inherited Docker plan identity", err)
	}
	if _, err := newManagedParser(legacy.store, legacy.root, p, legacy.names, legacy.limits, legacy.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("Podman inherited Docker store authority", err)
	}
	cfg.Registrations[0] = reg
	dir := filepath.Join(t.TempDir(), "podman-jobs")
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParser(s, legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newManagedParserWithSlots(s, m.root, p, m.names, m.limits, m.operation, 2); !errors.Is(err, ErrDenied) {
		t.Fatal("accepted unsupported parallel Podman", err)
	}
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	req := request("podman-managed-0001")
	req.InputSHA256 = input.Digest()
	j, replay, err := m.admit(ctx, req)
	if err != nil || replay || j.BackendKind != "podman" {
		t.Fatal(j, replay, err)
	}
	done, err := m.run(ctx, j.ID)
	if err != nil || done.State != Succeeded || done.Reservation != nil {
		t.Fatal(done, err)
	}
	h, err := done.runtimeHandle()
	if err != nil || h.Kind != "podman" || h.ScopeSHA256 != identity || h.ID != done.ContainerID {
		t.Fatal(h, err)
	}
	first, err := m.inspectResult(ctx, j.ID)
	if err != nil || first.Status != "current" {
		t.Fatal(first.Status, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	prior, replay, err := reopened.Admit(req, "")
	if err != nil || !replay || prior.ID != j.ID {
		t.Fatal(prior, replay, err)
	}
	if restored, err := prior.runtimeHandle(); err != nil || restored != h {
		t.Fatal(restored, err)
	}
	m, err = newManagedParser(reopened, legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.inspectResult(ctx, j.ID)
	if err != nil || second.ReceiptSHA256 != first.ReceiptSHA256 {
		t.Fatal("receipt changed", err)
	}
	b := selectedParserBackend(p).(podmanParserExperiment)
	if current, err := b.list(ctx); err != nil || current != "" {
		t.Fatal("runtime not empty", current, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "work-"+j.ID)); !os.IsNotExist(err) {
		t.Fatal("scratch remained", err)
	}
}

func TestPodmanOwnedIdentity(t *testing.T) {
	id, job, binding, image := digest("a"), "0123456789abcdef0123456789abcdef", digest("b"), "sha256:"+digest("c")
	valid := id + " booktool-job-" + job + " " + image + ` {"org.booktool.restricted-parser":"true","org.booktool.job":"` + job + `","org.booktool.binding":"` + binding + `"}`
	if !podmanOwned([]byte(valid), id, job, binding, image) {
		t.Fatal("valid identity rejected")
	}
	for _, bad := range []string{
		strings.Replace(valid, id, digest("d"), 1),
		strings.Replace(valid, "booktool-job-", "other-job-", 1),
		strings.Replace(valid, image, "sha256:"+digest("d"), 1),
		strings.Replace(valid, binding, digest("d"), 1),
		strings.Replace(valid, `"true"`, `"false"`, 1),
	} {
		if podmanOwned([]byte(bad), id, job, binding, image) {
			t.Fatal("accepted changed runtime ownership")
		}
	}
}

func podmanRecoveryFixture(root workspace.Root, image string) (parserProfile, []string, SnapshotLimits, Config, error) {
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	scope := podmanScope{Home: filepath.Join(fixture, "home"), GraphRoot: filepath.Join(fixture, "graph"), RunRoot: filepath.Join(fixture, "run")}
	p := parserProfile{imageID: image, entry: "cancel.adoc", podman: scope}
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		return p, nil, SnapshotLimits{}, Config{}, err
	}
	identity, err := observePodmanScope(context.Background(), scope, executable)
	if err != nil {
		return p, nil, SnapshotLimits{}, Config{}, err
	}
	p.backend = backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: executable, RuntimeScopeSHA256: identity}
	if err := setPodmanAggregateFixture(&p); err != nil {
		return p, nil, SnapshotLimits{}, Config{}, err
	}
	names := []string{"cancel.adoc"}
	limits := SnapshotLimits{Files: 1, FileBytes: 1024, Bytes: 1024}
	binding, reg, err := parserRegistration(root, p, names, limits, "refresh_snapshot")
	cfg := Config{BindingSHA256: binding, Allowed: Parse, Registrations: []Registration{reg},
		MaxQueued: 2, MaxRunning: 1, MaxRetained: 3,
		Resources: &ResourcePolicy{Budget: parserDemand(limits), Demand: parserDemand(limits)}}
	return p, names, limits, cfg, err
}

func TestPodmanDurableCrashHelper(t *testing.T) {
	dir := os.Getenv("BOOKTOOL_PODMAN_DURABLE_CRASH_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	root, err := workspace.Open(os.Getenv("BOOKTOOL_PODMAN_DURABLE_CRASH_ROOT"))
	if err != nil {
		t.Fatal(err)
	}
	p, names, limits, cfg, err := podmanRecoveryFixture(root, os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE"))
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
	// and an actually running container on the disposable rootless runtime.
	_, err = m.run(ctx, j.ID)
	t.Fatal("manager exited before process-death probe", err)
}

func TestPodmanDurableProcessDeath(t *testing.T) {
	image := os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE")
	if image == "" || os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE") == "" {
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
	p, names, limits, cfg, err := podmanRecoveryFixture(root, image)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPodmanDurableCrashHelper$")
	cmd.Env = append(os.Environ(), "BOOKTOOL_PODMAN_DURABLE_CRASH_DIR="+dir, "BOOKTOOL_PODMAN_DURABLE_CRASH_ROOT="+string(root))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	b := selectedParserBackend(p).(podmanParserExperiment)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
			raw, err := b.command(ctx, controlLimit, "ps", "--no-trunc", "--filter", "status=running", "--format", "{{.ID}}")
			if err == nil && strings.TrimSpace(string(raw)) == candidate.ContainerID && candidate.BackendKind == "podman" && candidate.DaemonSHA256 == b.identity {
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
	if err != nil || recovered.State != Interrupted || recovered.Reservation == nil || *recovered.Reservation != cfg.Resources.Demand || recovered.ContainerID != job.ContainerID || recovered.BackendKind != "podman" || recovered.DaemonSHA256 != b.identity {
		t.Fatal(recovered, err)
	}
	m, err := newManagedParser(s, root, p, names, limits, cfg.Registrations[0].Operation)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "work-"+job.ID)); err != nil {
		t.Fatal("interrupted scratch not retained", err)
	}
	observation, err := m.reconcileInterrupted(context.Background(), job.ID)
	if err != nil || !observation.Absent || observation.ContainerID != job.ContainerID {
		t.Fatal(observation, err)
	}
	recovered, err = s.Status(job.ID)
	if err != nil || recovered.Reservation == nil || recovered.Recovery == nil || !recovered.Recovery.Absent || recovered.History[len(recovered.History)-1].Kind != "reconciled" {
		t.Fatal("cleanup observation was not committed", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "work-"+job.ID)); err != nil {
		t.Fatal("reconciliation removed uncertain scratch", err)
	}
	if current, err := b.list(context.Background()); err != nil || current != "" {
		t.Fatal("reconciled container remained", current, err)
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

func setPodmanAggregateFixture(p *parserProfile) error {
	path := os.Getenv("BOOKTOOL_PODMAN_AGGREGATE_CGROUP")
	if path == "" {
		return nil
	}
	mount := os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	got, err := inspectStorageEnvelope(mount)
	if err != nil {
		return err
	}
	aggregate, err := observePodmanAggregate(path)
	if err != nil {
		return err
	}
	p.podmanStorage = podmanStoragePolicy{Mount: mount, Envelope: got.storageEnvelope}
	p.podmanAggregate = aggregate
	p.podmanOwner = os.Getenv("BOOKTOOL_PODMAN_CLI_ENVELOPE") == "1"
	return nil
}

func applyPodmanAggregateFixture(t *testing.T, p *parserProfile) {
	t.Helper()
	if err := setPodmanAggregateFixture(p); err != nil {
		t.Fatal(err)
	}
}

func TestPodmanExitPublication(t *testing.T) {
	for _, tc := range []struct {
		name   string
		states []string
		ok     bool
	}{
		{"direct", []string{"exited 0 false"}, true},
		{"delayed", []string{"stopped 0 false", "stopped 0 false", "exited 0 false"}, true},
		{"failed", []string{"stopped 1 false"}, false},
		{"oom", []string{"stopped 0 true"}, false},
		{"running", []string{"running 0 false"}, false},
		{"malformed", []string{"stopped 0 false extra"}, false},
		{"failed-after-stop", []string{"stopped 0 false", "exited 1 false"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			err := awaitPodmanExit(context.Background(), func(context.Context) ([]byte, error) {
				if calls >= len(tc.states) {
					t.Fatal("unexpected additional inspection")
				}
				raw := tc.states[calls]
				calls++
				return []byte(raw), nil
			})
			if (err == nil) != tc.ok || calls != len(tc.states) {
				t.Fatal("unexpected terminal result", calls, err)
			}
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	err := awaitPodmanExit(ctx, func(context.Context) ([]byte, error) {
		return []byte("stopped 0 false"), nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("persistent stopped state accepted or cancellation ignored", err)
	}
}
