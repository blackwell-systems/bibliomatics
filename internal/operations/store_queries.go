package operations

import (
	"sort"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Registration checks remain with the exclusive durable owner. The manager
// does not inspect mutable ledger state or the storage implementation.
func (s *durableStore) validateParserBinding(root workspace.Root, p parserProfile, names []string, limits SnapshotLimits, binding string, registration Registration, slots int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.backend.Kind == "podman" && ((slots == 2) != p.podmanParallel || s.cfg.Resources == nil || s.cfg.Storage != nil || s.cfg.Supervisor) {
		return ErrDenied
	}
	if err := s.ready(); err != nil {
		return err
	}
	if _, err := root.Relative(s.dir); err == nil {
		return ErrInvalid
	}
	if s.cfg.Resources != nil && s.cfg.Resources.Demand != parserDemand(limits) {
		return ErrDenied
	}
	if s.cfg.Storage != nil && (s.cfg.Resources == nil || s.cfg.StorageNodes != storageInputNodes(names)) {
		return ErrDenied
	}
	if slots > 1 && s.cfg.Resources == nil {
		return ErrDenied
	}
	if s.cfg.BindingSHA256 != binding || s.cfg.MaxRunning != slots || s.cfg.Allowed&Parse == 0 ||
		len(s.cfg.Registrations) != 1 || s.cfg.Registrations[0] != registration {
		return ErrDenied
	}
	return nil
}

// Configuration is immutable for the lifetime of an owner.
func (s *durableStore) maxRunning() int { return s.cfg.MaxRunning }

func (s *durableStore) recoverySnapshot() (Config, storedState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return Config{}, storedState{}, err
	}
	if !s.recovery || s.leases != 0 {
		return Config{}, storedState{}, ErrConflict
	}
	return cloneConfig(s.cfg), snapshotLedger(s.ledger, configIdentity(s.cfg), s.revision), nil
}

func (s *durableStore) listJobs() (JobList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return JobList{}, err
	}
	out := JobList{SchemaVersion: 1, Revision: s.revision, Quarantined: s.ledger.quarantined, Jobs: []Job{}}
	for _, j := range s.ledger.jobs {
		out.Jobs = append(out.Jobs, copyJob(j))
	}
	sort.Slice(out.Jobs, func(i, j int) bool { return out.Jobs[i].History[0].Revision < out.Jobs[j].History[0].Revision })
	return out, nil
}
