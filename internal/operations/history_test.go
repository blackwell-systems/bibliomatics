//go:build linux

package operations

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDurableTransitionHistory(t *testing.T) {
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil || !reflect.DeepEqual(j.History, []JobEvent{{2, "admitted"}}) {
		t.Fatal(j, err)
	}
	j.History[0].Kind = "tampered"
	j, err = s.prepareExecution(j.ID, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.recordContainer(j.ID, digest("c"))
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.Cancel(j.ID)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.finish(j.ID, completion{exitCode: -1, cleanupProven: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []JobEvent{{2, "admitted"}, {3, "prepared"}, {4, "container-recorded"}, {5, "cancel-requested"}, {6, "canceled"}}
	if !reflect.DeepEqual(j.History, want) {
		t.Fatal(j.History)
	}
	if _, err := s.Cancel(j.ID); err != nil || s.revision != 6 {
		t.Fatal("cancel replay altered history", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	j, replay, err := reopened.Admit(req, "")
	if err != nil || !replay || !reflect.DeepEqual(j.History, want) {
		t.Fatal(j, replay, err)
	}
	state := snapshotLedger(reopened.ledger, configIdentity(reopened.cfg), reopened.revision)
	state.Jobs[0].Job.History[1].Kind = "succeeded"
	if _, err := restoreLedger(reopened.cfg, state); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted impossible history", err)
	}
	state.SchemaVersion = 1
	if _, err := restoreLedger(reopened.cfg, state); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted pre-history format", err)
	}
}

func TestRecoveryHistory(t *testing.T) {
	s, j := runningFixture(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Status(j.ID)
	want := []JobEvent{{2, "admitted"}, {3, "started"}, {4, "interrupted"}}
	if err != nil || !reflect.DeepEqual(got.History, want) {
		t.Fatal(got, err)
	}
}

func TestDurableHistoryCapacity(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxRetained = maxDurableJobs + 1
	if _, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
}
