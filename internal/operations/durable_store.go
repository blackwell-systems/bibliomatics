package operations

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
)

// durableStore is an internal state persistence boundary, not an executor or
// transport. All writers cooperate through a stable, never-unlinked flock.
// The parent and private directory must be operator-owned local storage.
type durableStore struct {
	mu       sync.Mutex
	dir      string
	lock     *os.File
	cfg      Config
	ledger   *Ledger
	revision uint64
	poisoned bool
	leases   int
	recovery bool
	// Only tests set this hook to model failure at a commit boundary.
	testHook func(string) error
}

func syncDirectory(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// createStore requires a new directory. An absent state in an existing
// store is a recovery error, never permission to reset the idempotency set.
func createStore(dir string, cfg Config) (*durableStore, error) {
	if runtime.GOOS != "linux" {
		return nil, ErrBackendUnavailable
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, ErrInvalid
	}
	if cfg.Resources != nil && !cfg.Resources.valid(cfg.MaxRunning) {
		return nil, ErrInvalid
	}
	if cfg.MaxRetained > maxDurableJobs {
		return nil, ErrCapacity
	}
	l, err := NewLedger(cfg)
	if err != nil {
		return nil, err
	}
	if err := verifySupervisor(cfg.Supervisor); err != nil {
		return nil, err
	}
	if err := verifyStoreStorage(dir, cfg.Storage, false); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	s, err := lockStore(dir, cfg, true)
	if err != nil {
		return nil, err
	}
	if err := s.persist(l, 1); err != nil {
		s.Close()
		return nil, err
	}
	if err := syncDirectory(filepath.Dir(dir)); err != nil {
		s.Close()
		return nil, errors.Join(ErrQuarantined, err)
	}
	return s, nil
}

func lockStore(dir string, cfg Config, create bool) (*durableStore, error) {
	if cfg.Resources != nil && !cfg.Resources.valid(cfg.MaxRunning) {
		return nil, ErrInvalid
	}
	if cfg.MaxRetained > maxDurableJobs {
		return nil, ErrCapacity
	}
	if runtime.GOOS != "linux" {
		return nil, ErrBackendUnavailable
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, ErrInvalid
	}
	if _, err := NewLedger(cfg); err != nil {
		return nil, err
	}
	st, err := os.Lstat(dir)
	if err != nil || !privateDirectory(st) {
		return nil, ErrInvalid
	}
	if err := verifySupervisor(cfg.Supervisor); err != nil {
		return nil, err
	}
	if err := verifyStoreStorage(dir, cfg.Storage, false); err != nil {
		return nil, err
	}
	lock, err := acquireStoreLock(filepath.Join(dir, "owner.lock"), create)
	if err != nil {
		return nil, err
	}
	cfg = cloneConfig(cfg)
	return &durableStore{dir: dir, lock: lock, cfg: cfg}, nil
}

func readStateFile(name string) (storedState, error) {
	st, err := os.Lstat(name)
	if err != nil || !privateFile(st) || st.Size() > maxStateBytes {
		return storedState{}, ErrInvalid
	}
	f, err := os.Open(name)
	if err != nil {
		return storedState{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return storedState{}, ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxStateBytes+1))
	if err != nil {
		return storedState{}, err
	}
	return decodeState(raw)
}

func openStore(dir string, cfg Config) (*durableStore, error) {
	s, err := lockStore(dir, cfg, false)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	state, err := readStateFile(filepath.Join(dir, "state.json"))
	if err != nil {
		return nil, err
	}
	l, err := restoreLedger(s.cfg, state)
	if err != nil {
		return nil, err
	}
	s.ledger, s.revision = l, state.Revision
	if _, err := s.inspectArtifacts(true); err != nil {
		return nil, err
	}
	// A leftover candidate was never committed by rename. Do not promote
	// it. Remove only the fixed private regular staging file under the lock.
	next := filepath.Join(dir, "state.next")
	if st, err := os.Lstat(next); err == nil {
		if !privateFile(st) {
			return nil, ErrQuarantined
		}
		if err := os.Remove(next); err != nil {
			return nil, errors.Join(ErrQuarantined, err)
		}
		if err := syncDirectory(dir); err != nil {
			return nil, errors.Join(ErrQuarantined, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	// No automatic reexecution. Until daemon ownership is reconciled,
	// interrupted active jobs require operator recovery.
	if l.queued != 0 || l.running != 0 {
		candidate, err := s.clone()
		if err != nil {
			return nil, err
		}
		candidate.interrupt()
		if err := s.persist(candidate, state.Revision+1); err != nil {
			return nil, err
		}
	}
	// An earlier owner may have died after rename but before directory sync.
	// Establish the visible generation before acknowledging any replay.
	if err := syncDirectory(dir); err != nil {
		return nil, errors.Join(ErrQuarantined, err)
	}
	ok = true
	return s, nil
}

func (s *durableStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return nil
	}
	if s.leases != 0 || s.recovery {
		return ErrCapacity
	}
	err := s.lock.Close()
	s.lock = nil
	return err
}

func (s *durableStore) ready() error {
	if s.lock == nil || s.poisoned {
		return ErrQuarantined
	}
	if err := verifySupervisor(s.cfg.Supervisor); err != nil {
		s.poisoned = true
		return errors.Join(ErrQuarantined, err)
	}
	if err := verifyStoreStorage(s.dir, s.cfg.Storage, false); err != nil {
		s.poisoned = true
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}

// persist publishes a full bounded state generation using write, file sync,
// rename and directory sync. On any uncertain failure the owner must stop;
// callers never observe an uncommitted in-memory transition as success.
func (s *durableStore) persist(l *Ledger, revision uint64) (err error) {
	if revision == 0 {
		return ErrCapacity
	}
	if err := addHistory(s.ledger, l, revision); err != nil {
		return err
	}
	if _, err := reservedResources(s.cfg, l.jobs); err != nil {
		return err
	}
	raw, err := encodeState(snapshotLedger(l, configIdentity(s.cfg), revision))
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			s.poisoned = true
			err = errors.Join(ErrQuarantined, err)
		}
	}()
	next := filepath.Join(s.dir, "state.next")
	f, err := os.OpenFile(next, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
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
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if s.testHook != nil {
		if err := s.testHook("before-rename"); err != nil {
			return err
		}
	}
	if err := os.Rename(next, filepath.Join(s.dir, "state.json")); err != nil {
		return err
	}
	if s.testHook != nil {
		if err := s.testHook("after-rename"); err != nil {
			return err
		}
	}
	if err := syncDirectory(s.dir); err != nil {
		return err
	}
	if s.testHook != nil {
		if err := s.testHook("after-directory-sync"); err != nil {
			return err
		}
	}
	s.ledger, s.revision = l, revision
	return nil
}

func (s *durableStore) clone() (*Ledger, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return restoreLedger(s.cfg, snapshotLedger(s.ledger, configIdentity(s.cfg), s.revision))
}

func (s *durableStore) Admit(req StartRequest, currentInput string) (Job, bool, error) {
	return s.admitAfter(req, currentInput, nil)
}

func (s *durableStore) admitAfter(req StartRequest, currentInput string, dependencies []string) (Job, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.clone()
	if err != nil {
		return Job{}, false, err
	}
	j, replay, err := l.admitAfter(req, currentInput, dependencies)
	if err != nil || replay {
		return j, replay, err
	}
	if err := verifyStoreStorage(s.dir, s.cfg.Storage, true); err != nil {
		return Job{}, false, err
	}
	if err := s.persist(l, s.revision+1); err != nil {
		return Job{}, false, err
	}
	committed, err := l.Status(j.ID)
	return committed, false, err
}

func (s *durableStore) Status(id string) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return Job{}, err
	}
	return s.ledger.Status(id)
}

func (s *durableStore) transition(fn func(*Ledger) (Job, error)) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.clone()
	if err != nil {
		return Job{}, err
	}
	j, err := fn(l)
	if err != nil {
		return Job{}, err
	}
	if prior, err := s.ledger.Status(j.ID); err == nil && equalJob(prior, j) {
		return j, nil
	}
	if err := s.persist(l, s.revision+1); err != nil {
		return Job{}, err
	}
	return l.Status(j.ID)
}

func equalJob(a, b Job) bool { return reflect.DeepEqual(a, b) }

func (s *durableStore) begin(id, input string) (Job, error) {
	return s.transition(func(l *Ledger) (Job, error) { return l.begin(id, input) })
}

func (s *durableStore) Cancel(id string) (Job, error) {
	return s.transition(func(l *Ledger) (Job, error) { return l.Cancel(id) })
}

func (s *durableStore) finish(id string, c completion) (Job, error) {
	return s.transition(func(l *Ledger) (Job, error) {
		// Durable success requires a synced artifact, never a supplied digest.
		if c.evidenceSHA256 != "" {
			return Job{}, ErrInvalid
		}
		return l.finish(id, c)
	})
}

func (s *durableStore) prepareExecution(id, input string) (Job, error) {
	if s.cfg.Resources != nil {
		return s.reserveExecution(id, input)
	}
	return s.transition(func(l *Ledger) (Job, error) { return l.prepareExecution(id, input) })
}

func (s *durableStore) recordContainer(id, containerID string) (Job, error) {
	return s.transition(func(l *Ledger) (Job, error) { return l.recordContainer(id, containerID) })
}

// holdAttempt prevents an internal caller from releasing the permanent
// owner lock while an actual execution or reconciliation is in progress.
func (s *durableStore) holdAttempt() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return err
	}
	if s.recovery || s.leases >= s.cfg.MaxRunning {
		return ErrCapacity
	}
	s.leases++
	return nil
}

func (s *durableStore) releaseAttempt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leases--
}

func (s *durableStore) holdRecovery() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return err
	}
	if s.leases != 0 || s.recovery {
		return ErrCapacity
	}
	s.recovery = true
	return nil
}

func (s *durableStore) releaseRecovery() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recovery = false
}
