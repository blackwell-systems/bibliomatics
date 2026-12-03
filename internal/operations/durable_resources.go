package operations

import "math"

// ResourcePolicy is operator-owned configuration. The demand is derived from
// the fixed parser profile, not a client request. Resource accounting is
// logical capacity, not a guarantee about physical disk or daemon overhead.
type ResourcePolicy struct {
	Budget resourceVector
	Demand resourceVector
}

func (p ResourcePolicy) valid(maxRunning int) bool {
	if p.Budget[resourceSlots] != uint64(maxRunning) || p.Demand[resourceSlots] != 1 {
		return false
	}
	for i, demand := range p.Demand {
		if demand == 0 || demand > p.Budget[i] {
			return false
		}
	}
	return true
}

func cloneConfig(cfg Config) Config {
	cfg.Registrations = append([]Registration(nil), cfg.Registrations...)
	if cfg.Resources != nil {
		policy := *cfg.Resources
		cfg.Resources = &policy
	}
	if cfg.Storage != nil {
		storage := *cfg.Storage
		cfg.Storage = &storage
	}
	return cfg
}

// reservedResources derives all live and uncertain reservations from the
// same state generation as their attempt identities. Interrupted charges
// remain held even after an absence observation; no recovery path clears
// quarantine. Terminal confirmed cleanup releases the transient charge.
func reservedResources(cfg Config, jobs map[string]Job) (resourceVector, error) {
	var used resourceVector
	for _, j := range jobs {
		if cfg.Resources == nil {
			if j.Reservation != nil {
				return used, ErrInvalid
			}
			continue
		}
		needs := j.State == Running || (j.State == Interrupted && j.ExecutionName != "")
		if needs != (j.Reservation != nil) {
			return used, ErrInvalid
		}
		if !needs {
			continue
		}
		if *j.Reservation != cfg.Resources.Demand || j.ExecutionName == "" {
			return used, ErrInvalid
		}
		for i, value := range *j.Reservation {
			if value > cfg.Resources.Budget[i]-used[i] {
				return used, ErrCapacity
			}
			used[i] += value
		}
	}
	return used, nil
}

func (s *durableStore) reserveExecution(id, input string) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.clone()
	if err != nil {
		return Job{}, err
	}
	p := s.cfg.Resources
	if p == nil {
		return Job{}, ErrDenied
	}
	used, err := reservedResources(s.cfg, l.jobs)
	if err != nil {
		return Job{}, err
	}
	for i, value := range p.Demand {
		if value > p.Budget[i]-used[i] {
			return Job{}, ErrCapacity
		}
	}
	// Reserve worst-case retained output before creating scratch or a
	// container. Existing artifacts, including withheld orphans, count.
	retained, err := s.inspectArtifacts(false)
	if err != nil {
		s.poisoned = true
		return Job{}, ErrQuarantined
	}
	if uint64(retained)+used[resourceResult]+p.Demand[resourceResult] > maxStoredResultBytes {
		return Job{}, ErrCapacity
	}
	if s.cfg.Storage != nil {
		bytes, inodes, err := storagePeakHeadroom(used, p.Demand, s.cfg.StorageNodes)
		if err != nil {
			return Job{}, err
		}
		if s.cfg.SQLiteBounded {
			if bytes > math.MaxUint64-sqliteStateHeadroom || inodes > math.MaxUint64-sqliteStateInodes {
				return Job{}, ErrCapacity
			}
			bytes += sqliteStateHeadroom
			inodes += sqliteStateInodes
		}
		if err := verifyStorageDemand(s.dir, s.cfg.Storage, bytes, inodes); err != nil {
			return Job{}, err
		}
	}
	j, err := l.prepareExecution(id, input)
	if err != nil {
		return Job{}, err
	}
	demand := p.Demand
	j.Reservation = &demand
	l.jobs[id] = j
	if err := s.persist(l, s.revision+1); err != nil {
		return Job{}, err
	}
	return l.Status(id)
}
