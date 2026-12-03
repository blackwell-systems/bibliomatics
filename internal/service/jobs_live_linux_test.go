//go:build linux

package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func realJobFixture(t *testing.T, env, entry string) (operations.OperatorConfig, *operations.LiveOperator, *JobService, operations.StoreInfo) {
	t.Helper()
	image := os.Getenv(env)
	if image == "" {
		t.Skip("requires reviewed local Docker fixture")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, entry), []byte("= Shared job fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := operations.OperatorConfig{Root: root, Store: filepath.Join(t.TempDir(), "jobs"), ImageID: image, Entry: entry, Inputs: []string{entry}, AllowParse: true}
	info, err := operations.InitOperator(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := operations.OpenLiveOperator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	s, err := BindJobs(owner, AllJobCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, owner, s, info
}

func sharedAdmission(t *testing.T, info operations.StoreInfo, key string) []byte {
	t.Helper()
	raw, err := json.Marshal(operations.StartRequest{SchemaVersion: 1, Operation: info.Operation, InputSHA256: info.InputSHA256, Idempotency: key})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func waitSharedJob(t *testing.T, s *JobService, id string, predicate func(JobView) bool) JobView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		j, err := s.Status(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if predicate(j) {
			return j
		}
		select {
		case <-ctx.Done():
			t.Fatal("job did not reach expected state", j)
		case <-tick.C:
		}
	}
}

func TestSharedJobsLiveReplay(t *testing.T) {
	ctx := context.Background()
	cfg, owner, writer, info := realJobFixture(t, "BOOKTOOL_ISOLATED_PARSER_IMAGE", "book.adoc")
	reader, err := BindJobs(owner, InspectJobs|ReadParserReceipt)
	if err != nil {
		t.Fatal(err)
	}
	raw := sharedAdmission(t, info, "shared-owner-0001")
	if _, err := reader.Submit(ctx, raw); !errors.Is(err, operations.ErrDenied) {
		t.Fatal("inspection authorized execution", err)
	}
	other, err := BindJobs(owner, SubmitParserJob)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	admissions := make(chan JobAdmissionView, 12)
	for i := 0; i < cap(admissions); i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := writer
			if i%2 == 0 {
				s = other
			}
			a, err := s.Submit(ctx, raw)
			if err != nil {
				t.Error(err)
				return
			}
			admissions <- a
		}(i)
	}
	wg.Wait()
	close(admissions)
	var id string
	fresh, total := 0, 0
	for a := range admissions {
		total++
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
	if fresh != 1 || total != 12 {
		t.Fatal(fresh, total)
	}
	j := waitSharedJob(t, reader, id, func(j JobView) bool { return j.State.Terminal() })
	if j.State != operations.Succeeded || j.LastRevision == 0 {
		t.Fatal(j)
	}
	receipt, err := reader.Receipt(ctx, id)
	if err != nil || receipt.Status != "current" || receipt.Scope != "controlled-parser-only" || receipt.DocumentSHA256 == "" {
		t.Fatal(receipt, err)
	}
	conflict := info
	conflict.InputSHA256 = strings.Repeat("0", 64)
	if _, err := writer.Submit(ctx, sharedAdmission(t, conflict, "shared-owner-0001")); !errors.Is(err, operations.ErrConflict) {
		t.Fatal("changed replay accepted", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := operations.OpenLiveOperator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s, err := BindJobs(reopened, AllJobCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Submit(ctx, raw)
	if err != nil || !a.Replay || a.Job.ID != id {
		t.Fatal(a, err)
	}
	again, err := s.Receipt(ctx, id)
	if err != nil || again != receipt {
		t.Fatal("receipt changed on restart", again, err)
	}
	if err := os.WriteFile(filepath.Join(cfg.Root, cfg.Entry), []byte("= Changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stale, err := s.Receipt(ctx, id)
	if err != nil || stale.Status != "stale" || stale.DocumentSHA256 != "" || stale.ReceiptSHA256 != "" {
		t.Fatal("stale receipt exposed", stale, err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list.Jobs) != 1 || list.Quarantined {
		t.Fatal(list, err)
	}
}

func TestSharedJobsLiveCancel(t *testing.T) {
	ctx := context.Background()
	_, owner, s, info := realJobFixture(t, "BOOKTOOL_ISOLATION_PROBE_IMAGE", "cancel.adoc")
	cancelOnly, err := BindJobs(owner, CancelParserJob)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Submit(ctx, sharedAdmission(t, info, "shared-cancel-0001"))
	if err != nil {
		t.Fatal(err)
	}
	// Running is persisted before the container exists. Exercise ordinary
	// cancellation only after a live container is observable, as in the
	// underlying LiveOperator cancellation acceptance test.
	waitSharedJob(t, s, a.Job.ID, func(j JobView) bool {
		if j.State != operations.Running {
			return false
		}
		full, err := owner.Status(j.ID)
		if err != nil || full.ContainerID == "" || full.Reservation == nil {
			return false
		}
		probe, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		raw, err := exec.CommandContext(probe, "/usr/bin/docker", "--host", "unix:///var/run/docker.sock", "ps", "--no-trunc", "--filter", "id="+full.ContainerID, "--format", "{{.ID}}").Output()
		return err == nil && string(raw) == full.ContainerID+"\n"
	})
	b, err := s.Submit(ctx, sharedAdmission(t, info, "shared-cancel-0002"))
	if err != nil || b.Job.State != operations.Queued {
		t.Fatal(b, err)
	}
	if _, err := s.Submit(ctx, sharedAdmission(t, info, "shared-cancel-0003")); !errors.Is(err, operations.ErrCapacity) {
		t.Fatal("queue capacity bypass", err)
	}
	j, err := cancelOnly.Cancel(ctx, b.Job.ID)
	if err != nil || j.State != operations.Canceled {
		t.Fatal(j, err)
	}
	j, err = cancelOnly.Cancel(ctx, a.Job.ID)
	if err != nil || !j.CancelRequested {
		t.Fatal(j, err)
	}
	j = waitSharedJob(t, s, a.Job.ID, func(j JobView) bool { return j.State.Terminal() })
	if j.State != operations.Canceled {
		t.Fatal(j)
	}
	receipt, err := s.Receipt(ctx, a.Job.ID)
	if err != nil || receipt.Status != "unavailable" || receipt.ReceiptSHA256 != "" {
		t.Fatal(receipt, err)
	}
}
