package operations

import (
	"bytes"
	"errors"
	"testing"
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
