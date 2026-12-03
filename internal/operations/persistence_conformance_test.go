//go:build linux

package operations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A well-formed but changed generation must not be overwritten by a
// stale live owner, even when the revision number is unchanged.
func TestConditionalGenerationPoisonsStaleOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jobs")
	cfg := config(Parse)
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	state := snapshotLedger(s.ledger, configIdentity(cfg), s.revision)
	state.Quarantined = true
	raw, err := encodeState(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	req := request("0123456789abcdef")
	if job, _, err := s.Admit(req, req.InputSHA256); !errors.Is(err, ErrQuarantined) || !errors.Is(err, ErrConflict) || job.ID != "" {
		t.Fatal("stale owner admitted work", job, err)
	}
	if !s.poisoned || s.revision != 1 {
		t.Fatal("stale owner changed in-memory authority")
	}
	if _, _, err := s.Admit(req, req.InputSHA256); !errors.Is(err, ErrQuarantined) {
		t.Fatal("poisoned owner continued", err)
	}
}

// Deliberately inconsistent adapter observations may not bypass core
// retained-byte accounting or make an unknown artifact look committed.
type inconsistentArtifactIO struct {
	artifactStorageIO
	entries []artifactLocation
	length  int64
}

func (f inconsistentArtifactIO) inventory() ([]artifactLocation, error) {
	return f.entries, nil
}

func (f inconsistentArtifactIO) size(artifactLocation) (int64, error) {
	return f.length, nil
}

func TestArtifactInventoryConformanceRejectsInconsistentObservations(t *testing.T) {
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("0123456789abcdef")
	job, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.begin(job.ID, req.InputSHA256); err != nil {
		t.Fatal(err)
	}
	doc := fixtureParserResult().Document
	if _, err := s.finishDocument(job.ID, req.InputSHA256, "book.adoc", []string{"book.adoc"}, fixtureParserResult()); err != nil {
		t.Fatal(err)
	}
	raw, err := encodeArtifact(job, doc)
	if err != nil {
		t.Fatal(err)
	}
	original := s.artifactIO
	entry := artifactLocation{id: job.ID}
	for _, fixture := range []inconsistentArtifactIO{
		{artifactStorageIO: original, entries: []artifactLocation{entry, entry}, length: int64(len(raw))},
		{artifactStorageIO: original, entries: []artifactLocation{entry}, length: -1},
		{artifactStorageIO: original, entries: []artifactLocation{entry}, length: int64(len(raw)) - 1},
		{artifactStorageIO: original, entries: []artifactLocation{}, length: 0},
	} {
		s.artifactIO = fixture
		if _, err := s.inspectArtifacts(false); !errors.Is(err, ErrQuarantined) {
			t.Fatal("inconsistent inventory accepted", err)
		}
	}
	s.artifactIO = original
	if _, err := s.inspectArtifacts(false); err != nil {
		t.Fatal("valid original inventory rejected", err)
	}
}
