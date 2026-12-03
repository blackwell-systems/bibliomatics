//go:build linux

package operations

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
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
	if _, err := s.finishDocument(j.ID, req.InputSHA256, "book.adoc", []string{"book.adoc"}, fixtureParserResult()); err != nil {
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
	for _, point := range []string{"before-rename", "after-rename", "after-directory-sync"} {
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
			if err != nil || replay != (point != "before-rename") {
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

func TestDurableStoreConcurrentReplay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	s, err := createStore(dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	var wg sync.WaitGroup
	ids := make(chan string, 16)
	for i := 0; i < cap(ids); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j, _, err := s.Admit(req, req.InputSHA256)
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
			t.Fatal("duplicate durable admission")
		}
	}
	if s.revision != 2 {
		t.Fatal("replays created new state generations", s.revision)
	}
}

// This helper is launched as a separate test process. Exit bypasses defers
// and simulates process death, not a graceful Close or power failure.
func TestDurableStoreCrashHelper(t *testing.T) {
	dir := os.Getenv("BOOKTOOL_TEST_CRASH_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	s, err := openStore(dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	point := os.Getenv("BOOKTOOL_TEST_CRASH_POINT")
	s.testHook = func(stage string) error {
		if stage == point {
			os.Exit(73)
		}
		return nil
	}
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if point == "running" {
		if _, err := s.begin(j.ID, req.InputSHA256); err != nil {
			t.Fatal(err)
		}
		os.Exit(73)
	}
	t.Fatal("expected process death was not reached")
}

func TestDurableStoreProcessDeath(t *testing.T) {
	for _, point := range []string{"before-rename", "after-rename", "after-directory-sync", "running"} {
		t.Run(point, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "jobs")
			s, err := createStore(dir, config(Parse))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestDurableStoreCrashHelper$")
			cmd.Env = append(os.Environ(), "BOOKTOOL_TEST_CRASH_DIR="+dir, "BOOKTOOL_TEST_CRASH_POINT="+point)
			raw, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 73 {
				t.Fatal("crash helper did not reach boundary", err, string(raw))
			}
			s2, err := openStore(dir, config(Parse))
			if err != nil {
				t.Fatal("kernel lock not released or state unreadable", err)
			}
			defer s2.Close()
			req := request("0123456789abcdef")
			j, replay, err := s2.Admit(req, req.InputSHA256)
			if err != nil || replay != (point != "before-rename") {
				t.Fatal(j, replay, err)
			}
			if replay && j.State != Interrupted {
				t.Fatal("uncertain work not interrupted", j)
			}
			if _, err := os.Lstat(filepath.Join(dir, "state.next")); !os.IsNotExist(err) {
				t.Fatal("uncommitted candidate left behind", err)
			}
		})
	}
}

// Separate process contention is distinct from two file descriptors in one
// process. The store must never unlink its permanent lock inode.
func TestDurableStoreLockHelper(t *testing.T) {
	dir := os.Getenv("BOOKTOOL_TEST_LOCK_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	s, err := openStore(dir, config(Parse))
	if !errors.Is(err, ErrConflict) {
		if s != nil {
			s.Close()
		}
		t.Fatal("concurrent process acquired ownership", err)
	}
}

func TestDurableStoreProcessOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	s, err := createStore(dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	lockPath := filepath.Join(dir, "owner.lock")
	before, err := os.Stat(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestDurableStoreLockHelper$")
	cmd.Env = append(os.Environ(), "BOOKTOOL_TEST_LOCK_DIR="+dir)
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(raw))
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := openStore(dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	after, err := os.Stat(lockPath)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("lock inode replaced", err)
	}
	req := request("0123456789abcdef")
	j, _, err := s2.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s2.Cancel(j.ID)
	if err != nil || j.State != Canceled {
		t.Fatal(j, err)
	}
	rev := s2.revision
	if j, err := s2.Cancel(j.ID); err != nil || j.State != Canceled || s2.revision != rev {
		t.Fatal("cancel replay changed generation", j, err)
	}
}

func TestDurableStorePrivateFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	s, err := createStore(dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "state.json")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Link(state, alias); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(dir, config(Parse)); err == nil {
		other.Close()
		t.Fatal("accepted hardlinked state file")
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state, 0644); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(dir, config(Parse)); err == nil {
		other.Close()
		t.Fatal("accepted nonprivate state file")
	}
	if err := os.Chmod(state, 0600); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(dir, "state.next")
	if err := os.Symlink(state, next); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(dir, config(Parse)); err == nil {
		other.Close()
		t.Fatal("accepted symlinked staging candidate")
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("state damaged while rejecting staging", err)
	}
}

// TestStateGenerationCanonicalReplay checks the extracted I/O seam against
// the existing codec and verifies that exact replay does not rewrite state.
func TestStateGenerationCanonicalReplay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	cfg := config(Parse)
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	j, replay, err := s.Admit(req, req.InputSHA256)
	if err != nil || replay {
		t.Fatal(j, replay, err)
	}
	j, err = s.Cancel(j.ID)
	if err != nil || j.State != Canceled {
		t.Fatal(j, err)
	}
	want, err := encodeState(snapshotLedger(s.ledger, configIdentity(s.cfg), s.revision))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	before, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, want) {
		t.Fatal("state differs from canonical codec", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	revision := s.revision
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, replay, err := reopened.Admit(req, req.InputSHA256)
	if err != nil || !replay || got.ID != j.ID || got.State != Canceled {
		t.Fatal(got, replay, err)
	}
	if _, err := reopened.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || reopened.revision != revision {
		t.Fatal("replay changed canonical generation", err)
	}
	afterInfo, err := os.Stat(path)
	if err != nil || !os.SameFile(info, afterInfo) {
		t.Fatal("replay replaced committed inode", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "state.next")); !os.IsNotExist(err) {
		t.Fatal("unexpected candidate after replay", err)
	}
}
