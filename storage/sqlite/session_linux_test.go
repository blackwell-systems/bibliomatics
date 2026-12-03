//go:build linux && cgo

package sqlite

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func generation(t *testing.T, revision uint64, raw []byte) persistence.Generation {
	t.Helper()
	g, err := persistence.NewGeneration(revision, strings.Repeat("a", 64), raw)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func seed(t *testing.T, dir string) (*Session, persistence.Generation) {
	t.Helper()
	s, err := Create(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	first := generation(t, 1, []byte("first"))
	if out, err := s.CompareAndCommit(context.Background(), persistence.Identity{}, first); err != nil || out != persistence.Committed {
		t.Fatal(out, err)
	}
	return s, first
}

func TestSQLiteConditionalGeneration(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "store")
	s, first := seed(t, dir)
	if other, err := Open(ctx, dir); !errors.Is(err, persistence.ErrConflict) {
		if other != nil {
			other.Close()
		}
		t.Fatal("second owner accepted", err)
	}
	second := generation(t, 2, bytes.Repeat([]byte{0x5a}, persistence.MaxGenerationBytes))
	wrong := first.Identity
	wrong.Digest = strings.Repeat("b", 64)
	if out, err := s.CompareAndCommit(ctx, wrong, second); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal(out, err)
	}
	if out, err := s.CompareAndCommit(ctx, first.Identity, second); out != persistence.Committed || err != nil {
		t.Fatal(out, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Load(ctx)
	if err != nil || got.Identity != second.Identity || !bytes.Equal(got.Bytes, second.Bytes) {
		t.Fatal("generation did not survive reopen", err)
	}
	if out, err := reopened.CompareAndCommit(ctx, first.Identity, second); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("stale write accepted", out, err)
	}
}

func TestSQLiteLostAcknowledgment(t *testing.T) {
	for _, point := range []string{"before-commit", "after-commit"} {
		t.Run(point, func(t *testing.T) {
			ctx := context.Background()
			dir := filepath.Join(t.TempDir(), "store")
			s, first := seed(t, dir)
			second := generation(t, 2, []byte("second"))
			s.testHook = func(stage string) error {
				if stage == point {
					return errors.New("injected acknowledgment failure")
				}
				return nil
			}
			if out, err := s.CompareAndCommit(ctx, first.Identity, second); out != persistence.Unknown || !errors.Is(err, persistence.ErrUnknown) {
				t.Fatal(out, err)
			}
			if _, err := s.Load(ctx); !errors.Is(err, persistence.ErrUnknown) {
				t.Fatal("uncertain session continued", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			got, err := reopened.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := persistence.Refused
			if point == "after-commit" {
				want = persistence.Committed
			}
			if outcome := persistence.Resolve(first.Identity, second, got.Identity); outcome != want {
				t.Fatal(outcome, want)
			}
		})
	}
}

func TestSQLiteCrashHelper(t *testing.T) {
	dir := os.Getenv("BIBLIOMATICS_SQLITE_CRASH_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	ctx := context.Background()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	point := os.Getenv("BIBLIOMATICS_SQLITE_CRASH_POINT")
	s.testHook = func(stage string) error {
		if stage == point {
			os.Exit(73)
		}
		return nil
	}
	_, _ = s.CompareAndCommit(ctx, first.Identity, generation(t, 2, []byte("second")))
	t.Fatal("crash point not reached")
}

func TestSQLiteProcessDeath(t *testing.T) {
	for _, point := range []string{"before-commit", "after-commit"} {
		t.Run(point, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			s, first := seed(t, dir)
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteCrashHelper$")
			cmd.Env = append(os.Environ(), "BIBLIOMATICS_SQLITE_CRASH_DIR="+dir, "BIBLIOMATICS_SQLITE_CRASH_POINT="+point)
			raw, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 73 {
				t.Fatal("subprocess did not crash at boundary", err, string(raw))
			}
			reopened, err := Open(context.Background(), dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			got, err := reopened.Load(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			want := persistence.Refused
			if point == "after-commit" {
				want = persistence.Committed
			}
			if got := persistence.Resolve(first.Identity, generation(t, 2, []byte("second")), got.Identity); got != want {
				t.Fatal("unexpected crash outcome", got, want)
			}
		})
	}
}

func TestSQLiteRefusesMissingGeneration(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "store")
	s, err := Create(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(ctx, dir); !errors.Is(err, persistence.ErrAbsent) {
		if other != nil {
			other.Close()
		}
		t.Fatal("missing generation silently reinitialized", err)
	}
}

func TestSQLiteLockHelper(t *testing.T) {
	dir := os.Getenv("BIBLIOMATICS_SQLITE_LOCK_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	if other, err := Open(context.Background(), dir); !errors.Is(err, persistence.ErrConflict) {
		if other != nil {
			other.Close()
		}
		t.Fatal("second process acquired owner lock", err)
	}
}

func TestSQLiteProcessOwnershipAndCancellation(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "store")
	s, first := seed(t, dir)
	lockPath := filepath.Join(dir, "owner.lock")
	before, err := os.Stat(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteLockHelper$")
	cmd.Env = append(os.Environ(), "BIBLIOMATICS_SQLITE_LOCK_DIR="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if out, err := s.CompareAndCommit(canceled, first.Identity, generation(t, 2, []byte("next"))); out != persistence.Refused || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled transaction dispatched", out, err)
	}
	got, err := s.Load(ctx)
	if err != nil || got.Identity != first.Identity {
		t.Fatal("canceled transaction changed state", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	after, err := os.Stat(lockPath)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("owner lock inode replaced", err)
	}
}

func TestSQLiteMissingRowCannotResetHistory(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "store")
	s, first := seed(t, dir)
	if _, err := s.db.ExecContext(ctx, "DELETE FROM generation"); err != nil {
		t.Fatal(err)
	}
	if out, err := s.CompareAndCommit(ctx, persistence.Identity{}, first); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
		t.Fatal("missing row initialized in existing owner", out, err)
	}
	if _, err := s.Load(ctx); !errors.Is(err, persistence.ErrAbsent) {
		t.Fatal("missing row concealed", err)
	}
	if _, err := s.Load(ctx); !errors.Is(err, persistence.ErrUnknown) {
		t.Fatal("owner continued after missing row", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(ctx, dir); !errors.Is(err, persistence.ErrAbsent) {
		if other != nil {
			other.Close()
		}
		t.Fatal("missing row reset during reopen", err)
	}
}

func TestSQLiteCorruptPayloadRefused(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "store")
	s, _ := seed(t, dir)
	if _, err := s.db.ExecContext(ctx, "UPDATE generation SET payload = ?", []byte("wrong bytes")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(ctx); !errors.Is(err, persistence.ErrInvalid) {
		t.Fatal("corrupt payload accepted", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(ctx, dir); !errors.Is(err, persistence.ErrInvalid) {
		if other != nil {
			other.Close()
		}
		t.Fatal("corrupt payload accepted on reopen", err)
	}
}
