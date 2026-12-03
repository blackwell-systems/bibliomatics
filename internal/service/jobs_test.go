package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

type fakeJobOwner struct {
	calls  int
	job    operations.Job
	result operations.ParserInspection
	cancel context.CancelFunc
}

func (f *fakeJobOwner) Input(context.Context) (operations.StoreInfo, error) {
	f.calls++
	return operations.StoreInfo{SchemaVersion: 1, Operation: "refresh_snapshot", InputSHA256: f.job.InputSHA256}, nil
}
func (f *fakeJobOwner) List() (operations.JobList, error) {
	f.calls++
	return operations.JobList{SchemaVersion: 1, Revision: 2, Jobs: []operations.Job{f.job}}, nil
}
func (f *fakeJobOwner) Status(string) (operations.Job, error) {
	f.calls++
	return f.job, nil
}
func (f *fakeJobOwner) Submit(_ context.Context, _ operations.StartRequest) (operations.Admission, error) {
	f.calls++
	if f.cancel != nil {
		f.cancel()
	}
	return operations.Admission{SchemaVersion: 1, Replay: true, Job: f.job}, nil
}
func (f *fakeJobOwner) Cancel(string) (operations.Job, error) {
	f.calls++
	f.job.CancelRequested = true
	return f.job, nil
}
func (f *fakeJobOwner) Result(context.Context, string) (operations.ParserInspection, error) {
	f.calls++
	return f.result, nil
}

func TestSharedJobPermissions(t *testing.T) {
	ctx := context.Background()
	id, digest := strings.Repeat("a", 32), strings.Repeat("b", 64)
	f := &fakeJobOwner{job: operations.Job{ID: id, Operation: "refresh_snapshot", InputSHA256: digest, State: operations.Running, ExecutionName: "internal-name", ContainerID: "internal-container"}}
	raw, err := json.Marshal(operations.StartRequest{SchemaVersion: 1, Operation: "refresh_snapshot", InputSHA256: digest, Idempotency: "fixture-key-0001"})
	if err != nil {
		t.Fatal(err)
	}
	read, err := bindJobs(f, InspectJobs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read.Submit(ctx, raw); !errors.Is(err, operations.ErrDenied) {
		t.Fatal(err)
	}
	if _, err := read.Cancel(ctx, id); !errors.Is(err, operations.ErrDenied) {
		t.Fatal(err)
	}
	if _, err := read.Receipt(ctx, id); !errors.Is(err, operations.ErrDenied) || f.calls != 0 {
		t.Fatal("denied request reached owner", err, f.calls)
	}
	list, err := read.List(ctx)
	if err != nil || len(list.Jobs) != 1 {
		t.Fatal(list, err)
	}
	b, err := json.Marshal(list)
	if err != nil || strings.Contains(string(b), "internal-") {
		t.Fatal("raw runtime identity exposed", err)
	}
	s, err := bindJobs(f, AllJobCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	calls := f.calls
	for _, bad := range [][]byte{[]byte(`{"operation":"refresh_snapshot","operation":"refresh_snapshot"}`), []byte(`{"schema_version":1,"operation":"refresh_snapshot","command":"shell"}`)} {
		if _, err := s.Submit(ctx, bad); !errors.Is(err, operations.ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := s.Cancel(ctx, "../job"); !errors.Is(err, operations.ErrInvalid) || f.calls != calls {
		t.Fatal("invalid request reached owner", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	f.cancel = cancel
	got, err := s.Submit(canceled, raw)
	if err != nil || !got.Replay || got.Job.ID != id || canceled.Err() == nil {
		t.Fatal("durable admission acknowledgment lost", got, err)
	}
	j, err := s.Cancel(ctx, id)
	if err != nil || !j.CancelRequested || j.State != operations.Running {
		t.Fatal("cancellation misrepresented", j, err)
	}
	f.result = operations.ParserInspection{Status: "current", JobID: id, ReceiptSHA256: digest,
		Receipt:  &operations.ParserReceipt{Scope: "controlled-parser-only", JobID: id, InputSHA256: digest, DocumentSHA256: digest, CommitRevision: 4},
		Document: json.RawMessage(`{"private":"body"}`)}
	receipt, err := s.Receipt(ctx, id)
	if err != nil || receipt.Scope != "controlled-parser-only" || receipt.DocumentSHA256 != digest {
		t.Fatal(receipt, err)
	}
	b, err = json.Marshal(receipt)
	if err != nil || strings.Contains(string(b), "private") {
		t.Fatal("raw parser data exposed", err)
	}
	f.result.Status = "stale"
	receipt, err = s.Receipt(ctx, id)
	if err != nil || receipt.ReceiptSHA256 != "" || receipt.DocumentSHA256 != "" {
		t.Fatal("stale receipt data exposed", receipt, err)
	}
}
