package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const migrationRetirementMarker = "migration.retirement"
const migrationRetiredState = "state.retired"

// The marker records one exact inert stage. It is not an activation token,
// signature, or portable authorization; local custody is a prerequisite.
type retirementRecord struct {
	SchemaVersion  int    `json:"schema_version"`
	Source         string `json:"source"`
	Stage          string `json:"stage"`
	ManifestSHA256 string `json:"manifest_sha256"`
	StateSHA256    string `json:"state_sha256"`
}

func retirementBytes(source, stage string, in migrationExport) ([]byte, error) {
	if source == stage || !filepath.IsAbs(source) || !filepath.IsAbs(stage) ||
		filepath.Clean(source) != source || filepath.Clean(stage) != stage ||
		len(source) > 4096 || len(stage) > 4096 {
		return nil, ErrInvalid
	}
	for _, p := range []string{source, stage} {
		actual, err := filepath.EvalSymlinks(p)
		if err != nil || actual != p {
			return nil, ErrInvalid
		}
	}
	// Neither directory may contain the other.
	if filepath.Dir(stage) == source || filepath.Dir(source) == stage {
		return nil, ErrInvalid
	}
	for _, pair := range [][2]string{{source, stage}, {stage, source}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err != nil || rel == "." || (rel != ".." && !filepath.IsAbs(rel) && len(rel) > 0 && !startsParent(rel)) {
			return nil, ErrInvalid
		}
	}
	return json.Marshal(retirementRecord{1, source, stage, bytesDigest(in.manifest), bytesDigest(in.state)})
}

func startsParent(rel string) bool {
	return len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator)
}

// Retire only a quiescent filesystem store under its existing exclusive
// owner. Compare against the exact independently validated stage before
// touching source authority. After the first marker write every failure
// poisons this owner; no automatic repair or reinitialization.
func (s *durableStore) retireMigrationSource(stage string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	in, err := readMigrationStage(s.cfg, stage)
	if err != nil {
		return err
	}
	current, err := s.exportQuiescentLocked()
	if err != nil {
		return err
	}
	if !bytes.Equal(current.manifest, in.manifest) || !bytes.Equal(current.state, in.state) {
		return ErrConflict
	}
	raw, err := retirementBytes(s.dir, stage, in)
	if err != nil {
		return err
	}
	archived := filepath.Join(s.dir, migrationRetiredState)
	if _, err := os.Lstat(archived); !os.IsNotExist(err) {
		return ErrDenied
	}
	s.poisoned = true
	fail := func(err error) error { return errors.Join(ErrQuarantined, err) }
	if err := writeMigrationFile(filepath.Join(s.dir, migrationRetirementMarker), raw); err != nil {
		return fail(err)
	}
	if err := syncDirectory(s.dir); err != nil {
		return fail(err)
	}
	if s.testHook != nil {
		if err := s.testHook("retirement-before-rename"); err != nil {
			return fail(err)
		}
	}
	// Preserve the exact generation in an inert archive. Existing binaries
	// also refuse a source with no state.json; owner.lock is never unlinked.
	if err := os.Rename(filepath.Join(s.dir, "state.json"), archived); err != nil {
		return fail(err)
	}
	if s.testHook != nil {
		if err := s.testHook("retirement-after-rename"); err != nil {
			return fail(err)
		}
	}
	if err := syncDirectory(s.dir); err != nil {
		return fail(err)
	}
	return verifyRetirementLocked(s.dir, stage, in)
}

// Caller must hold the original stable source lock. Revalidate all bytes
// and confirm the active name is absent; a marker alone is insufficient.
func verifyRetirementLocked(source, stage string, in migrationExport) error {
	want, err := retirementBytes(source, stage, in)
	if err != nil {
		return err
	}
	got, err := readPrivateBounded(filepath.Join(source, migrationRetirementMarker), 16<<10)
	if err != nil || !bytes.Equal(got, want) {
		return ErrQuarantined
	}
	for _, name := range []string{"state.json", "state.next"} {
		if _, err := os.Lstat(filepath.Join(source, name)); !os.IsNotExist(err) {
			return ErrQuarantined
		}
	}
	state, err := readStateBytes(filepath.Join(source, migrationRetiredState))
	if err != nil || !bytes.Equal(state, in.state) {
		return ErrQuarantined
	}
	for id, raw := range in.results {
		got, err := readPrivateBounded(filepath.Join(source, resultFilename(id)), maxResultBytes)
		if err != nil || !bytes.Equal(got, raw) {
			return ErrQuarantined
		}
	}
	return syncDirectory(source)
}
