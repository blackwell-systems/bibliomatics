package operations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

const migrationPendingOwner = "owner.pending"

// PostgresMigrationSeeder is a trusted create-only, restricted connection
// seam. It cannot seed an existing scope or grant runtime authority.
type PostgresMigrationSeeder func(context.Context, string, persistence.Generation) error

// AWSMigrationSeeder has the same create-only historical import contract.
// It is restricted to the local-result profile and a fresh provisioned scope.
type AWSMigrationSeeder = PostgresMigrationSeeder

// MigrateExperimentalPostgres supports a fresh PostgreSQL scope and a
// new local Docker owner only. Never relocate, retry or remove the pending
// lock after an uncertain result. No source rollback or auto activation.
func MigrateExperimentalPostgres(ctx context.Context, source, destination OperatorConfig, stage, deployment string, seed PostgresMigrationSeeder, factory LocalStateProviderFactory) error {
	return migrateExperimentalRemote(ctx, source, destination, stage, deployment, postgresProviderDirectory, ".postgres", seed, factory)
}

// MigrateExperimentalAWS supports only the local-result AWS profile.
// It does not migrate artifacts into S3 or provision cloud resources.
func MigrateExperimentalAWS(ctx context.Context, source, destination OperatorConfig, stage, deployment string, seed AWSMigrationSeeder, factory LocalStateProviderFactory) error {
	return migrateExperimentalRemote(ctx, source, destination, stage, deployment, awsProviderDirectory, ".aws", seed, factory)
}

func migrateExperimentalRemote(ctx context.Context, source, destination OperatorConfig, stage, deployment, namespace, suffix string, seed PostgresMigrationSeeder, factory LocalStateProviderFactory) error {
	if seed == nil || factory == nil || !postgresDeploymentValid(deployment) || destination.Store != stage+suffix ||
		source.Store == destination.Store || source.Store == stage ||
		(source.Backend != "" && source.Backend != "docker") || (destination.Backend != "" && destination.Backend != "docker") {
		return ErrInvalid
	}
	from, err := bindOperator(source)
	if err != nil {
		return err
	}
	to, err := bindOperator(destination)
	if err != nil {
		return err
	}
	if configIdentity(from.config) != configIdentity(to.config) {
		return ErrConflict
	}
	s, err := lockStore(from.dir, from.config, false)
	if err != nil {
		return err
	}
	defer s.Close()
	raw, err := s.stateIO.load()
	if err != nil {
		return err
	}
	stored, err := decodeState(raw)
	if err != nil {
		return err
	}
	l, err := restoreLedger(s.cfg, stored)
	if err != nil {
		return err
	}
	s.ledger, s.revision = l, stored.Revision
	s.generation, err = identifyGeneration(raw)
	if err != nil {
		return err
	}
	in, err := s.exportQuiescent()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := stageMigrationExport(s.cfg, stage, in); err != nil {
		return err
	}
	if _, err := retirementBytes(from.dir, stage, in); err != nil {
		return err
	}
	if err := os.Mkdir(to.dir, 0700); err != nil {
		return err
	}
	fail := func(err error) error { return errors.Join(ErrQuarantined, err) }
	if err := syncDirectory(filepath.Dir(to.dir)); err != nil {
		return fail(err)
	}
	// The actual future owner inode is established under a nonexecuting
	// name. Its identity survives the create-only publication below.
	pending := filepath.Join(to.dir, migrationPendingOwner)
	lock, err := acquireStoreLock(pending, true)
	if err != nil {
		return fail(err)
	}
	defer lock.Close()
	bound, err := bindPostgresLocalOwnerAt(to.dir, lock, deployment, migrationPendingOwner)
	if err != nil {
		return fail(err)
	}
	switch namespace {
	case postgresProviderDirectory:
		to.config.PostgresBinding = bound
	case awsProviderDirectory:
		to.config.AWSBinding = bound
	default:
		return fail(ErrInvalid)
	}
	stored.ConfigSHA256 = configIdentity(to.config)
	if _, err := restoreLedger(to.config, stored); err != nil {
		return fail(err)
	}
	converted, err := encodeState(stored)
	if err != nil {
		return fail(err)
	}
	g, err := providerGeneration(converted)
	if err != nil {
		return fail(err)
	}
	dir := filepath.Join(to.dir, namespace)
	if err := os.Mkdir(dir, 0700); err != nil {
		return fail(err)
	}
	if err := writePostgresOwnerMarker(dir, bound); err != nil {
		return fail(err)
	}
	for id, result := range in.results {
		if err := writeMigrationFile(filepath.Join(to.dir, resultFilename(id)), result); err != nil {
			return fail(err)
		}
	}
	if err := errors.Join(lock.Sync(), syncDirectory(to.dir), syncDirectory(filepath.Dir(to.dir))); err != nil {
		return fail(err)
	}
	if err := seed(ctx, dir, g); err != nil {
		return fail(err)
	}
	if err := verifyInertRemoteDestination(ctx, to, deployment, namespace, lock, g, in, factory); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := s.retireMigrationSource(stage); err != nil {
		return fail(err)
	}
	if err := verifyRetirementLocked(from.dir, stage, in); err != nil {
		return fail(err)
	}
	if err := verifyInertRemoteDestination(ctx, to, deployment, namespace, lock, g, in, factory); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	marker, err := json.Marshal(struct {
		Version     int
		Destination string
		Config      string
		Digest      string
	}{1, to.dir, g.Identity.Config, g.Identity.Digest})
	if err != nil {
		return fail(err)
	}
	if err := writeMigrationFile(filepath.Join(from.dir, "migration.activation"), marker); err != nil {
		return fail(err)
	}
	if err := syncDirectory(from.dir); err != nil {
		return fail(err)
	}
	// No replacement of a destination lock is possible. While both names
	// exist, privateFile rejects Nlink=2; after unlink the same inode is
	// still held exclusively. Every boundary occurs after source retirement.
	if err := os.Link(pending, filepath.Join(to.dir, "owner.lock")); err != nil {
		return fail(err)
	}
	if err := syncDirectory(to.dir); err != nil {
		return fail(err)
	}
	if err := os.Remove(pending); err != nil {
		return fail(err)
	}
	if err := errors.Join(lock.Sync(), syncDirectory(to.dir), syncDirectory(filepath.Dir(to.dir))); err != nil {
		return fail(err)
	}
	activeBinding, err := bindPostgresLocalOwner(to.dir, lock, deployment)
	if err != nil || activeBinding != bound {
		return fail(err)
	}
	if err := lock.Close(); err != nil {
		return fail(err)
	}
	return nil
}

func verifyInertRemoteDestination(ctx context.Context, to operatorBinding, deployment, namespace string, lock *os.File, want persistence.Generation, in migrationExport, factory LocalStateProviderFactory) error {
	bound, err := bindPostgresLocalOwnerAt(to.dir, lock, deployment, migrationPendingOwner)
	if err != nil || (namespace == postgresProviderDirectory && bound != to.config.PostgresBinding) ||
		(namespace == awsProviderDirectory && bound != to.config.AWSBinding) {
		return ErrDenied
	}
	dir := filepath.Join(to.dir, postgresProviderDirectory)
	st, err := os.Lstat(dir)
	if err != nil || !privateDirectory(st) {
		return ErrDenied
	}
	marker, err := readPrivateBounded(filepath.Join(dir, postgresOwnerMarker), 65)
	if err != nil || string(marker) != bound+"\n" {
		return ErrDenied
	}
	providerEntries, err := os.ReadDir(dir)
	if err != nil || len(providerEntries) != 1 || providerEntries[0].Name() != postgresOwnerMarker {
		return ErrInvalid
	}
	entries, err := os.ReadDir(to.dir)
	if err != nil || len(entries) != len(in.results)+2 {
		return ErrInvalid
	}
	expected := map[string]bool{namespace: true, migrationPendingOwner: true}
	for id, raw := range in.results {
		name := resultFilename(id)
		expected[name] = true
		got, err := readPrivateBounded(filepath.Join(to.dir, name), maxResultBytes)
		if err != nil || !bytes.Equal(got, raw) {
			return ErrInvalid
		}
	}
	for _, entry := range entries {
		if !expected[entry.Name()] {
			return ErrInvalid
		}
	}
	session, err := factory(ctx, dir, false)
	if err != nil {
		return err
	}
	if session == nil {
		return ErrInvalid
	}
	got, err := session.Load(ctx)
	closeErr := session.Close()
	if err != nil || closeErr != nil || got.Identity != want.Identity || !bytes.Equal(got.Bytes, want.Bytes) {
		return errors.Join(ErrInvalid, err, closeErr)
	}
	return nil
}
