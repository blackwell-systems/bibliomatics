package operations

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// stageMigrationExport creates a new, inert destination. It deliberately
// never creates owner.lock or state.json, so even an older executable
// cannot open it as an operation store. No source state is modified.
// A partial stage is retained for review, never automatically activated.
func stageMigrationExport(cfg Config, dir string, in migrationExport) error {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return ErrInvalid
	}
	if err := validateMigrationExport(cfg, in); err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	actual, err := filepath.EvalSymlinks(parent)
	if err != nil || actual != parent {
		return ErrInvalid
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err := syncDirectory(parent); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	write := func(name string, raw []byte) error {
		return writeMigrationFile(filepath.Join(dir, name), raw)
	}
	// Write immutable payloads first. The manifest is the final stage
	// record, not an authority token. Never publish a partial manifest.
	if err := write("generation.export", in.state); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	var manifest migrationManifest
	if err := json.Unmarshal(in.manifest, &manifest); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	for _, result := range manifest.Results {
		if err := write("artifact-"+result.JobID+".export", in.results[result.JobID]); err != nil {
			return errors.Join(ErrQuarantined, err)
		}
	}
	if err := syncDirectory(dir); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	if err := write("manifest.export", in.manifest); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	if err := syncDirectory(dir); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	if _, err := readMigrationStage(cfg, dir); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}

func writeMigrationFile(path string, raw []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, err := f.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	return errors.Join(err, closeErr)
}

// readMigrationStage reads only bounded, private, exact expected files.
// Revalidation of canonical ledger/artifact relationships is mandatory.
func readMigrationStage(cfg Config, dir string) (migrationExport, error) {
	info, err := os.Lstat(dir)
	if err != nil || !privateDirectory(info) {
		return migrationExport{}, ErrInvalid
	}
	manifestBytes, err := readPrivateBounded(filepath.Join(dir, "manifest.export"), maxMigrationManifestBytes)
	if err != nil {
		return migrationExport{}, err
	}
	var m migrationManifest
	if json.Unmarshal(manifestBytes, &m) != nil || m.SchemaVersion != 1 || m.Results == nil || len(m.Results) > maxDurableJobs {
		return migrationExport{}, ErrInvalid
	}
	if m.StateBytes <= 0 || m.StateBytes > maxStateBytes {
		return migrationExport{}, ErrInvalid
	}
	expected := map[string]bool{"manifest.export": true, "generation.export": true}
	var total int64
	for _, r := range m.Results {
		if !jobIDPattern.MatchString(r.JobID) || r.Bytes <= 0 || r.Bytes > maxResultBytes {
			return migrationExport{}, ErrInvalid
		}
		name := "artifact-" + r.JobID + ".export"
		if expected[name] {
			return migrationExport{}, ErrInvalid
		}
		expected[name] = true
		total += int64(r.Bytes)
		if total > maxStoredResultBytes {
			return migrationExport{}, ErrCapacity
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(expected) {
		return migrationExport{}, ErrInvalid
	}
	for _, entry := range entries {
		if !expected[entry.Name()] {
			return migrationExport{}, ErrInvalid
		}
	}
	raw, err := readPrivateBounded(filepath.Join(dir, "generation.export"), int64(m.StateBytes))
	if err != nil {
		return migrationExport{}, err
	}
	out := migrationExport{manifest: manifestBytes, state: raw, results: map[string][]byte{}}
	for _, r := range m.Results {
		data, err := readPrivateBounded(filepath.Join(dir, "artifact-"+r.JobID+".export"), int64(r.Bytes))
		if err != nil {
			return migrationExport{}, err
		}
		out.results[r.JobID] = data
	}
	if err := validateMigrationExport(cfg, out); err != nil {
		return migrationExport{}, err
	}
	return out, nil
}
