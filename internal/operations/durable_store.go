package operations

import (
	"context"
	"errors"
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
	mu                 sync.Mutex
	dir                string
	lock               *os.File
	stateIO            stateGenerationIO
	provider           *providerStateIO
	postgresDeployment string
	awsDeployment      string
	artifactIO         artifactStorageIO
	scratchIO          scratchStorageIO
	cfg                Config
	ledger             *Ledger
	revision           uint64
	generation         generationIdentity
	poisoned           bool
	leases             int
	recovery           bool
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
	return createStoreWithProvider(context.Background(), dir, cfg, nil)
}

func createStoreWithProvider(ctx context.Context, dir string, cfg Config, factory LocalStateProviderFactory) (*durableStore, error) {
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
	if cfg.SQLiteBounded {
		if factory == nil || cfg.Storage == nil || cfg.MaxRunning != 1 {
			return nil, ErrDenied
		}
		if err := verifyStorageDemand(dir, cfg.Storage, sqliteStateHeadroom, sqliteStateInodes); err != nil {
			return nil, err
		}
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	s, err := lockStoreWithProvider(ctx, dir, cfg, true, factory)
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
	return lockStoreWithProvider(context.Background(), dir, cfg, create, nil)
}

func lockStoreWithProvider(ctx context.Context, dir string, cfg Config, create bool, factory LocalStateProviderFactory) (*durableStore, error) {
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
	for _, name := range []string{migrationRetirementMarker, migrationRetiredState} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			lock.Close()
			return nil, ErrDenied
		}
	}
	cfg = cloneConfig(cfg)
	s := &durableStore{dir: dir, lock: lock, cfg: cfg, stateIO: filesystemStateGeneration{dir: dir}, artifactIO: filesystemArtifactStorage{dir: dir}, scratchIO: filesystemScratchStorage{dir: dir}}
	if err := s.attachLocalProvider(ctx, create, factory); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func openStore(dir string, cfg Config) (*durableStore, error) {
	return openStoreWithProvider(context.Background(), dir, cfg, nil)
}

func openStoreWithProvider(ctx context.Context, dir string, cfg Config, factory LocalStateProviderFactory) (*durableStore, error) {
	s, err := lockStoreWithProvider(ctx, dir, cfg, false, factory)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	raw, err := s.stateIO.load()
	if err != nil {
		return nil, err
	}
	state, err := decodeState(raw)
	if err != nil {
		return nil, err
	}
	l, err := restoreLedger(s.cfg, state)
	if err != nil {
		return nil, err
	}
	s.ledger, s.revision = l, state.Revision
	s.generation = generationIdentity{revision: state.Revision, config: state.ConfigSHA256, digest: bytesDigest(raw)}
	if _, err := s.inspectArtifacts(true); err != nil {
		return nil, err
	}
	// A leftover candidate was never committed by rename. Do not promote
	// it. Remove only the fixed private regular staging file under the lock.
	if err := s.stateIO.discardCandidate(); err != nil {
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
	if err := s.stateIO.sync(); err != nil {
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
	if s.provider != nil {
		if err := s.provider.session.Close(); err != nil {
			s.poisoned = true
			return errors.Join(ErrQuarantined, err)
		}
		s.provider = nil
	}
	err := s.lock.Close()
	s.lock = nil
	return err
}

func (s *durableStore) ready() error {
	if s.lock == nil || s.poisoned {
		return ErrQuarantined
	}
	if s.cfg.PostgresBinding != "" || s.cfg.AWSBinding != "" {
		verify := s.verifyPostgresOwner
		if s.cfg.AWSBinding != "" {
			verify = s.verifyAWSOwner
		}
		if err := verify(); err != nil {
			s.poisoned = true
			return errors.Join(ErrQuarantined, err)
		}
		if s.provider == nil {
			s.poisoned = true
			return ErrQuarantined
		}
		if err := s.provider.sync(); err != nil {
			s.poisoned = true
			return errors.Join(ErrQuarantined, err)
		}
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
	if revision != s.revision+1 {
		return ErrConflict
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
	next, err := identifyGeneration(raw)
	if err != nil {
		return err
	}
	outcome, err := s.stateIO.compareAndCommit(s.generation, raw, s.testHook)
	if err != nil {
		return err
	}
	if outcome != commitCommitted {
		return ErrQuarantined
	}
	s.ledger, s.revision, s.generation = l, revision, next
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
	if err := s.verifyAdmissionStorage(); err != nil {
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
