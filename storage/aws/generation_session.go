package cloudstorage

import (
	"context"
	"errors"
	"sync"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// GenerationSession adapts the bounded immutable payload/pointer protocol
// to the core's storage-only session contract. It assumes a separately
// enforced exclusive owner; the DynamoDB token is not a lock or lease.
// No automatic reconnect, retry, runtime integration or ownership transfer.
type GenerationSession struct {
	mu          sync.Mutex
	objects     *BudgetedObjects
	pointers    *Pointers
	initialized bool
	closed      bool
	poisoned    bool
}

var _ persistence.Session = (*GenerationSession)(nil)

func OpenGenerationSession(ctx context.Context, objects *BudgetedObjects, pointers *Pointers, create bool) (*GenerationSession, error) {
	if objects == nil || pointers == nil || objects.pointer != pointers {
		return nil, persistence.ErrInvalid
	}
	if _, err := objects.Usage(ctx); err != nil {
		return nil, err
	}
	_, err := persistence.LoadGenerationPointer(ctx, objects, pointers, pointers.scope)
	if create {
		if !errors.Is(err, persistence.ErrAbsent) {
			return nil, errors.Join(persistence.ErrConflict, err)
		}
	} else if err != nil {
		return nil, err
	}
	return &GenerationSession{objects: objects, pointers: pointers, initialized: !create}, nil
}

func (s *GenerationSession) ready() error {
	if s.closed {
		return persistence.ErrClosed
	}
	if s.poisoned {
		return persistence.ErrUnknown
	}
	return nil
}

func (s *GenerationSession) Load(ctx context.Context) (persistence.Generation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return persistence.Generation{}, err
	}
	g, err := persistence.LoadGenerationPointer(ctx, s.objects, s.pointers, s.pointers.scope)
	if err != nil && (s.initialized || !errors.Is(err, persistence.ErrAbsent)) {
		s.poisoned = true
	}
	if err == nil && !s.initialized {
		s.poisoned = true
		return persistence.Generation{}, persistence.ErrConflict
	}
	return g, err
}

func (s *GenerationSession) CompareAndCommit(ctx context.Context, expected persistence.Identity, next persistence.Generation) (persistence.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return persistence.Unknown, err
	}
	if err := persistence.ValidateSuccessor(expected, next); err != nil {
		return persistence.Refused, err
	}
	if s.initialized == (expected == (persistence.Identity{})) {
		return persistence.Refused, persistence.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return persistence.Refused, err
	}
	got, err := persistence.LoadGenerationPointer(ctx, s.objects, s.pointers, s.pointers.scope)
	if s.initialized {
		if err != nil || got.Identity != expected {
			s.poisoned = true
			return persistence.Refused, errors.Join(persistence.ErrConflict, err)
		}
	} else if !errors.Is(err, persistence.ErrAbsent) {
		s.poisoned = true
		return persistence.Refused, errors.Join(persistence.ErrConflict, err)
	}
	out, err := persistence.PublishGenerationPointer(ctx, s.objects, s.pointers, s.pointers.scope, expected, next)
	if out != persistence.Committed || err != nil {
		s.poisoned = true
		if out == persistence.Refused {
			return out, errors.Join(persistence.ErrConflict, err)
		}
		return persistence.Unknown, errors.Join(persistence.ErrUnknown, err)
	}
	got, err = persistence.LoadGenerationPointer(ctx, s.objects, s.pointers, s.pointers.scope)
	if err != nil || got.Identity != next.Identity {
		s.poisoned = true
		return persistence.Unknown, errors.Join(persistence.ErrUnknown, err)
	}
	s.initialized = true
	return persistence.Committed, nil
}

func (s *GenerationSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return nil
}
