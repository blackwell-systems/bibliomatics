//go:build linux

package operations

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestDurableRecoveryRecord(t *testing.T) {
	cfg := config(Parse)
	dir := filepath.Join(t.TempDir(), "jobs")
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareExecution(j.ID, j.InputSHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := s.recordContainer(j.ID, digest("c")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.finish(j.ID, completion{exitCode: -1}); err != nil {
		t.Fatal(err)
	}
	if err := s.recordRecovery(j.ID, recoveryObservation{ContainerID: digest("d"), Absent: true}); !errors.Is(err, ErrInvalid) {
		t.Fatal("wrong container observation", err)
	}
	if err := s.recordRecovery(j.ID, recoveryObservation{ContainerID: digest("c")}); !errors.Is(err, ErrInvalid) {
		t.Fatal("unconfirmed absence recorded", err)
	}
	if err := s.recordRecovery(j.ID, recoveryObservation{ContainerID: digest("c"), Removed: true, Absent: true}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Status(j.ID)
	if err != nil || got.State != Interrupted || got.Recovery == nil || len(got.History) != maxJobEvents {
		t.Fatal(got, err)
	}
	rev := s.revision
	got.Recovery.Absent = false
	if err := s.recordRecovery(j.ID, recoveryObservation{ContainerID: digest("c"), Absent: true}); err != nil || s.revision != rev {
		t.Fatal("recovery replay replaced history", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err = reopened.Status(j.ID)
	if err != nil || !got.Recovery.Absent || !got.Recovery.Removed || got.Recovery.Revision != rev {
		t.Fatal(got, err)
	}
	if _, _, err := reopened.Admit(request("ffffffffffffffff"), digest("a")); !errors.Is(err, ErrQuarantined) {
		t.Fatal("cleanup lifted quarantine", err)
	}
}
