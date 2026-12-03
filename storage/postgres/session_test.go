package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
	"github.com/jackc/pgx/v5"
)

func TestPostgresTransactions(t *testing.T) {
	dsn := os.Getenv("BIBLIOMATICS_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL service")
	}
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE TABLE IF NOT EXISTS"+strings.TrimPrefix(Schema, "CREATE TABLE")); err != nil {
		t.Fatal(err)
	}
	for _, point := range []string{"before-commit", "after-commit"} {
		t.Run(point, func(t *testing.T) {
			scope := fmt.Sprintf("test-%d", time.Now().UnixNano())
			s, err := Connect(ctx, cfg, scope, true)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			first, err := persistence.NewGeneration(1, strings.Repeat("a", 64), []byte("first"))
			if err != nil {
				t.Fatal(err)
			}
			if out, err := s.CompareAndCommit(ctx, persistence.Identity{}, first); out != persistence.Committed || err != nil {
				t.Fatal(out, err)
			}
			if other, err := Connect(ctx, cfg, scope, false); !errors.Is(err, persistence.ErrConflict) {
				if other != nil {
					other.Close()
				}
				t.Fatal("second session accepted", err)
			}
			second, err := persistence.NewGeneration(2, first.Identity.Config, bytes.Repeat([]byte{0x7a}, persistence.MaxGenerationBytes))
			if err != nil {
				t.Fatal(err)
			}
			wrong := first.Identity
			wrong.Digest = strings.Repeat("b", 64)
			if out, err := s.CompareAndCommit(ctx, wrong, second); out != persistence.Refused || !errors.Is(err, persistence.ErrConflict) {
				t.Fatal(out, err)
			}
			s.testHook = func(stage string) error {
				if stage == point {
					return errors.New("lost acknowledgment")
				}
				return nil
			}
			if out, err := s.CompareAndCommit(ctx, first.Identity, second); out != persistence.Unknown || !errors.Is(err, persistence.ErrUnknown) {
				t.Fatal(out, err)
			}
			if _, err := s.Load(ctx); !errors.Is(err, persistence.ErrUnknown) {
				t.Fatal("poisoned session continued", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Connect(ctx, cfg, scope, false)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			got, err := reopened.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := first
			if point == "after-commit" {
				want = second
			}
			if got.Identity != want.Identity || !bytes.Equal(got.Bytes, want.Bytes) {
				t.Fatal("wrong recovered generation")
			}
		})
	}
}

func TestPostgresConnectionDeath(t *testing.T) {
	dsn := os.Getenv("BIBLIOMATICS_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL service")
	}
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE TABLE IF NOT EXISTS"+strings.TrimPrefix(Schema, "CREATE TABLE")); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"before-commit", "after-commit"} {
		t.Run(stage, func(t *testing.T) {
			scope := fmt.Sprintf("death-%d", time.Now().UnixNano())
			s, err := Connect(ctx, cfg, scope, true)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			first, err := persistence.NewGeneration(1, strings.Repeat("a", 64), []byte("first"))
			if err != nil {
				t.Fatal(err)
			}
			if out, err := s.CompareAndCommit(ctx, persistence.Identity{}, first); out != persistence.Committed || err != nil {
				t.Fatal(out, err)
			}
			second, err := persistence.NewGeneration(2, first.Identity.Config, []byte("second"))
			if err != nil {
				t.Fatal(err)
			}
			s.testHook = func(point string) error {
				if point != stage {
					return nil
				}
				var killed bool
				if err := admin.QueryRow(ctx, "SELECT pg_terminate_backend($1, 5000)", int32(s.pid)).Scan(&killed); err != nil || !killed {
					t.Fatalf("termination not confirmed: %v %v", killed, err)
				}
				// Before commit, let the real dead connection fail COMMIT.
				// After commit, model lost acknowledgment on that dead owner.
				if point == "after-commit" {
					return errors.New("connection terminated after commit")
				}
				return nil
			}
			if out, err := s.CompareAndCommit(ctx, first.Identity, second); out != persistence.Unknown || !errors.Is(err, persistence.ErrUnknown) {
				t.Fatal(out, err)
			}
			if _, err := s.Load(ctx); err == nil {
				t.Fatal("dead owner continued")
			}
			if out, err := s.CompareAndCommit(ctx, first.Identity, second); out != persistence.Unknown || err == nil {
				t.Fatal("dead owner retried", out, err)
			}
			_ = s.Close()
			reopened, err := Connect(ctx, cfg, scope, false)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			want := first
			if stage == "after-commit" {
				want = second
			}
			got, err := reopened.Load(ctx)
			if err != nil || got.Identity != want.Identity || !bytes.Equal(got.Bytes, want.Bytes) {
				t.Fatal("wrong generation after backend termination", err)
			}
		})
	}
}
