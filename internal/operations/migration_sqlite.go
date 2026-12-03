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

// SQLiteMigrationSeeder is a trusted compiled-in import seam, never exposed
// through a request, plugin loader or transport. Only a new provider may
// accept a historical revision; normal CompareAndCommit still starts at one.
type SQLiteMigrationSeeder func(context.Context, string, persistence.Generation) error

// MigrateExperimentalSQLite performs a one-way, offline cutover from a
// quiescent default Docker filesystem store into a newly created bounded
// SQLite Docker store. The destination must be stage+".sqlite". Never
// delete, recreate or relocate these directories to retry an uncertain
// migration. No automatic recovery is provided.
func MigrateExperimentalSQLite(ctx context.Context, source, destination OperatorConfig, stage string, seed SQLiteMigrationSeeder, factory LocalStateProviderFactory) error {
	if seed == nil || factory == nil || destination.Store != stage+".sqlite" ||
		source.Store == destination.Store || source.Store == stage ||
		(source.Backend != "" && source.Backend != "docker") ||
		(destination.Backend != "" && destination.Backend != "docker") {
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
	if err := bindBoundedLocalProvider(&to, destination, true); err != nil {
		return err
	}
	// Opening a normal manager may interrupt abandoned attempts. Acquire
	// the source lock and read state directly, without recovery mutation.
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
	// Reserve sufficient observed headroom for both the inert copy and
	// destination; no physical reservation is promised.
	need := sqliteStateHeadroom + uint64(2*len(in.state)+len(in.manifest))
	for _, result := range in.results {
		need += uint64(2 * len(result))
	}
	if err := verifyStorageDemand(to.dir, to.config.Storage, need, uint64(2*len(in.results))+64); err != nil {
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
	// The source and destination registrations are identical; only the
	// bounded storage profile changes. Historical job/receipt fields and
	// revision remain byte-identical, not replayed into a new history.
	stored.ConfigSHA256 = configIdentity(to.config)
	if _, err := restoreLedger(to.config, stored); err != nil {
		return err
	}
	converted, err := encodeState(stored)
	if err != nil {
		return err
	}
	g, err := providerGeneration(converted)
	if err != nil {
		return err
	}
	if err := os.Mkdir(to.dir, 0700); err != nil {
		return err
	}
	if err := syncDirectory(filepath.Dir(to.dir)); err != nil {
		return err
	}
	// Until owner.lock is created, neither old nor current manager
	// openers can use this destination. All files are create-only.
	for id, result := range in.results {
		if err := writeMigrationFile(filepath.Join(to.dir, resultFilename(id)), result); err != nil {
			return err
		}
	}
	if err := seed(ctx, filepath.Join(to.dir, localProviderDirectory), g); err != nil {
		return err
	}
	if err := syncDirectory(to.dir); err != nil {
		return err
	}
	if err := verifyInertSQLiteDestination(ctx, to, g, in, factory); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.retireMigrationSource(stage); err != nil {
		return err
	}
	// After retirement, every failure leaves both or one store inert;
	// it must never restore or recreate the source automatically.
	fail := func(err error) error { return errors.Join(ErrQuarantined, err) }
	if err := verifyRetirementLocked(from.dir, stage, in); err != nil {
		return fail(err)
	}
	if err := verifyInertSQLiteDestination(ctx, to, g, in, factory); err != nil {
		return fail(err)
	}
	return activateRetiredSQLite(from.dir, to, g)
}

func verifyInertSQLiteDestination(ctx context.Context, to operatorBinding, want persistence.Generation, in migrationExport, factory LocalStateProviderFactory) error {
	if err := verifyStorageDemand(to.dir, to.config.Storage, sqliteStateHeadroom, sqliteStateInodes); err != nil {
		return err
	}
	entries, err := os.ReadDir(to.dir)
	if err != nil || len(entries) != len(in.results)+1 {
		return ErrInvalid
	}
	for _, e := range entries {
		if e.Name() == localProviderDirectory && e.IsDir() {
			continue
		}
		found := false
		for id, raw := range in.results {
			if e.Name() == resultFilename(id) {
				got, err := readPrivateBounded(filepath.Join(to.dir, e.Name()), maxResultBytes)
				if err != nil || !bytes.Equal(raw, got) {
					return ErrInvalid
				}
				found = true
				break
			}
		}
		if !found {
			return ErrInvalid
		}
	}
	session, err := factory(ctx, filepath.Join(to.dir, localProviderDirectory), false)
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

// ResumeExperimentalSQLiteActivation is deliberately narrower than retrying
// a cutover. It accepts only an already durably retired source and an exact
// inert destination. An existing destination lock is never removed or
// treated as an invitation to resume. No source restoration or reseeding.
func ResumeExperimentalSQLiteActivation(ctx context.Context, source, destination OperatorConfig, stage string, factory LocalStateProviderFactory) error {
	if factory == nil || destination.Store != stage+".sqlite" || source.Store == destination.Store || source.Store == stage ||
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
	if err := bindBoundedLocalProvider(&to, destination, true); err != nil {
		return err
	}
	for _, dir := range []string{from.dir, to.dir, stage} {
		st, err := os.Lstat(dir)
		if err != nil || !privateDirectory(st) {
			return ErrDenied
		}
		actual, err := filepath.EvalSymlinks(dir)
		if err != nil || actual != dir {
			return ErrDenied
		}
	}
	lock, err := acquireStoreLock(filepath.Join(from.dir, "owner.lock"), false)
	if err != nil {
		return err
	}
	defer lock.Close()
	fail := func(err error) error { return errors.Join(ErrQuarantined, err) }
	in, err := readMigrationStage(from.config, stage)
	if err != nil {
		return fail(err)
	}
	if err := verifyRetirementLocked(from.dir, stage, in); err != nil {
		return fail(err)
	}
	expected := map[string]bool{"owner.lock": true, migrationRetirementMarker: true, migrationRetiredState: true, "migration.activation": true}
	for id := range in.results {
		expected[resultFilename(id)] = true
	}
	entries, err := os.ReadDir(from.dir)
	if err != nil {
		return fail(err)
	}
	for _, entry := range entries {
		if !expected[entry.Name()] {
			return ErrQuarantined
		}
	}
	stored, err := decodeState(in.state)
	if err != nil {
		return fail(err)
	}
	stored.ConfigSHA256 = configIdentity(to.config)
	if _, err := restoreLedger(to.config, stored); err != nil {
		return fail(err)
	}
	raw, err := encodeState(stored)
	if err != nil {
		return fail(err)
	}
	g, err := providerGeneration(raw)
	if err != nil {
		return fail(err)
	}
	if err := verifyInertSQLiteDestination(ctx, to, g, in, factory); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	return activateRetiredSQLite(from.dir, to, g)
}

// Called only under the original source lock after exact retirement and
// inert destination verification. Existing intent must match byte for byte.
func activateRetiredSQLite(source string, to operatorBinding, g persistence.Generation) error {
	fail := func(err error) error { return errors.Join(ErrQuarantined, err) }
	marker, err := json.Marshal(struct {
		Version     int
		Destination string
		Config      string
		Digest      string
	}{1, to.dir, g.Identity.Config, g.Identity.Digest})
	if err != nil {
		return fail(err)
	}
	path := filepath.Join(source, "migration.activation")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		if err := writeMigrationFile(path, marker); err != nil {
			return fail(err)
		}
	} else if err != nil {
		return fail(err)
	} else {
		got, err := readPrivateBounded(path, 16<<10)
		if err != nil || !bytes.Equal(got, marker) {
			return ErrQuarantined
		}
	}
	if err := syncDirectory(source); err != nil {
		return fail(err)
	}
	lock, err := acquireStoreLock(filepath.Join(to.dir, "owner.lock"), true)
	if err != nil {
		return fail(err)
	}
	err = errors.Join(lock.Sync(), syncDirectory(to.dir), syncDirectory(filepath.Dir(to.dir)))
	if err = errors.Join(err, lock.Close()); err != nil {
		return fail(err)
	}
	return nil
}
