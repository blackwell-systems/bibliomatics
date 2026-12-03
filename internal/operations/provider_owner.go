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
	session persistence.Session
	observed persistence.Identity
}

var _ stateGenerationIO = (*providerStateIO)(nil)

func (s *durableStore) attachLocalProvider(ctx context.Context, create bool, factory LocalStateProviderFactory) error {
	dir := filepath.Join(s.dir, localProviderDirectory)
	if factory == nil {
		// A mixed or alternate store is never interpreted as the default.
		if _, err := os.Lstat(dir); !os.IsNotExist(err) {
			return ErrDenied
		}
		return nil
	}
	// The existing physical storage-demand formula does not cover SQLite
	// page and journal allocations. Do not claim that envelope.
	if s.cfg.Storage != nil {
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
