package operations

import (
	"errors"
	"os"
	"path/filepath"
)

// Scratch is deliberately host-local, not an object-store or database
// adapter. Only exact job-scoped directories created by this owner may be
// removed. A previously existing directory is never adopted.
type scratchKind string

const (
	workScratch     scratchKind = "work"
	recoveryScratch scratchKind = "recovery"
)

type scratchAllocation struct {
	kind scratchKind
	id   string
	path string
	info os.FileInfo
}

type scratchStorageIO interface {
	allocate(scratchKind, string) (scratchAllocation, error)
	remove(scratchAllocation) error
}

type filesystemScratchStorage struct {
	dir string
}

var _ scratchStorageIO = filesystemScratchStorage{}

func (f filesystemScratchStorage) path(kind scratchKind, id string) (string, error) {
	if (kind != workScratch && kind != recoveryScratch) || !jobIDPattern.MatchString(id) {
		return "", ErrInvalid
	}
	return filepath.Join(f.dir, string(kind)+"-"+id), nil
}

func (f filesystemScratchStorage) allocate(kind scratchKind, id string) (scratchAllocation, error) {
	path, err := f.path(kind, id)
	if err != nil {
		return scratchAllocation{}, err
	}
	if err := os.Mkdir(path, 0700); err != nil {
		return scratchAllocation{}, err
	}
	info, err := os.Lstat(path)
	if err != nil || !privateDirectory(info) {
		return scratchAllocation{}, errors.Join(ErrQuarantined, err)
	}
	return scratchAllocation{kind: kind, id: id, path: path, info: info}, nil
}

func (f filesystemScratchStorage) remove(a scratchAllocation) error {
	path, err := f.path(a.kind, a.id)
	if err != nil || path != a.path || a.info == nil {
		return ErrInvalid
	}
	info, err := os.Lstat(path)
	if err != nil || !privateDirectory(info) || !os.SameFile(info, a.info) {
		return errors.Join(ErrQuarantined, err)
	}
	return os.RemoveAll(path)
}

// The durable Running transition and reservation precede work allocation;
// recovery scratch requires the exclusive recovery lease and an interrupted
// job. Allocation is denied if store authority has become uncertain.
func (s *durableStore) allocateScratch(kind scratchKind, id string) (scratchAllocation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return scratchAllocation{}, err
	}
	job, err := s.ledger.Status(id)
	if err != nil {
		return scratchAllocation{}, err
	}
	switch kind {
	case workScratch:
		if s.leases == 0 || s.recovery || job.State != Running {
			return scratchAllocation{}, ErrTransition
		}
	case recoveryScratch:
		if !s.recovery || s.leases != 0 || job.State != Interrupted {
			return scratchAllocation{}, ErrTransition
		}
	default:
		return scratchAllocation{}, ErrInvalid
	}
	return s.scratchIO.allocate(kind, id)
}

// Cleanup does not grant execution authority. The manager retains work on
// uncertain execution and removes only its own known allocation otherwise.
func (s *durableStore) removeScratch(a scratchAllocation) error {
	return s.scratchIO.remove(a)
}
