package operations

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func reservationFixture(t *testing.T, slots uint64) (resourceVector, SnapshotLimits) {
	t.Helper()
	limits := SnapshotLimits{Files: 2, FileBytes: 1 << 20, Bytes: 2 << 20}
	budget := parserDemand(limits)
	for i := range budget {
		budget[i] *= slots
	}
	return budget, limits
}

func TestReservationEachDimension(t *testing.T) {
	budget, limits := reservationFixture(t, 2)
	for dimension := range budget {
		b := budget
		b[dimension] = parserDemand(limits)[dimension]
		p, err := newReservationPool(b, limits)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.reserve(fmt.Sprintf("%032x", 1)); err != nil {
			t.Fatal(err)
		}
		before := p.snapshot()
		if err := p.reserve(fmt.Sprintf("%032x", 2)); !errors.Is(err, ErrCapacity) {
			t.Fatal("dimension not enforced", dimension, err)
		}
		if p.snapshot() != before {
			t.Fatal("partial reservation", dimension)
		}
	}
}

func TestReservationConcurrentCapacity(t *testing.T) {
	budget, limits := reservationFixture(t, 3)
	p, err := newReservationPool(budget, limits)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	accepted := make(chan string, 64)
	for i := 0; i < cap(accepted); i++ {
		id := fmt.Sprintf("%032x", i+1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.reserve(id); err == nil {
				accepted <- id
			} else if !errors.Is(err, ErrCapacity) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(accepted)
	if got := p.snapshot(); got.Active != 3 || got.Used != budget {
		t.Fatal(got)
	}
	for id := range accepted {
		if err := p.reserve(id); !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate reservation", err)
		}
		if err := p.settle(id, true, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := p.snapshot(); got.Active != 0 || got.Used != (resourceVector{}) {
		t.Fatal(got)
	}
}

func TestReservationUncertainCleanup(t *testing.T) {
	for _, proofs := range [][2]bool{{false, true}, {true, false}, {false, false}} {
		budget, limits := reservationFixture(t, 2)
		p, err := newReservationPool(budget, limits)
		if err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("%032x", 1)
		if err := p.reserve(id); err != nil {
			t.Fatal(err)
		}
		before := p.snapshot()
		if err := p.settle(id, proofs[0], proofs[1]); !errors.Is(err, ErrQuarantined) {
			t.Fatal(err)
		}
		after := p.snapshot()
		if !after.Quarantined || after.Active != 1 || after.Used != before.Used {
			t.Fatal("uncertain settlement freed capacity", after)
		}
		if err := p.reserve(fmt.Sprintf("%032x", 2)); !errors.Is(err, ErrQuarantined) {
			t.Fatal("quarantine did not prevent starts", err)
		}
		if err := p.settle(id, true, true); err != nil {
			t.Fatal(err)
		}
		if got := p.snapshot(); !got.Quarantined || got.Active != 0 {
			t.Fatal("settlement lifted quarantine", got)
		}
	}
}
