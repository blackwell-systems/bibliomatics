//go:build linux

package operations

import (
	"bytes"
	"errors"
	"testing"
)

// The fixture factory deliberately uses the private transaction interface,
// so another implementation can run the same conditional-write cases. The
// hook is local fault injection; network adapters need real outage tests.
func runGenerationConformance(t *testing.T, factory func(*testing.T) stateGenerationIO) {
	t.Helper()
	generation := func(t *testing.T, revision uint64) ([]byte, generationIdentity) {
		t.Helper()
		cfg := config(Parse)
		ledger, err := NewLedger(cfg)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := encodeState(snapshotLedger(ledger, configIdentity(cfg), revision))
		if err != nil {
			t.Fatal(err)
		}
		id, err := identifyGeneration(raw)
		if err != nil {
			t.Fatal(err)
		}
		return raw, id
	}
	t.Run("conditional replacement", func(t *testing.T) {
		store := factory(t)
		first, one := generation(t, 1)
		second, two := generation(t, 2)
		if out, err := store.compareAndCommit(generationIdentity{}, first, nil); out != commitCommitted || err != nil {
			t.Fatal(out, err)
		}
		if out, err := store.compareAndCommit(generationIdentity{}, first, nil); out != commitRefused || !errors.Is(err, ErrConflict) {
			t.Fatal("duplicate initialization", out, err)
		}
		wrong := one
		wrong.digest = digest("f")
		if out, err := store.compareAndCommit(wrong, second, nil); out != commitRefused || !errors.Is(err, ErrConflict) {
			t.Fatal("same revision with different bytes accepted", out, err)
		}
		if raw, err := store.load(); err != nil || !bytes.Equal(raw, first) {
			t.Fatal("refusal changed generation", err)
		}
		if out, err := store.compareAndCommit(one, second, nil); out != commitCommitted || err != nil {
			t.Fatal(out, err)
		}
		if raw, err := store.load(); err != nil || !bytes.Equal(raw, second) {
			t.Fatal("wrong committed bytes", err)
		}
		if out, err := store.compareAndCommit(one, second, nil); out != commitRefused || !errors.Is(err, ErrConflict) {
			t.Fatal("stale revision accepted", out, err)
		}
		if resolveGeneration(one, two, two) != commitCommitted || resolveGeneration(one, two, one) != commitRefused {
			t.Fatal("incorrect exact outcome classification")
		}
		_, foreign := generation(t, 3)
		if resolveGeneration(one, two, foreign) != commitUnknown || resolveGeneration(one, two, generationIdentity{}) != commitUnknown {
			t.Fatal("foreign or missing generation treated as resolved")
		}
	})
	for _, point := range []string{"before-rename", "after-rename", "after-directory-sync"} {
		t.Run(point, func(t *testing.T) {
			store := factory(t)
			first, one := generation(t, 1)
			second, two := generation(t, 2)
			if out, err := store.compareAndCommit(generationIdentity{}, first, nil); out != commitCommitted || err != nil {
				t.Fatal(out, err)
			}
			failure := errors.New("lost acknowledgment")
			out, err := store.compareAndCommit(one, second, func(stage string) error {
				if stage == point {
					return failure
				}
				return nil
			})
			if out != commitUnknown || !errors.Is(err, failure) {
				t.Fatal("uncertain write reported as definite", out, err)
			}
			// Establish a durable observation under exclusive fixture
			// ownership. Never use the observation to rerun an effect.
			if err := store.discardCandidate(); err != nil {
				t.Fatal(err)
			}
			if err := store.sync(); err != nil {
				t.Fatal(err)
			}
			raw, err := store.load()
			if err != nil {
				t.Fatal(err)
			}
			observed, err := identifyGeneration(raw)
			if err != nil {
				t.Fatal(err)
			}
			want := commitCommitted
			if point == "before-rename" {
				want = commitRefused
			}
			if got := resolveGeneration(one, two, observed); got != want {
				t.Fatal("wrong resolved outcome", got, want)
			}
		})
	}
}

func TestFilesystemGenerationConformance(t *testing.T) {
	runGenerationConformance(t, func(t *testing.T) stateGenerationIO {
		return filesystemStateGeneration{dir: t.TempDir()}
	})
}
