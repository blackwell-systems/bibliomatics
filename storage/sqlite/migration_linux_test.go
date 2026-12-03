//go:build linux && cgo

package sqlite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestSQLiteOfflineMigration(t *testing.T) { testSQLiteMigration(t, false) }

func TestSQLiteRetiredActivationResume(t *testing.T) { testSQLiteMigration(t, true) }

func testSQLiteMigration(t *testing.T, resume bool) {
	t.Helper()
	mount := os.Getenv("BIBLIOMATICS_SQLITE_MANAGER_MOUNT")
	image := os.Getenv("BIBLIOMATICS_SQLITE_PARSER_IMAGE")
	if mount == "" || image == "" {
		t.Skip("requires disposable dedicated ext4 and reviewed Docker image")
	}
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Migration fixture\n\n== Verification\n\nVerified parser.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := operations.OperatorConfig{Root: root, Store: filepath.Join(t.TempDir(), "source"), ImageID: image,
		Entry: "book.adoc", Inputs: []string{"book.adoc"}, AllowParse: true}
	stage := filepath.Join(mount, t.Name()+"-stage")
	dest := source
	dest.Store = stage + ".sqlite"
	info, err := operations.InitOperator(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := operations.OpenOperator(source)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	const key = "sqlite-migration-fixture-0001"
	first, err := owner.Run(ctx, info.InputSHA256, key)
	if err != nil || first.Replay || first.Job.State != operations.Succeeded {
		t.Fatal(first, err)
	}
	result, err := owner.Result(ctx, first.Job.ID)
	if err != nil || result.Receipt == nil {
		t.Fatal("missing receipt", err)
	}
	history, err := owner.List()
	if err != nil {
		t.Fatal(err)
	}
	if err := operations.MigrateExperimentalSQLite(ctx, source, dest, stage, SeedMigration, LocalFactory); err == nil {
		t.Fatal("migration accepted active owner")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if resume {
		calls := 0
		failSecond := func(ctx context.Context, dir string, create bool) (persistence.Session, error) {
			calls++
			if calls == 2 {
				return nil, errors.New("fixture failure after source retirement")
			}
			return LocalFactory(ctx, dir, create)
		}
		if err := operations.MigrateExperimentalSQLite(ctx, source, dest, stage, SeedMigration, failSecond); !errors.Is(err, operations.ErrQuarantined) || calls != 2 {
			t.Fatal("retirement boundary was not reached", calls, err)
		}
		if s, err := operations.OpenExperimentalBoundedLocalProvider(ctx, dest, LocalFactory); err == nil {
			s.Close()
			t.Fatal("inert destination opened before resume")
		}
		if s, err := operations.OpenOperator(source); err == nil {
			s.Close()
			t.Fatal("retired source opened before resume")
		}
		if err := operations.ResumeExperimentalSQLiteActivation(ctx, source, dest, stage, LocalFactory); err != nil {
			t.Fatal(err)
		}
	} else if err := operations.MigrateExperimentalSQLite(ctx, source, dest, stage, SeedMigration, LocalFactory); err != nil {
		t.Fatal(err)
	}
	if err := operations.ResumeExperimentalSQLiteActivation(ctx, source, dest, stage, LocalFactory); err == nil {
		t.Fatal("existing destination lock accepted for activation")
	}
	if s, err := operations.OpenOperator(source); err == nil {
		s.Close()
		t.Fatal("retired source opened")
	}
	if _, err := operations.InitOperator(ctx, source); err == nil {
		t.Fatal("retired source reinitialized")
	}
	if s, err := operations.OpenOperator(dest); err == nil {
		s.Close()
		t.Fatal("wrong provider opened destination")
	}
	if err := operations.MigrateExperimentalSQLite(ctx, source, dest, stage, SeedMigration, LocalFactory); err == nil {
		t.Fatal("second activation accepted")
	}
	migrated, err := operations.OpenExperimentalBoundedLocalProvider(ctx, dest, LocalFactory)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	after, err := migrated.List()
	if err != nil {
		t.Fatal(err)
	}
	oldJSON, _ := json.Marshal(history)
	newJSON, _ := json.Marshal(after)
	if !bytes.Equal(oldJSON, newJSON) {
		t.Fatal("durable history changed")
	}
	replay, err := migrated.Run(ctx, info.InputSHA256, key)
	if err != nil || !replay.Replay || replay.Job.ID != first.Job.ID {
		t.Fatal("migration lost idempotency", replay, err)
	}
	again, err := migrated.Result(ctx, first.Job.ID)
	if err != nil || again.ReceiptSHA256 != result.ReceiptSHA256 || !bytes.Equal(again.Document, result.Document) {
		t.Fatal("migration changed result or receipt", err)
	}
	second, err := migrated.Run(ctx, info.InputSHA256, "sqlite-migration-fixture-0002")
	if err != nil || second.Replay || second.Job.State != operations.Succeeded {
		t.Fatal("fresh execution after cutover failed", second, err)
	}
	t.Log("preserved exact job history, replay and receipt; source retired; destination admitted new work")
}
