package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// LocalStateProviderFactory is an experimental, trusted compile-time
// integration seam for the SQLite module. It is not exposed to CLI/MCP/
// Studio or untrusted requests. The manager owns its entire lifetime.
type LocalStateProviderFactory func(context.Context, string, bool) (persistence.Session, error)

const localProviderDirectory = "state-provider-sqlite-v1"
const postgresProviderDirectory = "state-provider-postgres-v1"
const awsProviderDirectory = "state-provider-aws-v1"

// InitExperimentalLocalProvider and OpenExperimentalLocalProvider are
// internal-package entry points used only by optional module acceptance.
// There is no runtime-selectable provider API. Never use a factory other
// than the reviewed SQLite implementation for this reserved namespace.
func InitExperimentalLocalProvider(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory) (StoreInfo, error) {
	if factory == nil {
		return StoreInfo{}, ErrInvalid
	}
	return initOperatorWithProvider(ctx, c, factory)
}

func OpenExperimentalLocalProvider(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory) (*OperatorSession, error) {
	if factory == nil {
		return nil, ErrInvalid
	}
	return openOperatorWithProvider(ctx, c, factory)
}

type providerStateIO struct {
	session  persistence.Session
	observed persistence.Identity
}

var _ stateGenerationIO = (*providerStateIO)(nil)

func (s *durableStore) attachLocalProvider(ctx context.Context, create bool, factory LocalStateProviderFactory) error {
	dir := filepath.Join(s.dir, localProviderDirectory)
	if s.cfg.AWSRemoteResults && s.cfg.AWSBinding == "" {
		return ErrDenied
	}
	if factory == nil {
		if s.cfg.SQLiteBounded || s.cfg.PostgresBinding != "" || s.cfg.AWSBinding != "" {
			return ErrDenied
		}
		// A mixed or alternate store is never interpreted as the default.
		for _, name := range []string{localProviderDirectory, postgresProviderDirectory, awsProviderDirectory} {
			if _, err := os.Lstat(filepath.Join(s.dir, name)); !os.IsNotExist(err) {
				return ErrDenied
			}
		}
		return nil
	}
	if s.cfg.PostgresBinding != "" && s.cfg.AWSBinding != "" {
		return ErrDenied
	}
	if s.cfg.AWSBinding != "" {
		var err error
		dir, err = s.attachAWSOwner(create)
		if err != nil {
			return err
		}
	} else if s.cfg.PostgresBinding != "" {
		if s.cfg.Storage != nil || s.cfg.SQLiteBounded || s.cfg.MaxRunning != 1 {
			return ErrDenied
		}
		for _, name := range []string{localProviderDirectory, awsProviderDirectory, "state.json", "state.next"} {
			if _, err := os.Lstat(filepath.Join(s.dir, name)); !os.IsNotExist(err) {
				return ErrDenied
			}
		}
		bound, err := bindPostgresLocalOwner(s.dir, s.lock, s.cfg.PostgresBinding)
		if err != nil {
			return err
		}
		s.postgresDeployment = s.cfg.PostgresBinding
		s.cfg.PostgresBinding = bound
		dir = filepath.Join(s.dir, postgresProviderDirectory)
		if create {
			if err := os.Mkdir(dir, 0700); err != nil {
				return err
			}
			if err := writePostgresOwnerMarker(dir, bound); err != nil {
				return err
			}
			if err := syncDirectory(s.dir); err != nil {
				return err
			}
			if err := syncDirectory(filepath.Dir(s.dir)); err != nil {
				return err
			}
		} else {
			st, err := os.Lstat(dir)
			if err != nil || !privateDirectory(st) {
				return ErrDenied
			}
		}
		if err := s.verifyPostgresOwner(); err != nil {
			return err
		}
	} else {
		for _, name := range []string{postgresProviderDirectory, awsProviderDirectory} {
			if _, err := os.Lstat(filepath.Join(s.dir, name)); !os.IsNotExist(err) {
				return ErrDenied
			}
		}
	}
	// The bounded candidate uses an explicit configuration identity and
	// a separate conservative headroom policy, never the filesystem formula alone.
	if (s.cfg.Storage != nil) != s.cfg.SQLiteBounded || (s.cfg.SQLiteBounded && s.cfg.MaxRunning != 1) {
		return ErrDenied
	}
	for _, name := range []string{"state.json", "state.next"} {
		if _, err := os.Lstat(filepath.Join(s.dir, name)); !os.IsNotExist(err) {
			return ErrDenied
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	session, err := factory(ctx, dir, create)
	if err != nil {
		return err
	}
	if session == nil {
		return ErrInvalid
	}
	io := &providerStateIO{session: session}
	s.provider, s.stateIO = io, io
	if s.cfg.AWSRemoteResults {
		remote, ok := session.(persistence.ResultSession)
		if !ok || remote.Results() == nil {
			return ErrDenied
		}
		s.artifactIO = &remoteArtifactStorage{local: filesystemArtifactStorage{dir: s.dir}, store: remote.Results(), limit: s.cfg.MaxRetained}
		if create {
			entries, err := s.artifactIO.inventory()
			if err != nil || len(entries) != 0 {
				return errors.Join(ErrDenied, err)
			}
		}
	}
	return nil
}

func (p *providerStateIO) load() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	g, err := p.session.Load(ctx)
	if err != nil {
		return nil, err
	}
	if err := g.Validate(); err != nil {
		return nil, errors.Join(ErrInvalid, err)
	}
	canonical, err := providerGeneration(g.Bytes)
	if err != nil || canonical.Identity != g.Identity {
		return nil, errors.Join(ErrInvalid, err)
	}
	p.observed = canonical.Identity
	return canonical.Bytes, nil
}

func (p *providerStateIO) discardCandidate() error {
	// Native transaction recovery belongs to the provider. No filesystem
	// candidate is used or deleted by this integration.
	return nil
}

func (p *providerStateIO) sync() error {
	// The provider acknowledges durable transactions; reopen must return
	// a valid authoritative generation before the manager can proceed.
	want := p.observed
	if want == (persistence.Identity{}) {
		return ErrInvalid
	}
	if _, err := p.load(); err != nil {
		return err
	}
	if p.observed != want {
		p.observed = want
		return ErrQuarantined
	}
	return nil
}

func (p *providerStateIO) compareAndCommit(expected generationIdentity, raw []byte, hook func(string) error) (commitOutcome, error) {
	if hook != nil {
		// Filesystem fault hooks do not represent database boundaries.
		return commitRefused, ErrInvalid
	}
	g, err := providerGeneration(raw)
	if err != nil {
		return commitRefused, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	outcome, err := p.session.CompareAndCommit(ctx, persistence.Identity{Revision: expected.revision, Config: expected.config, Digest: expected.digest}, g)
	switch outcome {
	case persistence.Committed:
		if err != nil {
			return commitUnknown, err
		}
		p.observed = g.Identity
		return commitCommitted, nil
	case persistence.Refused:
		if err == nil {
			err = ErrConflict
		}
		return commitRefused, err
	default:
		return commitUnknown, errors.Join(ErrQuarantined, err)
	}
}

const sqliteStateHeadroom uint64 = 128 << 20
const sqliteStateInodes uint64 = 16

// This is a conservative admission diagnostic, not a physical reservation or
// proven universal journal bound. The dedicated ext4 mount supplies the
// physical ceiling; native ENOSPC still stops uncertain mutations.
func (s *durableStore) verifyAdmissionStorage() error {
	if s.cfg.SQLiteBounded {
		return verifyStorageDemand(s.dir, s.cfg.Storage, sqliteStateHeadroom, sqliteStateInodes)
	}
	return verifyStoreStorage(s.dir, s.cfg.Storage, true)
}

// These experimental entry points select a separate, mount-bound Docker
// profile for acceptance. They are not exposed by the public CLI.
func InitExperimentalBoundedLocalProvider(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory) (StoreInfo, error) {
	if factory == nil {
		return StoreInfo{}, ErrInvalid
	}
	return initOperatorWithStorage(ctx, c, factory, true)
}

func OpenExperimentalBoundedLocalProvider(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory) (*OperatorSession, error) {
	if factory == nil {
		return nil, ErrInvalid
	}
	return openOperatorWithStorage(ctx, c, factory, true)
}

func bindBoundedLocalProvider(b *operatorBinding, c OperatorConfig, bounded bool) error {
	if !bounded {
		return nil
	}
	if c.Backend != "" && c.Backend != "docker" {
		return ErrDenied
	}
	envelope, err := dedicatedStoreEnvelope(filepath.Dir(b.dir))
	if err != nil {
		return err
	}
	b.config.Storage = envelope
	b.config.StorageNodes = storageInputNodes(b.names)
	b.config.SQLiteBounded = true
	return nil
}
