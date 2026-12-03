//go:build linux

package operations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationRetirementExactAndInert(t *testing.T) {
	for _, point := range []string{"", "retirement-before-rename", "retirement-after-rename"} {
		t.Run(point, func(t *testing.T) {
			parent := t.TempDir()
			source, stage := filepath.Join(parent, "source"), filepath.Join(parent, "stage")
			cfg := config(Parse)
			s, err := createStore(source, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			in, err := s.exportQuiescent()
			if err != nil {
				t.Fatal(err)
			}
			if err := stageMigrationExport(cfg, stage, in); err != nil {
				t.Fatal(err)
			}
			// Changes after staging invalidate retirement.
			req := request("0123456789abcdef")
			j, _, err := s.Admit(req, req.InputSHA256)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Cancel(j.ID); err != nil {
				t.Fatal(err)
			}
			if err := s.retireMigrationSource(stage); !errors.Is(err, ErrConflict) {
				t.Fatal("stale stage retired source", err)
			}
			in, err = s.exportQuiescent()
			if err != nil {
				t.Fatal(err)
			}
			stage = filepath.Join(parent, "fresh")
			if err := stageMigrationExport(cfg, stage, in); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(filepath.Join(source, "owner.lock"))
			if err != nil {
				t.Fatal(err)
			}
			if point != "" {
				s.testHook = func(at string) error {
					if at == point {
						return errors.New("injected retirement interruption")
					}
					return nil
				}
			}
			err = s.retireMigrationSource(stage)
			if (point == "" && err != nil) || (point != "" && !errors.Is(err, ErrQuarantined)) {
				t.Fatal("unexpected retirement outcome", err)
			}
			if _, _, err := s.Admit(req, req.InputSHA256); !errors.Is(err, ErrQuarantined) {
				t.Fatal("retired owner continued", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if other, err := openStore(source, cfg); err == nil {
				other.Close()
				t.Fatal("retired source reopened")
			}
			if other, err := createStore(source, cfg); err == nil {
				other.Close()
				t.Fatal("retired source reinitialized")
			}
			if other, err := openStore(stage, cfg); err == nil {
				other.Close()
				t.Fatal("inert stage opened")
			}
			lock, err := acquireStoreLock(filepath.Join(source, "owner.lock"), false)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()
			after, err := lock.Stat()
			if err != nil || !os.SameFile(before, after) {
				t.Fatal("source lock replaced", err)
			}
			err = verifyRetirementLocked(source, stage, in)
			if (point == "retirement-before-rename" && err == nil) || (point != "retirement-before-rename" && err != nil) {
				t.Fatal("wrong exact retirement observation", err)
			}
		})
	}
}
