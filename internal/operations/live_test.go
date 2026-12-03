//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func liveFixture(t *testing.T, image string, entry string, files []string) (OperatorConfig, *LiveOperator, StoreInfo) {
	t.Helper()
	root := t.TempDir()
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte("= Fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := OperatorConfig{Root: root, Store: filepath.Join(t.TempDir(), "jobs"), ImageID: image, Entry: entry, Inputs: files, AllowParse: true}
	info, err := InitOperator(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	live, err := OpenLiveOperator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { live.Close() })
	return cfg, live, info
}

func waitLive(t *testing.T, live *LiveOperator, id string, predicate func(Job) bool) Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		j, err := live.Status(id)
		if err != nil {
			t.Fatal(err)
		}
		if predicate(j) {
			return j
		}
		select {
		case <-ctx.Done():
			t.Fatal("job did not reach expected state", j.State)
		case <-ticker.C:
		}
	}
}

func TestLiveOwnerLifecycle(t *testing.T) {
	cfg, live, info := liveFixture(t, "sha256:"+digest("a"), "book.adoc", []string{"book.adoc"})
	if s, err := OpenOperator(cfg); !errors.Is(err, ErrConflict) {
		if s != nil {
			s.Close()
		}
		t.Fatal("second owner accepted", err)
	}
	req := StartRequest{SchemaVersion: 1, Operation: info.Operation, InputSHA256: info.InputSHA256, Idempotency: "live-owner-test-0001"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := live.Submit(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled admission accepted", err)
	}
	list, err := live.List()
	if err != nil || len(list.Jobs) != 0 {
		t.Fatal(list, err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := live.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if _, err := live.Submit(context.Background(), req); !errors.Is(err, ErrQuarantined) {
		t.Fatal("closed owner accepted work", err)
	}
	s, err := OpenOperator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
}

func TestLiveOperatorReplay(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires reviewed parser fixture")
	}
	cfg, live, info := liveFixture(t, image, "book.adoc", []string{"book.adoc"})
	req := StartRequest{SchemaVersion: 1, Operation: info.Operation, InputSHA256: info.InputSHA256, Idempotency: "concurrent-live-0001"}
	var wg sync.WaitGroup
	results := make(chan Admission, 12)
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithCancel(context.Background())
			a, err := live.Submit(ctx, req)
			cancel()
			if err != nil {
				t.Error(err)
				return
			}
			results <- a
		}()
	}
	wg.Wait()
	close(results)
	var id string
	fresh := 0
	for a := range results {
		if id == "" {
			id = a.Job.ID
		}
		if a.Job.ID != id {
			t.Fatal("duplicate job")
		}
		if !a.Replay {
			fresh++
		}
	}
	if fresh != 1 {
		t.Fatal("expected one new admission", fresh)
	}
	j := waitLive(t, live, id, func(j Job) bool { return j.State.Terminal() })
	if j.State != Succeeded || j.Reservation != nil {
		t.Fatal(j)
	}
	out, err := live.Result(context.Background(), id)
	if err != nil || out.Status != "current" {
		t.Fatal(out.Status, err)
	}
	req.InputSHA256 = digest("f")
	if _, err := live.Submit(context.Background(), req); !errors.Is(err, ErrConflict) {
		t.Fatal("conflicting replay accepted", err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenOperator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List()
	if err != nil || len(list.Jobs) != 1 || list.Quarantined || list.Jobs[0].State != Succeeded {
		t.Fatal(list, err)
	}
}

func TestLiveOperatorCancellation(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATION_PROBE_IMAGE")
	if image == "" {
		t.Skip("requires disposable isolation probe image")
	}
	cfg, live, info := liveFixture(t, image, "cancel.adoc", []string{"cancel.adoc"})
	req := StartRequest{SchemaVersion: 1, Operation: info.Operation, InputSHA256: info.InputSHA256, Idempotency: "concurrent-live-0001"}
	a, err := live.Submit(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, a.Job.ID)
	req.Idempotency = "concurrent-live-0002"
	b, err := live.Submit(context.Background(), req)
	if err != nil || b.Job.State != Queued {
		t.Fatal(b, err)
	}
	req.Idempotency = "concurrent-live-0003"
	if _, err := live.Submit(context.Background(), req); !errors.Is(err, ErrCapacity) {
		t.Fatal("queue overcommitted", err)
	}
	j, err := live.Cancel(b.Job.ID)
	if err != nil || j.State != Canceled || j.ContainerID != "" {
		t.Fatal(j, err)
	}
	if _, err := live.Cancel(a.Job.ID); err != nil {
		t.Fatal(err)
	}
	j = waitLive(t, live, a.Job.ID, func(j Job) bool { return j.State.Terminal() })
	if j.State != Canceled || j.Reservation != nil {
		t.Fatal(j)
	}
	req.Idempotency = "concurrent-live-0004"
	c, err := live.Submit(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	waitLiveRunningContainer(t, live, c.Job.ID)
	req.Idempotency = "concurrent-live-0005"
	d, err := live.Submit(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenOperator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List()
	if err != nil || len(list.Jobs) != 4 || list.Quarantined {
		t.Fatal(list, err)
	}
	for _, id := range []string{a.Job.ID, b.Job.ID, c.Job.ID, d.Job.ID} {
		j, err := s.Status(id)
		if err != nil || j.State != Canceled {
			t.Fatal(j, err)
		}
	}
}

func waitLiveRunningContainer(t *testing.T, live *LiveOperator, id string) {
	t.Helper()
	waitLive(t, live, id, func(j Job) bool {
		if j.State != Running || j.ContainerID == "" || j.Reservation == nil {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		raw, err := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+j.ContainerID, "--format", "{{.ID}}").Output()
		return err == nil && string(raw) == j.ContainerID+"\n"
	})
}

func TestLiveDependencySuccess(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires reviewed parser fixture")
	}
	_, live, info := liveFixture(t, image, "book.adoc", []string{"book.adoc"})
	req := StartRequest{SchemaVersion: 1, Operation: info.Operation, InputSHA256: info.InputSHA256, Idempotency: "dependency-live-0001"}
	a, err := live.Submit(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	// Admission is bounded to one queued job. Wait for the first to leave
	// that queue, not for a timing-dependent second submission to succeed.
	waitLive(t, live, a.Job.ID, func(j Job) bool { return j.State != Queued })
	req.Idempotency = "dependency-live-0002"
	b, err := live.submitAfter(context.Background(), req, []string{a.Job.ID})
	if err != nil {
		t.Fatal(err)
	}
	first := waitLive(t, live, a.Job.ID, func(j Job) bool { return j.State.Terminal() })
	second := waitLive(t, live, b.Job.ID, func(j Job) bool { return j.State.Terminal() })
	if first.State != Succeeded || second.State != Succeeded || first.History[len(first.History)-1].Revision >= second.History[1].Revision {
		t.Fatal("dependency was not durably sequenced", first, second)
	}
	out, err := live.Result(context.Background(), second.ID)
	if err != nil || out.Status != "current" {
		t.Fatal(out.Status, err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
}
