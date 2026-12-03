package operations

import (
	"context"
	"errors"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// The local store must remain free of result artifacts in this profile.
// The authoritative inventory includes all visible remote results, even
// uncommitted orphans. Core history validation is unchanged.
type remoteArtifactStorage struct {
	local filesystemArtifactStorage
	store persistence.ResultStore
	limit int
	sizes map[string]int64
}

var _ artifactStorageIO = (*remoteArtifactStorage)(nil)

func (r *remoteArtifactStorage) checkLocal() error {
	entries, err := r.local.inventory()
	if err != nil || len(entries) != 0 {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}

func (r *remoteArtifactStorage) inventory() ([]artifactLocation, error) {
	r.sizes = nil
	if err := r.checkLocal(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	entries, err := r.store.Inventory(ctx, r.limit)
	if err != nil || len(entries) > r.limit {
		return nil, errors.Join(ErrQuarantined, err)
	}
	sizes := make(map[string]int64, len(entries))
	locations := make([]artifactLocation, 0, len(entries))
	for _, entry := range entries {
		if !jobIDPattern.MatchString(entry.JobID) || entry.Size <= 0 || entry.Size > maxResultBytes || sizes[entry.JobID] != 0 {
			return nil, ErrQuarantined
		}
		sizes[entry.JobID] = entry.Size
		locations = append(locations, artifactLocation{id: entry.JobID})
	}
	r.sizes = sizes
	return locations, nil
}

func (r *remoteArtifactStorage) size(entry artifactLocation) (int64, error) {
	size := r.sizes[entry.id]
	if entry.staging || size == 0 {
		return 0, ErrQuarantined
	}
	return size, nil
}

func (r *remoteArtifactStorage) discard(artifactLocation) error { return ErrDenied }

func (r *remoteArtifactStorage) requireAbsent(id string) error {
	if !jobIDPattern.MatchString(id) {
		return ErrInvalid
	}
	if _, err := r.inventory(); err != nil {
		return err
	}
	if r.sizes[id] != 0 {
		return ErrQuarantined
	}
	return nil
}

func (r *remoteArtifactStorage) read(id string) ([]byte, error) {
	if !jobIDPattern.MatchString(id) {
		return nil, ErrInvalid
	}
	if err := r.checkLocal(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	raw, err := r.store.ReadResult(ctx, id)
	if err != nil || len(raw) == 0 || len(raw) > maxResultBytes {
		return nil, errors.Join(ErrQuarantined, err)
	}
	return raw, nil
}

func (r *remoteArtifactStorage) commit(id string, raw []byte, hook func(string) error) error {
	if hook != nil || len(raw) == 0 || len(raw) > maxResultBytes {
		return ErrInvalid
	}
	if err := r.requireAbsent(id); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	outcome, err := r.store.PublishResult(ctx, id, raw)
	if outcome != persistence.Committed || err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}
