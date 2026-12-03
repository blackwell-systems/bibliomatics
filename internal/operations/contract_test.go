package operations

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func digest(ch string) string { return strings.Repeat(ch, 64) }

func request(key string) StartRequest {
	return StartRequest{SchemaVersion: 1, Operation: "refresh_snapshot", InputSHA256: digest("a"), Idempotency: key}
}

func config(allowed Capability) Config {
	return Config{
		BindingSHA256: digest("b"), Allowed: allowed,
		Registrations: []Registration{{Operation: "refresh_snapshot", Capability: Parse, PlanSHA256: digest("c"), ToolchainSHA256: digest("d")}},
		MaxQueued:     2, MaxRunning: 1, MaxRetained: 3,
	}
}

func ledger(t *testing.T, allowed Capability) *Ledger {
	t.Helper()
	l, err := NewLedger(config(allowed))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestDecodeStart(t *testing.T) {
	want := request("0123456789abcdef")
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeStart(raw)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	for _, extra := range []string{
		`,"root":"/private"`, `,"command":["sh"]`, `,"env":{}`,
		`,"operation":"refresh_snapshot"`, `,"Operation":"refresh_snapshot"`,
		`,"input_sha256":null`, `,"schema_version":2`,
	} {
		bad := string(raw[:len(raw)-1]) + extra + "}"
		if _, err := DecodeStart([]byte(bad)); !errors.Is(err, ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
	for _, bad := range []string{"null", "[]", "{}", string(raw) + "{}", strings.Repeat(" ", MaxStartBytes+1)} {
		if _, err := DecodeStart([]byte(bad)); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
}

func TestAdmissionAuthorityAndReplay(t *testing.T) {
	req := request("0123456789abcdef")
	denied := ledger(t, 0)
	if _, _, err := denied.Admit(req, req.InputSHA256); !errors.Is(err, ErrDenied) || len(denied.jobs) != 0 {
		t.Fatal(err)
	}
	cfg := config(Parse)
	cfg.Registrations[0].Capability = Render
	if _, err := NewLedger(cfg); !errors.Is(err, ErrInvalid) {
		t.Fatal("registered unsupported execution", err)
	}
	l := ledger(t, Parse)
	if _, _, err := l.Admit(req, digest("f")); !errors.Is(err, ErrStale) || len(l.jobs) != 0 {
		t.Fatal(err)
	}
	j, replay, err := l.Admit(req, req.InputSHA256)
	if err != nil || replay || j.State != Queued || j.PlanSHA256 != digest("c") || j.ToolchainSHA256 != digest("d") {
		t.Fatal(j, replay, err)
	}
	again, replay, err := l.Admit(req, digest("f"))
	if err != nil || !replay || again.ID != j.ID || l.queued != 1 {
		t.Fatal(again, replay, err)
	}
	req.InputSHA256 = digest("f")
	if _, _, err := l.Admit(req, req.InputSHA256); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	req.Operation = "run_examples"
	if _, _, err := l.Admit(req, req.InputSHA256); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
}

func TestConcurrentReplay(t *testing.T) {
	l := ledger(t, Parse)
	req := request("0123456789abcdef")
	var wg sync.WaitGroup
	ids := make(chan string, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j, _, err := l.Admit(req, req.InputSHA256)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- j.ID
		}()
	}
	wg.Wait()
	close(ids)
	first := ""
	for id := range ids {
		if first == "" {
			first = id
		}
		if id != first {
			t.Fatal("duplicate admission")
		}
	}
	if len(l.jobs) != 1 || l.queued != 1 {
		t.Fatal("incorrect counters")
	}
}

func TestLifecycle(t *testing.T) {
	l := ledger(t, Parse)
	admit := func(key string) Job {
		t.Helper()
		j, _, err := l.Admit(request(key), digest("a"))
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	a := admit("aaaaaaaaaaaaaaaa")
	b := admit("bbbbbbbbbbbbbbbb")
	if _, _, err := l.Admit(request("cccccccccccccccc"), digest("a")); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if _, err := l.begin(a.ID, digest("f")); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	if j, err := l.begin(a.ID, digest("a")); err != nil || j.State != Running {
		t.Fatal(j, err)
	}
	if _, err := l.begin(b.ID, digest("a")); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if j, err := l.Cancel(b.ID); err != nil || j.State != Canceled {
		t.Fatal(j, err)
	}
	if j, err := l.Cancel(a.ID); err != nil || j.State != Running || !j.CancelRequested {
		t.Fatal(j, err)
	}
	if j, err := l.finish(a.ID, completion{exitCode: -1, cleanupProven: true}); err != nil || j.State != Canceled || j.EvidenceSHA256 != "" {
		t.Fatal(j, err)
	}
	c := admit("cccccccccccccccc")
	if _, err := l.begin(c.ID, digest("a")); err != nil {
		t.Fatal(err)
	}
	j, err := l.finish(c.ID, completion{exitCode: 0, cleanupProven: true, inputSHA256: digest("a"), evidenceSHA256: digest("e")})
	if err != nil || j.State != Succeeded || j.EvidenceSHA256 != digest("e") {
		t.Fatal(j, err)
	}
	*j.ExitCode = 99
	stored, err := l.Status(c.ID)
	if err != nil || *stored.ExitCode != 0 {
		t.Fatal("caller mutated stored job", err)
	}
	if _, err := l.finish(c.ID, completion{}); !errors.Is(err, ErrTransition) {
		t.Fatal(err)
	}
	if _, _, err := l.Admit(request("dddddddddddddddd"), digest("a")); !errors.Is(err, ErrCapacity) {
		t.Fatal("retention not bounded", err)
	}
}

func TestCompletionAndRecovery(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
		c      completion
		want   State
	}{
		{"no-evidence", false, completion{cleanupProven: true, inputSHA256: digest("a")}, Failed},
		{"changed-input", false, completion{cleanupProven: true, inputSHA256: digest("f"), evidenceSHA256: digest("e")}, Failed},
		{"nonzero-exit", false, completion{exitCode: 1, cleanupProven: true, inputSHA256: digest("a"), evidenceSHA256: digest("e")}, Failed},
		{"confirmed-cancel", true, completion{exitCode: -1, cleanupProven: true}, Canceled},
		{"uncertain-cleanup", true, completion{exitCode: -1}, Interrupted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := ledger(t, Parse)
			req := request("0123456789abcdef")
			j, _, err := l.Admit(req, req.InputSHA256)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := l.begin(j.ID, req.InputSHA256); err != nil {
				t.Fatal(err)
			}
			if tc.cancel {
				if _, err := l.Cancel(j.ID); err != nil {
					t.Fatal(err)
				}
			}
			j, err = l.finish(j.ID, tc.c)
			if err != nil || j.State != tc.want || j.EvidenceSHA256 != "" {
				t.Fatal(j, err)
			}
			if tc.want == Interrupted {
				if _, _, err := l.Admit(request("ffffffffffffffff"), req.InputSHA256); !errors.Is(err, ErrQuarantined) {
					t.Fatal("uncertain cleanup allowed new admission", err)
				}
			}
		})
	}
	l := ledger(t, Parse)
	a, _, err := l.Admit(request("aaaaaaaaaaaaaaaa"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := l.Admit(request("bbbbbbbbbbbbbbbb"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.begin(a.ID, digest("a")); err != nil {
		t.Fatal(err)
	}
	l.interrupt()
	for _, id := range []string{a.ID, b.ID} {
		j, err := l.Status(id)
		if err != nil || j.State != Interrupted {
			t.Fatal(j, err)
		}
	}
	if _, _, err := l.Admit(request("ffffffffffffffff"), digest("a")); !errors.Is(err, ErrQuarantined) {
		t.Fatal("interruption allowed new work", err)
	}
	if l.queued != 0 || l.running != 0 {
		t.Fatal("recovery counters incorrect")
	}
}
