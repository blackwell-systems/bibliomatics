//go:build linux

package operations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDurableStoreReplayAndOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	cfg := config(Parse)
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if other, err := openStore(dir, cfg); !errors.Is(err, ErrConflict) {
		if other != nil {
			other.Close()
		}
		t.Fatal("second owner admitted", err)
	}
	req := request("0123456789abcdef")
	j, replay, err := s.Admit(req, req.InputSHA256)
	if err != nil || replay {
		t.Fatal(j, replay, err)
	}
	if _, err := s.begin(j.ID, req.InputSHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := s.finish(j.ID, completion{exitCode: 0, cleanupProven: true, inputSHA256: req.InputSHA256, evidenceSHA256: digest("e")}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	recovered, replay, err := s2.Admit(req, digest("f"))
	if err != nil || !replay || recovered.ID != j.ID || recovered.State != Succeeded {
		t.Fatal(recovered, replay, err)
	}
	req.InputSHA256 = digest("f")
	if _, _, err := s2.Admit(req, req.InputSHA256); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestDurableStoreRecovery(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	cfg := config(Parse)
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _, err := s.Admit(request("aaaaaaaaaaaaaaaa"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := s.Admit(request("bbbbbbbbbbbbbbbb"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.begin(a.ID, digest("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cancel(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		s2, err := openStore(dir, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{a.ID, b.ID} {
			j, err := s2.Status(id)
			if err != nil || j.State != Interrupted {
				t.Fatal(j, err)
			}
		}
		if _, _, err := s2.Admit(request("cccccccccccccccc"), digest("a")); !errors.Is(err, ErrQuarantined) {
			t.Fatal("new work admitted after interruption", err)
		}
		if err := s2.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDurableStoreCommitBoundary(t *testing.T) {
	for _, point := range []string{"before-rename", "after-rename"} {
		t.Run(point, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "jobs")
			cfg := config(Parse)
			s, err := createStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			s.testHook = func(stage string) error {
				if stage == point {
					return errors.New("injected commit failure")
				}
				return nil
			}
			req := request("0123456789abcdef")
			if j, _, err := s.Admit(req, req.InputSHA256); !errors.Is(err, ErrQuarantined) || j.ID != "" {
				t.Fatal("reported uncertain success", j, err)
			}
			if _, _, err := s.Admit(req, req.InputSHA256); !errors.Is(err, ErrQuarantined) {
				t.Fatal("poisoned owner continued", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s2, err := openStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s2.Close()
			j, replay, err := s2.Admit(req, req.InputSHA256)
			if err != nil || replay != (point == "after-rename") {
				t.Fatal(j, replay, err)
			}
			if replay && j.State != Interrupted {
				t.Fatal("committed admission was not reconciled", j)
			}
		})
	}
}

func TestDurableStoreRejectsCorruptionAndRebinding(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	cfg := config(Parse)
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	changed := config(Parse)
	changed.Registrations[0].PlanSHA256 = digest("f")
	if other, err := openStore(dir, changed); err == nil {
		other.Close()
		t.Fatal("accepted changed registration")
	}
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(dir, cfg); err == nil {
		other.Close()
		t.Fatal("accepted corrupt state")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(dir, cfg); err == nil {
		other.Close()
		t.Fatal("reset missing state")
	}
	if other, err := createStore(dir, cfg); err == nil {
		other.Close()
		t.Fatal("reinitialized existing directory")
	}
}
