//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestBackendRegistrationCompatibility(t *testing.T) {
	m, cfg := managedFixture(t, "sha256:"+digest("a"))
	legacy := m.profile
	// Exact historical v1 plan encoding must remain unchanged.
	raw, err := json.Marshal(struct {
		Version      int            `json:"version"`
		Entry        string         `json:"entry"`
		Inputs       []string       `json:"inputs"`
		Limits       SnapshotLimits `json:"limits"`
		HostEnvelope bool           `json:"host_envelope,omitempty"`
	}{1, legacy.entry, m.names, m.limits, legacy.hostEnvelope})
	if err != nil || cfg.Registrations[0].PlanSHA256 != bytesDigest(raw) {
		t.Fatal("legacy plan identity changed", err)
	}
	pinned := legacy
	pinned.backend = backendIdentity{Kind: "docker", PolicyVersion: 1, ExecutableSHA256: digest("b"), RuntimeScopeSHA256: digest("c")}
	_, reg, err := parserRegistration(m.root, pinned, m.names, m.limits, m.operation)
	if err != nil || reg.PlanSHA256 == cfg.Registrations[0].PlanSHA256 {
		t.Fatal("explicit backend did not change plan identity", err)
	}
	if _, err := newManagedParser(m.store, m.root, pinned, m.names, m.limits, m.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("pinned profile inherited legacy store authority", err)
	}
	newCfg := cloneConfig(cfg)
	newCfg.Registrations[0] = reg
	if err := m.store.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(m.store.dir, newCfg); err == nil {
		other.Close()
		t.Fatal("legacy store reopened using pinned profile")
	}
	s, err := createStore(filepath.Join(t.TempDir(), "pinned-jobs"), newCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	manager, err := newManagedParser(s, m.root, pinned, m.names, m.limits, m.operation)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []backendIdentity{{}, {Kind: "docker", PolicyVersion: 1, ExecutableSHA256: digest("d"), RuntimeScopeSHA256: digest("c")}, {Kind: "docker", PolicyVersion: 1, ExecutableSHA256: digest("b"), RuntimeScopeSHA256: digest("d")}} {
		p := pinned
		p.backend = change
		if _, err := newManagedParser(s, m.root, p, m.names, m.limits, m.operation); !errors.Is(err, ErrDenied) {
			t.Fatal("changed runtime inherited store authority", err)
		}
	}
	b := selectedParserBackend(pinned)
	job := Job{DaemonSHA256: digest("d")}
	if _, err := b.reconcile(context.Background(), "", job, manager.profile); !errors.Is(err, ErrQuarantined) {
		t.Fatal("wrong runtime scope allowed into reconciliation", err)
	}
}
