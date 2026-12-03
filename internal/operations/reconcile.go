package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// This observation is deliberately weaker than proof of global cleanup.
// A replaced daemon, delayed ambiguous create, or privileged host mutation
// is outside the initial contract. It never grants execution authority.
// RecoveryRecord is historical evidence of a successful exact-identity
// absence observation. It is not a live daemon status or authorization.
type RecoveryRecord struct {
	ContainerID string `json:"container_id"`
	Removed     bool   `json:"removed"`
	Absent      bool   `json:"absent"`
	Revision    uint64 `json:"revision"`
}

type recoveryObservation struct {
	ContainerID string
	Removed     bool
	Absent      bool
}

// reconcileInterrupted is an internal operator-only cleanup primitive. It
// neither resumes execution nor removes uncertain scratch or clears the
// persistent quarantine. It is not exposed by any public command or tool.
func (m *managedParser) reconcileInterrupted(ctx context.Context, id string) (recoveryObservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.active) != 0 {
		return recoveryObservation{}, ErrCapacity
	}
	if err := m.store.holdRecovery(); err != nil {
		return recoveryObservation{}, err
	}
	defer m.store.releaseRecovery()
	j, err := m.store.Status(id)
	if err != nil {
		return recoveryObservation{}, err
	}
	handle, err := j.runtimeHandle()
	if err != nil || j.Operation != m.operation || j.State != Interrupted || handle.Kind != effectiveBackendKind(m.profile.backend.Kind) {
		return recoveryObservation{}, ErrQuarantined
	}
	if m.profile.podmanParallel {
		m.store.mu.Lock()
		state := snapshotLedger(m.store.ledger, configIdentity(m.store.cfg), m.store.revision)
		m.store.mu.Unlock()
		observation, err := reconcileParallelPodman(ctx, m.profile, m.store.cfg, state, j.ID)
		if err != nil {
			return recoveryObservation{}, err
		}
		if err := m.store.recordRecovery(j.ID, observation); err != nil {
			return recoveryObservation{}, errors.Join(ErrQuarantined, err)
		}
		return observation, nil
	}
	backend := selectedParserBackend(m.profile)
	if backend == nil {
		return recoveryObservation{}, ErrQuarantined
	}
	dir := filepath.Join(m.store.dir, "recovery-"+j.ID)
	if err := os.Mkdir(dir, 0700); err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	// Leave no recovery credentials or config. This path is not manuscript
	// controlled; if removal fails, report uncertainty rather than success.
	observation, err := backend.reconcile(ctx, dir, j, m.profile)
	if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err, cleanupErr)
	}
	if err != nil {
		return recoveryObservation{}, err
	}
	if err := m.store.recordRecovery(j.ID, observation); err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	return observation, nil
}

// recordRecovery commits the first successful observation with the terminal
// job and its history. Later cleanup requests recheck the daemon but do not
// overwrite the historical record or change the interrupted outcome.
func (s *durableStore) recordRecovery(id string, observed recoveryObservation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.clone()
	if err != nil {
		return err
	}
	j, err := l.Status(id)
	if err != nil {
		return err
	}
	if j.State != Interrupted || !observed.Absent || observed.ContainerID != j.ContainerID || !digestPattern.MatchString(j.ContainerID) {
		return ErrInvalid
	}
	if j.Recovery != nil {
		return nil
	}
	j.Recovery = &RecoveryRecord{ContainerID: observed.ContainerID, Removed: observed.Removed, Absent: true, Revision: s.revision + 1}
	l.jobs[j.ID] = j
	return s.persist(l, s.revision+1)
}
