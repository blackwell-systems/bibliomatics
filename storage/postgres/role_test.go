package postgres

import (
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

// These tests modify a disposable CI database only. Do not point the test
// DSN at a database with real data or at an installed production provider.
func TestPostgresDurabilityAndRole(t *testing.T) {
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
	table := "public.bibliomatics_generation_v1"
	scope := fmt.Sprintf("role-%d", time.Now().UnixNano())
	t.Run("unlogged-denial", func(t *testing.T) {
		if _, err := admin.Exec(ctx, "ALTER TABLE "+table+" SET UNLOGGED"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "ALTER TABLE "+table+" SET LOGGED"); err != nil {
				t.Error(err)
			}
		})
		s, err := Connect(ctx, cfg, scope, true)
		if s != nil {
			s.Close()
		}
		if !errors.Is(err, persistence.ErrInvalid) {
			t.Fatal("unlogged table accepted", err)
		}
	})
	t.Run("restricted-role", func(t *testing.T) {
		// Use a generated identifier, never interpolate a caller-supplied name.
		role := fmt.Sprintf("bibliomatics_fixture_%d", time.Now().UnixNano())
		if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN PASSWORD 'fixture-only' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DROP OWNED BY "+role); err != nil {
				t.Error(err)
			}
			if _, err := admin.Exec(ctx, "DROP ROLE "+role); err != nil {
				t.Error(err)
			}
		})
		if _, err := admin.Exec(ctx, "GRANT USAGE ON SCHEMA public TO "+role); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, "GRANT SELECT, INSERT, UPDATE ON "+table+" TO "+role); err != nil {
			t.Fatal(err)
		}
		restricted := cfg.Copy()
		restricted.User, restricted.Password = role, "fixture-only"
		s, err := Connect(ctx, restricted, scope, true)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		g, err := persistence.NewGeneration(1, strings.Repeat("a", 64), []byte("restricted-role"))
		if err != nil {
			t.Fatal(err)
		}
		if out, err := s.CompareAndCommit(ctx, persistence.Identity{}, g); out != persistence.Committed || err != nil {
			t.Fatal(out, err)
		}
		if err := verifyRestrictedRole(ctx, s.conn); err != nil {
			t.Fatal("least-privilege role refused", err)
		}
		for _, query := range []string{
			"DELETE FROM " + table + " WHERE false",
			"TRUNCATE TABLE " + table,
			"ALTER TABLE " + table + " SET UNLOGGED",
		} {
			if _, err := s.conn.Exec(ctx, query); err == nil {
				t.Fatal("restricted role accepted forbidden statement", query)
			}
		}
		if _, err := admin.Exec(ctx, "GRANT DELETE ON "+table+" TO "+role); err != nil {
			t.Fatal(err)
		}
		if err := verifyRestrictedRole(ctx, s.conn); !errors.Is(err, persistence.ErrInvalid) {
			t.Fatal("overprivileged role accepted", err)
		}
		if err := verifyRestrictedRole(ctx, admin); !errors.Is(err, persistence.ErrInvalid) {
			t.Fatal("administrator accepted as restricted execution role", err)
		}
	})
}
