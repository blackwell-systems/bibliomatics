package operations

import (
	"errors"
	"math"
	"testing"
)

// A malformed successor must be rejected before any persistence I/O.
// The in-memory generation and existing file protocol remain unchanged.
func TestStateGenerationSuccessor(t *testing.T) {
	s := &durableStore{revision: 7}
	for _, revision := range []uint64{1, 7, 9} {
		if err := s.persist(nil, revision); !errors.Is(err, ErrConflict) || s.poisoned || s.revision != 7 {
			t.Fatal("non-successor accepted", revision, err)
		}
	}
	s.revision = math.MaxUint64
	if err := s.persist(nil, 0); !errors.Is(err, ErrCapacity) || s.poisoned || s.revision != math.MaxUint64 {
		t.Fatal("revision wrap accepted", err)
	}
}
