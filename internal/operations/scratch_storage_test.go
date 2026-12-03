//go:build linux

package operations

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesystemScratchExactAllocation(t *testing.T) {
	f := filesystemScratchStorage{dir: t.TempDir()}
	id := strings.Repeat("a", 32)
	a, err := f.allocate(workScratch, id)
	if err != nil || a.path != filepath.Join(f.dir, "work-"+id) {
		t.Fatal(a, err)
	}
	if _, err := f.allocate(workScratch, id); err == nil {
		t.Fatal("existing directory adopted")
	}
	if _, err := f.allocate(workScratch, "../escape"); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid id accepted", err)
	}
	if _, err := f.allocate(scratchKind("other"), id); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid kind accepted", err)
	}
	peer, err := f.allocate(recoveryScratch, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(peer.path, "keep"), []byte("peer"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.remove(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(a.path); !os.IsNotExist(err) {
		t.Fatal("work directory retained after proven cleanup", err)
	}
	if raw, err := os.ReadFile(filepath.Join(peer.path, "keep")); err != nil || string(raw) != "peer" {
		t.Fatal("peer modified", err)
	}
	if err := f.remove(peer); err != nil {
		t.Fatal(err)
	}
}

func TestFilesystemScratchReplacementDenied(t *testing.T) {
	f := filesystemScratchStorage{dir: t.TempDir()}
	a, err := f.allocate(workScratch, strings.Repeat("b", 32))
	if err != nil {
		t.Fatal(err)
	}
	moved := a.path + "-old"
	if err := os.Rename(a.path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(a.path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := f.remove(a); !errors.Is(err, ErrQuarantined) {
		t.Fatal("replacement removed", err)
	}
	for _, path := range []string{a.path, moved} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal("directory lost", path, err)
		}
	}
}

func TestDurableScratchRequiresLeaseAndRunningJob(t *testing.T) {
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	job, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.allocateScratch(workScratch, job.ID); !errors.Is(err, ErrTransition) {
		t.Fatal("unleased queued allocation", err)
	}
	if err := s.holdAttempt(); err != nil {
		t.Fatal(err)
	}
	defer s.releaseAttempt()
	if _, err := s.allocateScratch(workScratch, job.ID); !errors.Is(err, ErrTransition) {
		t.Fatal("leased queued allocation", err)
	}
	if _, err := s.begin(job.ID, req.InputSHA256); err != nil {
		t.Fatal(err)
	}
	a, err := s.allocateScratch(workScratch, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.allocateScratch(recoveryScratch, job.ID); !errors.Is(err, ErrTransition) {
		t.Fatal("recovery allocation during attempt", err)
	}
	if err := s.removeScratch(a); err != nil {
		t.Fatal(err)
	}
}
