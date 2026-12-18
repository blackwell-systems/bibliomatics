package units

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
)

// assembled is one appearance's assembly and the outcome of its checks.
type assembled struct {
	partial, method string
	sheet           *UnitRecord
	sheetPDF        string
	assembly        *AssemblyReport
	tags            *TagReport
	gates           map[string]string
	seconds         map[string]float64
	// failed is the first failed check (as opposed to an error), in check
	// order, and failedGate its gate.
	failed     error
	failedGate string
	t0         time.Time
	mu         sync.Mutex
}

// step records when one step of the assembly or its checks ended, in
// seconds since the assembly started.
func (a *assembled) step(k string) {
	a.mu.Lock()
	a.seconds[k] = time.Since(a.t0).Seconds()
	a.mu.Unlock()
}

// fail records a failed gate; the first one is the appearance's failure.
func (a *assembled) fail(gate string, err error) {
	a.gates[gate] = "failed: " + err.Error()
	if a.failed == nil {
		a.failed, a.failedGate = err, gate
	}
}

// settleAssemblies decides the outcome of every appearance's assembly: the
// first error (in appearance order) fails the build as an error; otherwise
// the first appearance whose checks failed, the primary first, fails it
// (its index; -1 when every appearance passed).
func settleAssemblies(built []*assembled, errs []error) (int, error) {
	for ai := range built {
		if errs[ai] != nil {
			return -1, errs[ai]
		}
		if built[ai] == nil {
			return -1, fmt.Errorf("appearance %d was not assembled", ai)
		}
	}
	for ai, a := range built {
		if a.failed != nil {
			return ai, nil
		}
	}
	return -1, nil
}

// publishOutputs moves every appearance's checked partial output into
// place, or, when the build failed, removes every partial output so that
// no appearance is published.
func publishOutputs(partials, outs []string, failure error) error {
	if failure != nil {
		for _, p := range partials {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	for i := range partials {
		if err := os.Rename(partials[i], outs[i]); err != nil {
			return err
		}
	}
	return nil
}

// assemblySlots admits appearance assemblies: at most limit at once and,
// when memory sensitive, a second or later concurrent one only under normal
// host memory pressure (one assembly may always run, so the build
// progresses without adding concurrent memory use).
type assemblySlots struct {
	mu        sync.Mutex
	running   int
	limit     int
	sensitive bool
	pressure  cache.PressureSource
	poll      time.Duration
	timeout   time.Duration
}

func newAssemblySlots(limit int, sensitive bool, pressure cache.PressureSource) *assemblySlots {
	if pressure == nil {
		pressure = cache.HostPressure{}
	}
	return &assemblySlots{limit: max(1, limit), sensitive: sensitive, pressure: pressure,
		poll: 200 * time.Millisecond, timeout: 30 * time.Minute}
}

// acquire waits for a slot, failing when the context ends, the host
// offers no pressure signal to a memory-sensitive build, or pressure stays
// above normal for the admission timeout.
func (s *assemblySlots) acquire(ctx context.Context) error {
	deadline := time.Now().Add(s.timeout)
	for {
		s.mu.Lock()
		if s.running < s.limit {
			admit := s.running == 0 || !s.sensitive
			if !admit {
				level, err := s.pressure.Pressure()
				if err != nil {
					s.mu.Unlock()
					return fmt.Errorf("assembly memory admission: %w", err)
				}
				admit = level == cache.PressureNormal
			}
			if admit {
				s.running++
				s.mu.Unlock()
				return nil
			}
		}
		s.mu.Unlock()
		if time.Now().After(deadline) {
			return fmt.Errorf("assembly memory admission: no slot under normal memory pressure within %s", s.timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.poll):
		}
	}
}

func (s *assemblySlots) release() {
	s.mu.Lock()
	s.running--
	s.mu.Unlock()
}
