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

func TestPostgresRestrictedTLS(t *testing.T) {
	dsn := os.Getenv("BIBLIOMATICS_POSTGRES_TEST_DSN")
	tlsDSN := os.Getenv("BIBLIOMATICS_POSTGRES_TLS_TEST_DSN")
	if dsn == "" || tlsDSN == "" {
		t.Skip("requires disposable TLS-enabled PostgreSQL service")
	}
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE TABLE IF NOT EXISTS"+strings.TrimPrefix(Schema, "CREATE TABLE")); err != nil {
		t.Fatal(err)
	}
	role := fmt.Sprintf("bibliomatics_tls_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN PASSWORD 'fixture-only' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(ctx, "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	}()
	if _, err := admin.Exec(ctx, "GRANT USAGE ON SCHEMA public TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT, INSERT, UPDATE ON public.bibliomatics_generation_v1 TO "+role); err != nil {
		t.Fatal(err)
	}
	secure, err := pgx.ParseConfig(tlsDSN)
	if err != nil {
		t.Fatal(err)
	}
	scope := role
	if s, err := ConnectRestricted(ctx, secure, scope, true); !errors.Is(err, persistence.ErrInvalid) {
		if s != nil {
			s.Close()
		}
		t.Fatal("admin role accepted", err)
	}
	secure.User, secure.Password = role, "fixture-only"
	insecure := secure.Copy()
	insecure.TLSConfig = nil
	if s, err := ConnectRestricted(ctx, insecure, scope, true); !errors.Is(err, persistence.ErrInvalid) {
		if s != nil {
			s.Close()
		}
		t.Fatal("plaintext config accepted", err)
	}
	wrongName := secure.Copy()
	wrongName.TLSConfig.ServerName = "wrong.example.invalid"
	if s, err := ConnectRestricted(ctx, wrongName, scope, true); err == nil {
		s.Close()
		t.Fatal("certificate hostname mismatch accepted")
	}
	s, err := ConnectRestricted(ctx, secure, scope, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	first, err := persistence.NewGeneration(1, strings.Repeat("a", 64), []byte("verified TLS"))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := s.CompareAndCommit(ctx, persistence.Identity{}, first); out != persistence.Committed || err != nil {
		t.Fatal(out, err)
	}
	if _, err := admin.Exec(ctx, "GRANT DELETE ON public.bibliomatics_generation_v1 TO "+role); err != nil {
		t.Fatal(err)
	}
	second, err := persistence.NewGeneration(2, first.Identity.Config, []byte("must not commit"))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := s.CompareAndCommit(ctx, first.Identity, second); out != persistence.Refused || !errors.Is(err, persistence.ErrInvalid) {
		t.Fatal("overprivileged transaction not refused", out, err)
	}
	if _, err := s.Load(ctx); err == nil {
		t.Fatal("refused session continued")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "REVOKE DELETE ON public.bibliomatics_generation_v1 FROM "+role); err != nil {
		t.Fatal(err)
	}
	reopened, err := ConnectRestricted(ctx, secure, scope, false)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Load(ctx)
	if err != nil || got.Identity != first.Identity {
		t.Fatal("refused mutation changed generation", err)
	}
}
