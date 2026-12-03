//go:build linux

package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	t.Run("filesystem-migration", func(t *testing.T) {
		testPostgresMigration(t, ctx, secure, role+"-migration", operator, deployment, false)
	})
	t.Run("filesystem-migration-resume", func(t *testing.T) {
		testPostgresMigration(t, ctx, secure, role+"-resume", operator, deployment, true)
	})
	t.Run("active-connection-loss", func(t *testing.T) {
		slowImage := os.Getenv("BIBLIOMATICS_POSTGRES_SLOW_PARSER_IMAGE")
		if slowImage == "" {
			t.Skip("requires reviewed slow-parser fixture")
		}
		testPostgresActiveLoss(t, ctx, admin, secure, role+"-active", operator, slowImage, deployment)
	})
}

func testPostgresActiveLoss(t *testing.T, ctx context.Context, admin *pgx.Conn, secure *pgx.ConnConfig, scope string, operator operations.OperatorConfig, image, deployment string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	operator.Store = filepath.Join(t.TempDir(), "active-store")
	operator.ImageID = image
	var active *Session
	factory := func(ctx context.Context, _ string, create bool) (persistence.Session, error) {
		s, err := ConnectRestricted(ctx, secure, scope, create)
		if err != nil {
			return nil, err
		}
		active = s
		return s, nil
	}
	info, err := operations.InitExperimentalPostgresProvider(ctx, operator, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	s, err := operations.OpenExperimentalPostgresProvider(ctx, operator, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	type response struct {
		out operations.RunOutcome
		err error
	}
	finished := make(chan response, 1)
	const key = "postgres-active-loss-0001"
	go func() {
		out, err := s.Run(ctx, info.InputSHA256, key)
		finished <- response{out, err}
	}()
	// Observe actual daemon running state, not just the durable running row.
	// This image is unique to the disposable acceptance workflow.
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var container, job string
	var observationErr error
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
observe:
	for {
		select {
		case r := <-finished:
			t.Fatalf("attempt ended before active observation: %+v %v", r.out, r.err)
		case <-deadline.C:
			observationErr = errors.New("no running slow fixture observed")
			break observe
		case <-ctx.Done():
			observationErr = ctx.Err()
			break observe
		case <-ticker.C:
			raw, err := exec.CommandContext(ctx, "docker", "ps", "--no-trunc", "--filter", "ancestor="+image,
				"--filter", "label=org.booktool.restricted-parser=true", "--format", "{{.ID}} {{.Label \"org.booktool.job\"}}").Output()
			if err != nil {
				observationErr = err
				break observe
			}
			fields := strings.Fields(string(raw))
			if len(fields) == 2 && len(fields[0]) == 64 && len(fields[1]) == 32 {
				container, job = fields[0], fields[1]
				break observe
			}
			if len(fields) != 0 {
				observationErr = errors.New("ambiguous running fixture")
				break observe
			}
		}
	}
	if observationErr == nil {
		var killed bool
		if err := admin.QueryRow(ctx, "SELECT pg_terminate_backend($1, 5000)", int32(active.pid)).Scan(&killed); err != nil || !killed {
			observationErr = fmt.Errorf("backend termination not confirmed: %v %v", killed, err)
		}
	}
	if observationErr != nil {
		cancel()
		<-finished
		t.Fatal(observationErr)
	}
	r := <-finished
	if !errors.Is(r.err, operations.ErrQuarantined) || r.out.Job.State == operations.Succeeded {
		t.Fatal("dead active session acknowledged success", r.out, r.err)
	}
	if _, err := s.List(); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("dead owner returned state", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := operations.OpenExperimentalPostgresProvider(ctx, operator, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	list, err := reopened.List()
	if err != nil || !list.Quarantined || len(list.Jobs) != 1 || list.Jobs[0].ID != job ||
		list.Jobs[0].ContainerID != container || list.Jobs[0].State != operations.Interrupted {
		t.Fatal("interrupted history not preserved", list, err)
	}
	inspection, err := reopened.Result(ctx, job)
	if err != nil || inspection.Status != "unavailable" || inspection.JobID != job || inspection.Receipt != nil || inspection.ReceiptSHA256 != "" || len(inspection.Document) != 0 || list.Jobs[0].EvidenceSHA256 != "" {
		t.Fatal("interrupted attempt exposed success evidence", inspection, err)
	}
	replay, err := reopened.Run(ctx, info.InputSHA256, key)
	if err != nil || !replay.Replay || replay.Job.ID != job || replay.Job.State != operations.Interrupted {
		t.Fatal("interrupted exact replay mismatch", replay, err)
	}
	if _, err := reopened.Run(ctx, info.InputSHA256, "postgres-active-loss-0002"); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("fresh work admitted under quarantine", err)
	}
	recovered, err := reopened.Reconcile(ctx, job)
	if err != nil || recovered.Recovery == nil || !recovered.Recovery.Absent || recovered.Recovery.ContainerID != container || recovered.State != operations.Interrupted {
		t.Fatal("exact container reconciliation failed", recovered, err)
	}
	raw, err := exec.CommandContext(ctx, "docker", "ps", "-a", "--no-trunc", "--filter", "id="+container, "--format", "{{.ID}}").Output()
	if err != nil || strings.TrimSpace(string(raw)) != "" {
		t.Fatal("reconciled container still present", string(raw), err)
	}
	if _, err := reopened.Run(ctx, info.InputSHA256, "postgres-active-loss-0003"); !errors.Is(err, operations.ErrQuarantined) {
		t.Fatal("reconciliation cleared quarantine", err)
	}
	t.Log("observed running container, terminated database session, preserved interrupted history and exact absence receipt")
}

func testPostgresMigration(t *testing.T, ctx context.Context, secure *pgx.ConnConfig, scope string, cfg operations.OperatorConfig, deployment string, resume bool) {
	t.Helper()
	source := cfg
	source.Store = filepath.Join(t.TempDir(), "source")
	stage := filepath.Join(t.TempDir(), "stage")
	dest := source
	dest.Store = stage + ".postgres"
	factory := func(ctx context.Context, _ string, create bool) (persistence.Session, error) {
		return ConnectRestricted(ctx, secure, scope, create)
	}
	seed := func(ctx context.Context, _ string, g persistence.Generation) error {
		return SeedRestrictedMigration(ctx, secure, scope, g)
	}
	info, err := operations.InitOperator(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := operations.OpenOperator(source)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	const key = "postgres-migration-fixture-0001"
	first, err := owner.Run(ctx, info.InputSHA256, key)
	if err != nil || first.Replay || first.Job.State != operations.Succeeded {
		t.Fatal(first, err)
	}
	result, err := owner.Result(ctx, first.Job.ID)
	if err != nil || result.Receipt == nil {
		t.Fatal(result, err)
	}
	history, err := owner.List()
	if err != nil {
		t.Fatal(err)
	}
	if err := operations.MigrateExperimentalPostgres(ctx, source, dest, stage, deployment, seed, factory); err == nil {
		t.Fatal("active source migrated")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	// The seed seam observes that no manager lock is visible even after
	// remote historical generation publication.
	observedInert := false
	inertSeed := func(ctx context.Context, dir string, g persistence.Generation) error {
		if err := seed(ctx, dir, g); err != nil {
			return err
		}
		if other, err := operations.OpenExperimentalPostgresProvider(ctx, dest, deployment, factory); err == nil {
			other.Close()
			return errors.New("destination active before retirement")
		}
		observedInert = true
		return nil
	}
	if resume {
		calls := 0
		failSecond := func(ctx context.Context, dir string, create bool) (persistence.Session, error) {
			calls++
			if calls == 2 {
				return nil, errors.New("post-retirement verification fault")
			}
			return factory(ctx, dir, create)
		}
		if err := operations.MigrateExperimentalPostgres(ctx, source, dest, stage, deployment, inertSeed, failSecond); !errors.Is(err, operations.ErrQuarantined) || calls != 2 || !observedInert {
			t.Fatal("retirement boundary not reached", calls, err)
		}
		if err := operations.ResumeExperimentalPostgresActivation(ctx, source, dest, stage, deployment, factory); err != nil {
			t.Fatal(err)
		}
	} else if err := operations.MigrateExperimentalPostgres(ctx, source, dest, stage, deployment, inertSeed, factory); err != nil || !observedInert {
		t.Fatal("cutover failed", err)
	}
	if err := operations.ResumeExperimentalPostgresActivation(ctx, source, dest, stage, deployment, factory); err == nil {
		t.Fatal("already published lock resumed")
	}
	if other, err := operations.OpenOperator(source); err == nil {
		other.Close()
		t.Fatal("retired source reopened")
	}
	if other, err := operations.OpenOperator(dest); err == nil {
		other.Close()
		t.Fatal("wrong provider opened")
	}
	migrated, err := operations.OpenExperimentalPostgresProvider(ctx, dest, deployment, factory)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	after, err := migrated.List()
	if err != nil {
		t.Fatal(err)
	}
	beforeJSON, _ := json.Marshal(history)
	afterJSON, _ := json.Marshal(after)
	if !bytes.Equal(beforeJSON, afterJSON) {
		t.Fatal("history changed")
	}
	replay, err := migrated.Run(ctx, info.InputSHA256, key)
	if err != nil || !replay.Replay || replay.Job.ID != first.Job.ID {
		t.Fatal(replay, err)
	}
	again, err := migrated.Result(ctx, first.Job.ID)
	if err != nil || again.ReceiptSHA256 != result.ReceiptSHA256 || !bytes.Equal(again.Document, result.Document) {
		t.Fatal("receipt changed", err)
	}
	next, err := migrated.Run(ctx, info.InputSHA256, "postgres-migration-fixture-0002")
	if err != nil || next.Replay || next.Job.State != operations.Succeeded {
		t.Fatal(next, err)
	}
	if err := operations.MigrateExperimentalPostgres(ctx, source, dest, stage, deployment, seed, factory); err == nil {
		t.Fatal("second cutover accepted")
	}
	t.Log("native PostgreSQL cutover preserved exact history and receipts; source retired; fresh destination work passed")
}
