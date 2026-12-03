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
