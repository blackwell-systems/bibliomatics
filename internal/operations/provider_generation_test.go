package operations

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestProviderGenerationCanonicalRoundTrip(t *testing.T) {
	cfg := config(Parse)
	ledger, err := NewLedger(cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := encodeState(snapshotLedger(ledger, configIdentity(cfg), 1))
	if err != nil {
		t.Fatal(err)
	}
	g, err := providerGeneration(raw)
	if err != nil {
		t.Fatal(err)
	}
	reopened, revision, err := restoreProviderGeneration(cfg, g)
	if err != nil || revision != 1 {
		t.Fatal(revision, err)
	}
	again, err := encodeState(snapshotLedger(reopened, configIdentity(cfg), revision))
	if err != nil || !bytes.Equal(raw, again) {
		t.Fatal("canonical state changed", err)
	}
	wrongRevision := g
	wrongRevision.Identity.Revision++
	if _, _, err := restoreProviderGeneration(cfg, wrongRevision); !errors.Is(err, ErrInvalid) {
		t.Fatal("provider revision mismatch accepted", err)
	}
	wrongConfig := g
	wrongConfig.Identity.Config = digest("f")
	if _, _, err := restoreProviderGeneration(cfg, wrongConfig); !errors.Is(err, ErrInvalid) {
		t.Fatal("provider configuration mismatch accepted", err)
	}
	changed := config(Parse)
	changed.Registrations[0].PlanSHA256 = digest("f")
	if _, _, err := restoreProviderGeneration(changed, g); !errors.Is(err, ErrInvalid) {
		t.Fatal("different operator configuration accepted", err)
	}
	g.Bytes[0] ^= 1
	if _, _, err := restoreProviderGeneration(cfg, g); !errors.Is(err, ErrInvalid) {
		t.Fatal("corrupt provider bytes accepted", err)
	}
}

type generationSessionFixture struct {
	g persistence.Generation
}

func (s *generationSessionFixture) Load(context.Context) (persistence.Generation, error) {
	return s.g, nil
}

func (s *generationSessionFixture) CompareAndCommit(_ context.Context, _ persistence.Identity, next persistence.Generation) (persistence.Outcome, error) {
	s.g = next
	return persistence.Committed, nil
}

func (s *generationSessionFixture) Close() error { return nil }

func TestProviderSyncRequiresExactObservedGeneration(t *testing.T) {
	cfg := config(Parse)
	l, err := NewLedger(cfg)
	if err != nil {
		t.Fatal(err)
	}
	makeGeneration := func(rev uint64) persistence.Generation {
		t.Helper()
		raw, err := encodeState(snapshotLedger(l, configIdentity(cfg), rev))
		if err != nil {
			t.Fatal(err)
		}
		g, err := providerGeneration(raw)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	first, next := makeGeneration(1), makeGeneration(2)
	session := &generationSessionFixture{g: first}
	p := &providerStateIO{session: session}
	if _, err := p.load(); err != nil {
		t.Fatal(err)
	}
	if err := p.sync(); err != nil {
		t.Fatal(err)
	}
	session.g = next
	if err := p.sync(); !errors.Is(err, ErrQuarantined) {
		t.Fatal("unexpected generation accepted", err)
	}
	session.g = first
	if _, err := p.load(); err != nil {
		t.Fatal(err)
	}
	expected, err := identifyGeneration(first.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := p.compareAndCommit(expected, next.Bytes, nil); out != commitCommitted || err != nil {
		t.Fatal(out, err)
	}
	if err := p.sync(); err != nil {
		t.Fatal(err)
	}
	session.g = first
	if err := p.sync(); !errors.Is(err, ErrQuarantined) {
		t.Fatal("rollback accepted after commit", err)
	}
}
