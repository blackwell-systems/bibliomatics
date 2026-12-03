package operations

import "sync"

// Resource dimensions are scheduler accounting units, not additional kernel
// enforcement. The trusted operator supplies aggregate budgets; the fixed
// parser profile supplies per-attempt demand. No client picks these values.
const (
	resourceSlots = iota
	resourceCPUMilli
	resourceMemory
	resourcePIDs
	resourceTmpfs
	resourceStaging
	resourceOutput
	resourceResult
	resourceDimensions
)

type resourceVector [resourceDimensions]uint64

func parserDemand(limits SnapshotLimits) resourceVector {
	return resourceVector{
		resourceSlots:    1,
		resourceCPUMilli: 1000,
		resourceMemory:   256 << 20,
		resourcePIDs:     64,
		resourceTmpfs:    16 << 20,
		resourceStaging:  uint64(limits.Bytes),
		resourceOutput:   parserOutputLimit + parserLogLimit,
		resourceResult:   maxResultBytes,
	}
}

// reservationPool is a nonexecuting model for P1. It does not yet reserve
// actual storage, coordinate separate stores, persist attempts or start
// containers. The integrated worker pool must satisfy those separate gates.
type reservationPool struct {
	mu          sync.Mutex
	budget      resourceVector
	demand      resourceVector
	used        resourceVector
	active      map[string]bool
	quarantined bool
}

func newReservationPool(budget resourceVector, limits SnapshotLimits) (*reservationPool, error) {
	if _, err := snapshotPaths([]string{"book.adoc"}, limits); err != nil {
		return nil, err
	}
	if budget[resourceSlots] == 0 || budget[resourceSlots] > 32 {
		return nil, ErrInvalid
	}
	demand := parserDemand(limits)
	for dimension, value := range demand {
		if budget[dimension] < value {
			return nil, ErrCapacity
		}
	}
	return &reservationPool{budget: budget, demand: demand, active: map[string]bool{}}, nil
}

// reserve either acquires every dimension or changes none. Comparing to
// remaining capacity before addition prevents unsigned overflow.
func (p *reservationPool) reserve(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !jobIDPattern.MatchString(id) {
		return ErrInvalid
	}
	if p.quarantined {
		return ErrQuarantined
	}
	if p.active[id] {
		return ErrConflict
	}
	for dimension, value := range p.demand {
		if value > p.budget[dimension]-p.used[dimension] {
			return ErrCapacity
		}
	}
	for dimension, value := range p.demand {
		p.used[dimension] += value
	}
	p.active[id] = true
	return nil
}

// settle requires both confirmed execution cleanup and settled output/staging
// accounting. Uncertainty retains the entire reservation and blocks new work.
// Even a later confirmed settlement cannot clear quarantine; the future
// durable manager must record and enforce that separately.
func (p *reservationPool) settle(id string, cleanupProven, storageSettled bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.active[id] {
		return ErrNotFound
	}
	if !cleanupProven || !storageSettled {
		p.quarantined = true
		return ErrQuarantined
	}
	for dimension, value := range p.demand {
		p.used[dimension] -= value
	}
	delete(p.active, id)
	return nil
}

type reservationSnapshot struct {
	Used        resourceVector
	Budget      resourceVector
	Active      int
	Quarantined bool
}

func (p *reservationPool) snapshot() reservationSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return reservationSnapshot{Used: p.used, Budget: p.budget, Active: len(p.active), Quarantined: p.quarantined}
}
