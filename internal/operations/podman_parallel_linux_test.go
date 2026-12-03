//go:build linux

package operations

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A complete set of full IDs, not a prefix or label query. The parallel
// feasibility fixture never deletes a container outside its known set.
func podmanExactInventory(raw string, ids ...string) bool {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !digestPattern.MatchString(id) || want[id] {
			return false
		}
		want[id] = true
	}
	for _, id := range strings.Fields(raw) {
		if !want[id] {
			return false
		}
		delete(want, id)
	}
	return len(want) == 0
}

func TestPodmanExactInventory(t *testing.T) {
	a, b := digest("a"), digest("b")
	if !podmanExactInventory("") || !podmanExactInventory(b+"\n"+a+"\n", a, b) {
		t.Fatal("valid exact inventory rejected")
	}
	for _, raw := range []string{a, a + "\n" + a, a + "\n" + b + "\n" + digest("c"), a[:12] + "\n" + b} {
		if podmanExactInventory(raw, a, b) {
			t.Fatal("accepted incomplete or foreign inventory", raw)
		}
	}
	if podmanExactInventory(a, a, a) {
		t.Fatal("duplicate expected handle accepted")
	}
}

// Acceptance-only experiment. One trusted owner holds the scope lock for
// both attempts. The production manager remains single-slot.
func TestPodmanParallelSlice(t *testing.T) {
	parent := os.Getenv("BOOKTOOL_PODMAN_AGGREGATE_CGROUP")
	fixture := os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE")
	if parent == "" || fixture == "" {
		t.Skip("requires disposable aggregate Podman fixture")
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
	p := parserProfile{imageID: os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE"), entry: "cancel.adoc", podman: scope,
		backend: backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: executable, RuntimeScopeSHA256: identity}}
	if err := setPodmanAggregateFixture(&p); err != nil {
		t.Fatal(err)
	}
	b := selectedParserBackend(p).(podmanParserExperiment)
	lock, err := b.lockScope()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	check := func(ids ...string) {
		t.Helper()
		if err := b.verifyScope(ctx); err != nil {
			t.Fatal(err)
		}
		raw, err := b.list(ctx)
		if err != nil || !podmanExactInventory(raw, ids...) {
			t.Fatal("runtime inventory mismatch", raw, err)
		}
	}
	check()
	var ids []string
	defer func() {
		// Only remove known exact IDs when the remaining inventory matches.
		for len(ids) > 0 {
			raw, err := b.list(ctx)
			if err != nil || !podmanExactInventory(raw, ids...) || b.verifyScope(ctx) != nil {
				t.Error("uncertain parallel fixture cleanup; retaining runtime state")
				return
			}
			if _, err := b.command(ctx, controlLimit, "rm", "--force", "--volumes", ids[0]); err != nil {
				t.Error("parallel fixture cleanup failed", err)
				return
			}
			ids = ids[1:]
		}
	}()
	for i := 0; i < 2; i++ {
		if err := b.verifyStorage(true); err != nil {
			t.Fatal(err)
		}
		stage := t.TempDir()
		if err := os.WriteFile(filepath.Join(stage, p.entry), []byte("= Parallel probe\n"), 0600); err != nil {
			t.Fatal(err)
		}
		args, err := podmanCreateArgs(p, stage, os.Geteuid(), os.Getegid())
		if err != nil {
			t.Fatal(err)
		}
		raw, err := b.command(ctx, controlLimit, args...)
		id := strings.TrimSpace(string(raw))
		if err != nil || !digestPattern.MatchString(id) {
			t.Fatal("ambiguous parallel fixture creation", err)
		}
		ids = append(ids, id)
		check(ids...)
	}
	type attachment struct {
		cancel context.CancelFunc
		done   chan error
		joined bool
	}
	var attachments [2]attachment
	defer func() {
		for i := range attachments {
			a := &attachments[i]
			if a.cancel != nil {
				a.cancel()
				if !a.joined {
					<-a.done
				}
			}
		}
	}()
	for i, id := range ids {
		runCtx, cancel := context.WithCancel(ctx)
		a := &attachments[i]
		a.cancel, a.done = cancel, make(chan error, 1)
		go func() {
			_, err := b.command(runCtx, parserOutputLimit, "start", "--attach", id)
			a.done <- err
		}()
	}
	deadline, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	for {
		if deadline.Err() != nil {
			t.Fatal("two running containers not observed")
		}
		raw, err := b.command(deadline, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
		if err == nil && podmanExactInventory(string(raw), ids...) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var observed [2][2]podmanProcessObservation
	for i, id := range ids {
		payload, monitor, err := observePodmanWorkload(deadline, b, id)
		if err != nil {
			t.Fatal(err)
		}
		if !podmanAggregateDescendant(parent, payload.Cgroup) || !podmanAggregateDescendant(parent, monitor.Cgroup) {
			t.Fatal("parallel workload escaped aggregate")
		}
		observed[i] = [2]podmanProcessObservation{payload, monitor}
	}
	seen := map[int]bool{}
	for _, pair := range observed {
		for _, process := range pair {
			if seen[process.PID] {
				t.Fatal("shared process identity across attempts")
			}
			seen[process.PID] = true
		}
	}
	if err := b.verifyScope(ctx); err != nil {
		t.Fatal(err)
	}
	// Cancel one attachment and remove exactly its container, leaving the
	// peer running under the same aggregate ceiling.
	attachments[0].cancel()
	<-attachments[0].done
	attachments[0].joined = true
	check(ids...)
	if _, err := b.command(ctx, controlLimit, "rm", "--force", "--volumes", ids[0]); err != nil {
		t.Fatal(err)
	}
	ids = ids[1:]
	check(ids...)
	raw, err := b.command(ctx, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
	if err != nil || !podmanExactInventory(string(raw), ids...) {
		t.Fatal("peer did not survive first cancellation", err)
	}
	peerPayload, peerMonitor, err := observePodmanWorkload(ctx, b, ids[0])
	if err != nil || peerPayload != observed[1][0] || peerMonitor != observed[1][1] {
		t.Fatal("peer process generation changed", err)
	}
	attachments[1].cancel()
	<-attachments[1].done
	attachments[1].joined = true
	if err := b.remove(ids[0]); err != nil {
		t.Fatal(err)
	}
	ids = nil
	check()
	cleanup, stopCleanup := context.WithTimeout(ctx, 10*time.Second)
	defer stopCleanup()
	for _, pair := range observed {
		for _, process := range pair {
			if err := waitPodmanProcessEnded(cleanup, process); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Log("two distinct payload/monitor pairs overlapped in the bounded slice; peer survived exact cancellation")
}
