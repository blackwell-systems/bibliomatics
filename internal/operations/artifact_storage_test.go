//go:build linux

package operations

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runArtifactPublicationConformance(t *testing.T, f artifactStorageIO) {
	t.Helper()
	id := strings.Repeat("a", 32)
	raw := []byte("immutable result bytes")
	var stages []string
	if err := f.commit(id, raw, func(stage string) error {
		stages = append(stages, stage)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(stages, ",") != "artifact-before-rename,artifact-after-sync" {
		t.Fatal("unexpected publication stages", stages)
	}
	entries, err := f.inventory()
	if err != nil || len(entries) != 1 || entries[0] != (artifactLocation{id: id}) {
		t.Fatal(entries, err)
	}
	size, err := f.size(entries[0])
	if err != nil || size != int64(len(raw)) {
		t.Fatal(size, err)
	}
	for _, candidate := range [][]byte{raw, []byte("different result")} {
		if err := f.commit(id, candidate, nil); !errors.Is(err, ErrQuarantined) {
			t.Fatal("existing artifact accepted", err)
		}
	}
	if err := f.discard(entries[0]); !errors.Is(err, ErrInvalid) {
		t.Fatal("final artifact deletion allowed", err)
	}
	got, err := f.read(id)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("committed bytes changed", err)
	}
	if _, err := f.read("../state"); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid result identity accepted", err)
	}
}

func TestFilesystemArtifactStorageStagingRecovery(t *testing.T) {
	f := filesystemArtifactStorage{dir: t.TempDir()}
	id := strings.Repeat("b", 32)
	failure := errors.New("injected failure")
	err := f.commit(id, []byte("candidate"), func(stage string) error {
		if stage == "artifact-before-rename" {
			return failure
		}
		return nil
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	entries, err := f.inventory()
	if err != nil || len(entries) != 1 || entries[0] != (artifactLocation{id: id, staging: true}) {
		t.Fatal(entries, err)
	}
	if _, err := f.read(id); err == nil {
		t.Fatal("staging exposed as final result")
	}
	if err := f.discard(entries[0]); err != nil {
		t.Fatal(err)
	}
	if entries, err := f.inventory(); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "result-invalid.json"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inventory(); !errors.Is(err, ErrQuarantined) {
		t.Fatal("malformed artifact inventory accepted", err)
	}
}

func TestFilesystemArtifactStorageBoundary(t *testing.T) {
	f := filesystemArtifactStorage{dir: t.TempDir()}
	runArtifactPublicationConformance(t, f)
	id := strings.Repeat("a", 32)
	path := filepath.Join(f.dir, resultFilename(id))
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.commit(id, []byte("immutable result bytes"), nil); !errors.Is(err, ErrQuarantined) {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("committed inode changed", err)
	}
}
