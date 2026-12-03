//go:build linux

package operations

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestDurableDependencyGraph(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxQueued, cfg.MaxRetained = 4, 6
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _, err := s.Admit(request("aaaaaaaaaaaaaaaa"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	req := request("bbbbbbbbbbbbbbbb")
	b, _, err := s.admitAfter(req, digest("a"), []string{a.ID})
	if err != nil || len(b.DependsOn) != 1 {
		t.Fatal(b, err)
	}
	b.DependsOn[0] = ""
	if _, _, err := s.Admit(req, digest("a")); !errors.Is(err, ErrConflict) {
		t.Fatal("changed dependencies accepted on replay", err)
	}
	if _, err := s.prepareExecution(b.ID, digest("a")); !errors.Is(err, errDependencyPending) {
		t.Fatal("dependent started before predecessor", err)
	}
	if _, err := s.prepareExecution(a.ID, digest("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.finishDocument(a.ID, digest("a"), "book.adoc", []string{"book.adoc"}, fixtureParserResult()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareExecution(b.ID, digest("a")); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, replay, err := reopened.admitAfter(req, "", []string{a.ID})
	if err != nil || !replay || got.State != Interrupted || got.DependsOn[0] != a.ID {
		t.Fatal(got, replay, err)
	}
	state := snapshotLedger(reopened.ledger, configIdentity(cfg), reopened.revision)
	for i := range state.Jobs {
		if state.Jobs[i].Job.ID == a.ID {
			state.Jobs[i].Job.DependsOn = []string{b.ID}
		}
	}
	if _, err := restoreLedger(cfg, state); !errors.Is(err, ErrInvalid) {
		t.Fatal("cycle accepted on restore", err)
	}
}

func TestDependencyDenialAndFailure(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxQueued, cfg.MaxRetained = 4, 6
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _, err := s.Admit(request("aaaaaaaaaaaaaaaa"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	req := request("bbbbbbbbbbbbbbbb")
	for _, ids := range [][]string{{a.ID, a.ID}, {"../bad"}, {"ffffffffffffffffffffffffffffffff"}} {
		if _, _, err := s.admitAfter(req, digest("a"), ids); err == nil {
			t.Fatal("invalid dependency admitted", ids)
		}
	}
	req.InputSHA256 = digest("b")
	if _, _, err := s.admitAfter(req, digest("b"), []string{a.ID}); !errors.Is(err, ErrDenied) {
		t.Fatal("cross-input dependency accepted", err)
	}
	req.InputSHA256 = digest("a")
	b, _, err := s.admitAfter(req, digest("a"), []string{a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cancel(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareExecution(b.ID, digest("a")); !errors.Is(err, errDependencyFailed) {
		t.Fatal("failed predecessor authorized dependent", err)
	}
}

func TestDifferentInputAttemptsCannotOverlap(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxRunning, cfg.MaxRetained = 2, 4
	l, err := NewLedger(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a, _, err := l.Admit(request("aaaaaaaaaaaaaaaa"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	req := request("bbbbbbbbbbbbbbbb")
	req.InputSHA256 = digest("b")
	b, _, err := l.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.begin(a.ID, a.InputSHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := l.begin(b.ID, b.InputSHA256); !errors.Is(err, ErrCapacity) {
		t.Fatal("different input generations overlapped", err)
	}
}
