package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func TestJobDispatch(t *testing.T) {
	ctx := context.Background()
	id, digest := strings.Repeat("a", 32), strings.Repeat("b", 64)
	f := &fakeJobOwner{job: operations.Job{ID: id, Operation: "refresh_snapshot", InputSHA256: digest, State: operations.Running}}
	s, err := bindJobs(f, InspectJobs)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"action":"list","id":""}`,
		`{"action":"list","start":{}}`,
		`{"action":"list","action":"list"}`,
		`{"Action":"list"}`,
		`{"action":"status","id":null}`,
		`{"action":"list"} {}`,
		`{"action":"list","root":"/tmp"}`,
		`{"action":"run"}`,
		`{"action":"submit","start":{"command":"shell"}}`,
	} {
		if _, err := s.DispatchJobs(ctx, []byte(raw)); !errors.Is(err, operations.ErrInvalid) {
			t.Fatal(raw, err)
		}
	}
	if f.calls != 0 {
		t.Fatal("invalid request reached owner")
	}
	if _, err := s.DispatchJobs(ctx, []byte(`{"action":"cancel","id":"`+id+`"}`)); !errors.Is(err, operations.ErrDenied) || f.calls != 0 {
		t.Fatal("cancel bypass", err)
	}
	res, err := s.DispatchJobs(ctx, []byte(`{"action":"list"}`))
	if err != nil || res.Action != "list" || res.SchemaVersion != 1 {
		t.Fatal(res, err)
	}
	var list JobListView
	if err := json.Unmarshal(res.Payload, &list); err != nil || len(list.Jobs) != 1 || list.Jobs[0].ID != id {
		t.Fatal(list, err)
	}
	writer, err := bindJobs(f, SubmitParserJob)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"action":"submit","start":{"schema_version":1,"operation":"refresh_snapshot","input_sha256":"` + digest + `","idempotency_key":"fixture-key-0001"}}`
	res, err = writer.DispatchJobs(ctx, []byte(raw))
	if err != nil || res.Action != "submit" || !strings.Contains(string(res.Payload), `"replay":true`) {
		t.Fatal(res, err)
	}
	if _, err := writer.DispatchJobs(ctx, []byte(`{"action":"list"}`)); !errors.Is(err, operations.ErrDenied) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		err  error
		code Code
	}{
		{operations.ErrConflict, "idempotency_conflict"},
		{operations.ErrQuarantined, "quarantined"},
		{operations.ErrCapacity, ResourceLimit},
		{errors.New("/private/host/path"), Internal},
	} {
		e := DescribeJobError(tc.err)
		if e.Code != tc.code || strings.Contains(e.Message, "/private/") {
			t.Fatal(e)
		}
	}
}
