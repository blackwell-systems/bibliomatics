package operations

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// artifactStorageIO is private to the exclusive durable owner. It handles
// physical inventory, bounded bytes and publication, not job authority,
// canonical encoding, accounting, orphan policy or success transitions.
type artifactStorageIO interface {
	inventory() ([]artifactLocation, error)
	size(artifactLocation) (int64, error)
	discard(artifactLocation) error
	requireAbsent(id string) error
	read(id string) ([]byte, error)
	commit(id string, raw []byte, hook func(string) error) error
}

type artifactLocation struct {
	id      string
	staging bool
}

type filesystemArtifactStorage struct {
	dir string
}

var _ artifactStorageIO = filesystemArtifactStorage{}

func resultFilename(id string) string { return "result-" + id + ".json" }

func readPrivateBounded(path string, limit int64) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil || !privateFile(st) || st.Size() > limit {
		return nil, ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) > limit || int64(len(raw)) != st.Size() {
		return nil, ErrInvalid
	}
	return raw, nil
}

func (f filesystemArtifactStorage) path(entry artifactLocation) (string, error) {
	if !jobIDPattern.MatchString(entry.id) {
		return "", ErrInvalid
	}
	if entry.staging {
		return filepath.Join(f.dir, "result-"+entry.id+".next"), nil
	}
	return filepath.Join(f.dir, resultFilename(entry.id)), nil
}

func (f filesystemArtifactStorage) inventory() ([]artifactLocation, error) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return nil, err
	}
	var locations []artifactLocation
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "result-") {
			continue
		}
		id := strings.TrimPrefix(name, "result-")
		next := strings.HasSuffix(id, ".next")
		if next {
			id = strings.TrimSuffix(id, ".next")
		} else {
			id = strings.TrimSuffix(id, ".json")
			if name != resultFilename(id) {
				return nil, ErrQuarantined
			}
		}
		if !jobIDPattern.MatchString(id) {
			return nil, ErrQuarantined
		}
		locations = append(locations, artifactLocation{id: id, staging: next})
	}
	return locations, nil
}

func (f filesystemArtifactStorage) size(entry artifactLocation) (int64, error) {
	path, err := f.path(entry)
	if err != nil {
		return 0, err
	}
	st, err := os.Lstat(path)
	if err != nil || !privateFile(st) || st.Size() > maxResultBytes {
		return 0, ErrQuarantined
	}
	return st.Size(), nil
}

func (f filesystemArtifactStorage) discard(entry artifactLocation) error {
	if !entry.staging {
		return ErrInvalid
	}
	path, err := f.path(entry)
	if err != nil {
		return err
	}
	if _, err := f.size(entry); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return syncDirectory(f.dir)
}

func (f filesystemArtifactStorage) requireAbsent(id string) error {
	final, err := f.path(artifactLocation{id: id})
	if err != nil {
		return err
	}
	if _, err := os.Lstat(final); !os.IsNotExist(err) {
		return ErrQuarantined
	}
	return nil
}

func (f filesystemArtifactStorage) read(id string) ([]byte, error) {
	path, err := f.path(artifactLocation{id: id})
	if err != nil {
		return nil, err
	}
	return readPrivateBounded(path, maxResultBytes)
}

func (f filesystemArtifactStorage) commit(id string, raw []byte, hook func(string) error) error {
	if len(raw) == 0 || len(raw) > maxResultBytes {
		return ErrInvalid
	}
	if err := f.requireAbsent(id); err != nil {
		return err
	}
	final, err := f.path(artifactLocation{id: id})
	if err != nil {
		return err
	}
	next, err := f.path(artifactLocation{id: id, staging: true})
	if err != nil {
		return err
	}
	file, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, err := file.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if hook != nil {
		if err := hook("artifact-before-rename"); err != nil {
			return err
		}
	}
	if err := os.Rename(next, final); err != nil {
		return err
	}
	if err := syncDirectory(f.dir); err != nil {
		return err
	}
	if hook != nil {
		if err := hook("artifact-after-sync"); err != nil {
			return err
		}
	}
	return nil
}
