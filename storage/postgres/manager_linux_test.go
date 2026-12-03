//go:build linux

package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
	"github.com/jackc/pgx/v5"
)

func TestPostgresLocalOwnerIntegration(t *testing.T) {
	dsn := os.Getenv("BIBLIOMATICS_POSTGRES_TEST_DSN")
	tlsDSN := os.Getenv("BIBLIOMATICS_POSTGRES_TLS_TEST_DSN")
	image := os.Getenv("BIBLIOMATICS_POSTGRES_PARSER_IMAGE")
	if dsn == "" || tlsDSN == "" || image == "" {
		t.Skip("requires disposable TLS database and reviewed local Docker parser")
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
	role := fmt.Sprintf("bibliomatics_owner_%d", time.Now().UnixNano())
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
	secure.User, secure.Password = role, "fixture-only"
	var active *Session
	connections := 0
	factory := func(ctx context.Context, _ string, create bool) (persistence.Session, error) {
		connections++
		s, err := ConnectRestricted(ctx, secure, role, create)
		if err != nil {
			return nil, err
		}
		active = s
		return s, nil
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= PostgreSQL fixture\n\n== Verification\n\nVerified parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	operator := operations.OperatorConfig{Root: root, Store: filepath.Join(t.TempDir(), "store"), ImageID: image,
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true}
	deployment := strings.Repeat("a", 64)
	info, err := operations.InitExperimentalPostgresProvider(ctx, operator, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := operations.OpenOperator(operator); err == nil {
		s.Close()
		t.Fatal("filesystem opened PostgreSQL store")
	}
	s, err := operations.OpenExperimentalPostgresProvider(ctx, operator, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if other, err := operations.OpenExperimentalPostgresProvider(ctx, operator, deployment, factory); err == nil {
		other.Close()
		t.Fatal("second local owner accepted")
	}
	out, err := s.Run(ctx, info.InputSHA256, "postgres-owner-fixture-0001")
	if err != nil || out.Replay || out.Job.State != operations.Succeeded {
		t.Fatal(out, err)
	}
	result, err := s.Result(ctx, out.Job.ID)
	if err != nil || result.Receipt == nil {
		t.Fatal("missing receipt", err)
	}
	var killed bool
	if err := admin.QueryRow(ctx, "SELECT pg_terminate_backend($1, 5000)", int32(active.pid)).Scan(&killed); err != nil || !killed {
		t.Fatal("backend termination not confirmed", err)
	}
	if _, err := s.List(); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("dead owner returned cached state", err)
	}
	if _, err := s.Run(ctx, info.InputSHA256, "postgres-owner-fixture-0002"); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("dead owner admitted work", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	before := connections
	if wrong, err := operations.OpenExperimentalPostgresProvider(ctx, operator, strings.Repeat("b", 64), factory); err == nil {
		wrong.Close()
		t.Fatal("wrong deployment accepted")
	}
	if connections != before {
		t.Fatal("wrong deployment reached database factory")
	}
	// Copy the namespace and owner marker with a different lock inode. Remote scope
	// availability alone cannot authorize a new local owner.
	copyConfig := operator
	copyConfig.Store = filepath.Join(t.TempDir(), "copy")
	if err := os.Mkdir(copyConfig.Store, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copyConfig.Store, "owner.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(copyConfig.Store, "state-provider-postgres-v1"), 0700); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(operator.Store, "state-provider-postgres-v1", "owner.binding")
	marker, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copyConfig.Store, "state-provider-postgres-v1", "owner.binding"), marker, 0600); err != nil {
		t.Fatal(err)
	}
	if wrong, err := operations.OpenExperimentalPostgresProvider(ctx, copyConfig, deployment, factory); err == nil {
		wrong.Close()
		t.Fatal("copied local owner accepted")
	}
	if connections != before {
		t.Fatal("copied owner reached database factory")
	}
	reopened, err := operations.OpenExperimentalPostgresProvider(ctx, operator, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replay, err := reopened.Run(ctx, info.InputSHA256, "postgres-owner-fixture-0001")
	if err != nil || !replay.Replay || replay.Job.ID != out.Job.ID {
		t.Fatal(replay, err)
	}
	again, err := reopened.Result(ctx, out.Job.ID)
	if err != nil || again.ReceiptSHA256 != result.ReceiptSHA256 {
		t.Fatal("receipt changed", err)
	}
	if err := os.Remove(markerPath); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.List(); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("live owner accepted missing binding marker", err)
	}
	if _, err := reopened.Run(ctx, info.InputSHA256, "postgres-owner-fixture-0003"); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("missing binding marker admitted work", err)
	}
}
