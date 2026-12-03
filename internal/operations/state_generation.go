package operations

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// stateGenerationIO is a private filesystem I/O seam, not a transferable
// ownership or database transaction contract. The durableStore owns the
// exclusive lock, revision, canonical codec, transition and poison rules.
// No callers may perform these operations outside that owner.
type stateGenerationIO interface {
	load() ([]byte, error)
	discardCandidate() error
	compareAndCommit(expected generationIdentity, raw []byte, hook func(string) error) (commitOutcome, error)
	sync() error
}

type filesystemStateGeneration struct {
	dir string
}

var _ stateGenerationIO = filesystemStateGeneration{}

func (f filesystemStateGeneration) load() ([]byte, error) {
	return readStateBytes(filepath.Join(f.dir, "state.json"))
}

func readStateBytes(name string) ([]byte, error) {
	st, err := os.Lstat(name)
	if err != nil || !privateFile(st) || st.Size() > maxStateBytes {
		return nil, ErrInvalid
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxStateBytes+1))
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// Keep exact state-file observation available for process-death fixtures.
func readStateFile(name string) (storedState, error) {
	raw, err := readStateBytes(name)
	if err != nil {
		return storedState{}, err
	}
	return decodeState(raw)
}

func (f filesystemStateGeneration) discardCandidate() error {
	next := filepath.Join(f.dir, "state.next")
	if st, err := os.Lstat(next); err == nil {
		if !privateFile(st) {
			return ErrQuarantined
		}
		if err := os.Remove(next); err != nil {
			return errors.Join(ErrQuarantined, err)
		}
		if err := f.sync(); err != nil {
			return errors.Join(ErrQuarantined, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (f filesystemStateGeneration) sync() error {
	return syncDirectory(f.dir)
}

func (f filesystemStateGeneration) commit(raw []byte, hook func(string) error) error {
	next := filepath.Join(f.dir, "state.next")
	file, err := os.OpenFile(next, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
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
		if err := hook("before-rename"); err != nil {
			return err
		}
	}
	if err := os.Rename(next, filepath.Join(f.dir, "state.json")); err != nil {
		return err
	}
	if hook != nil {
		if err := hook("after-rename"); err != nil {
			return err
		}
	}
	if err := f.sync(); err != nil {
		return err
	}
	if hook != nil {
		if err := hook("after-directory-sync"); err != nil {
			return err
		}
	}
	return nil
}

// compareAndCommit is serialized by the durable owner's mutex and exclusive
// filesystem lock. The check and publication are not a general filesystem
// CAS against non-cooperating writers. No new owner can be elected here.
func (f filesystemStateGeneration) compareAndCommit(expected generationIdentity, raw []byte, hook func(string) error) (commitOutcome, error) {
	next, err := identifyGeneration(raw)
	if err != nil {
		return commitRefused, err
	}
	if err := validateGenerationSuccessor(expected, next); err != nil {
		return commitRefused, err
	}
	observed := generationIdentity{}
	if _, err := os.Lstat(filepath.Join(f.dir, "state.json")); err == nil {
		current, err := f.load()
		if err != nil {
			return commitRefused, err
		}
		observed, err = identifyGeneration(current)
		if err != nil {
			return commitRefused, err
		}
	} else if !os.IsNotExist(err) {
		return commitRefused, err
	}
	if observed != expected {
		return commitRefused, ErrConflict
	}
	if err := f.commit(raw, hook); err != nil {
		// Even a failed staging write is conservatively uncertain under
		// the existing filesystem policy. Do not continue or replay work.
		return commitUnknown, err
	}
	return commitCommitted, nil
}
