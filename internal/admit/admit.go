// Package admit starts concurrent verification work under host memory
// pressure (#54): the first task always runs, so work progresses without
// adding memory use, and a second or later concurrent task starts only at or
// below a configured pressure level, never at critical pressure. Without a
// pressure signal, tasks run one at a time.
package admit

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/cache"
)

// Poll is how often a waiting task reads the pressure again.
var Poll = 200 * time.Millisecond

// Slots admits tasks. Configure the exported fields before the first
// Acquire; a Slots must not be copied after use.
type Slots struct {
	// AdmitAt is the highest pressure at which a second or later
	// concurrent task starts (normal or warning).
	AdmitAt cache.PressureLevel
	// Pressure reads host memory pressure (nil: the host's signal).
	Pressure cache.PressureSource
	// Logs receives waits (nil: nowhere), prefixed with Name and naming
	// each task with the noun Task ("range", "gate"; default "task").
	Logs io.Writer
	Name string
	Task string

	mu       sync.Mutex
	running  int
	peak     int
	noSignal bool
	logged   time.Time
	waited   time.Duration
}

// Acquire waits until the task may start, or returns the context's error.
func (s *Slots) Acquire(ctx context.Context) error {
	began := time.Now()
	waited := false
	defer func() {
		if waited {
			s.mu.Lock()
			s.waited += time.Since(began)
			s.mu.Unlock()
		}
	}()
	for {
		s.mu.Lock()
		admit := s.running == 0
		var level cache.PressureLevel
		if !admit && !s.noSignal {
			source := s.Pressure
			if source == nil {
				source = cache.HostPressure{}
			}
			var err error
			if level, err = source.Pressure(); err != nil {
				if s.Logs != nil {
					fmt.Fprintf(s.Logs, "%s: no host memory pressure signal (%v); running one %s at a time\n", s.Name, err, s.task())
				}
				s.noSignal = true
			} else {
				admit = level <= s.AdmitAt && level < cache.PressureCritical
			}
		}
		if admit {
			s.running++
			s.peak = max(s.peak, s.running)
			s.mu.Unlock()
			return nil
		}
		waited = true
		if s.Logs != nil && !s.noSignal && (s.logged.IsZero() || time.Since(s.logged) >= cache.AdmissionLogEvery) {
			fmt.Fprintf(s.Logs, "%s: memory admission: a %s waits at %s pressure (admits at %s)\n", s.Name, s.task(), level, s.AdmitAt)
			s.logged = time.Now()
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(Poll):
		}
	}
}

// Release ends a task started by Acquire.
func (s *Slots) Release() {
	s.mu.Lock()
	s.running--
	s.mu.Unlock()
}

// Peak is the most tasks that ran at once.
func (s *Slots) Peak() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peak
}

// Waited is the total time tasks spent waiting for admission.
func (s *Slots) Waited() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waited
}

func (s *Slots) task() string {
	if s.Task == "" {
		return "task"
	}
	return s.Task
}
