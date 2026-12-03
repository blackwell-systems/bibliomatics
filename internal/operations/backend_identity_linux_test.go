//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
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

// Real pinned-profile execution uses the already-reviewed local Docker image.
// The expected scope is observed by the disposable CI operator, not chosen
// by a manuscript or a transport request.
func TestPinnedBackendIntegration(t *testing.T) {
	image := os.Getenv("BOOKTOOL_ISOLATED_PARSER_IMAGE")
	if image == "" {
		t.Skip("requires reviewed local Docker fixture")
	}
	ctx := context.Background()
	executable, err := runtimeExecutableDigest(dockerExecutable)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := daemonIdentity(ctx, dockerCLI{binary: dockerExecutable, config: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"success", "wrong-scope", "wrong-executable"} {
		t.Run(mode, func(t *testing.T) {
			m, cfg := managedFixture(t, image)
			p := m.profile
			p.backend = backendIdentity{Kind: "docker", PolicyVersion: 1, ExecutableSHA256: executable, RuntimeScopeSHA256: scope}
			switch mode {
			case "wrong-scope":
				p.backend.RuntimeScopeSHA256 = strings.Repeat("0", 64)
			case "wrong-executable":
				p.backend.ExecutableSHA256 = strings.Repeat("0", 64)
			}
			_, reg, err := parserRegistration(m.root, p, m.names, m.limits, m.operation)
			if err != nil {
				t.Fatal(err)
			}
			cfg.Registrations[0] = reg
			dir := filepath.Join(t.TempDir(), "pinned")
			s, err := createStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			manager, err := newManagedParser(s, m.root, p, m.names, m.limits, m.operation)
			if err != nil {
				t.Fatal(err)
			}
			input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
			if err != nil {
				t.Fatal(err)
			}
			req := request("pinned-runtime-0001")
			req.InputSHA256 = input.Digest()
			j, replay, err := manager.admit(ctx, req)
			if err != nil || replay || j.BackendKind != "docker" {
				t.Fatal(j, replay, err)
			}
			done, err := manager.run(ctx, j.ID)
			if mode != "success" {
				want := ErrQuarantined
				if mode == "wrong-executable" {
					want = ErrBackendUnavailable
				}
				if !errors.Is(err, want) || done.State == Succeeded || done.ContainerID != "" || done.DaemonSHA256 != "" {
					t.Fatal("wrong runtime created work or reported success", done, err)
				}
				return
			}
			if err != nil || done.State != Succeeded || done.Reservation != nil {
				t.Fatal(done, err)
			}
			handle, err := done.runtimeHandle()
			if err != nil || handle.Kind != "docker" || handle.ScopeSHA256 != scope || handle.ID != done.ContainerID {
				t.Fatal(handle, err)
			}
			first, err := manager.inspectResult(ctx, j.ID)
			if err != nil || first.Status != "current" {
				t.Fatal(first.Status, err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := openStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			prior, replay, err := reopened.Admit(req, "")
			if err != nil || !replay || prior.ID != j.ID {
				t.Fatal(prior, replay, err)
			}
			restored, err := prior.runtimeHandle()
			if err != nil || restored != handle {
				t.Fatal("runtime handle changed across restart", restored, err)
			}
			manager, err = newManagedParser(reopened, m.root, p, m.names, m.limits, m.operation)
			if err != nil {
				t.Fatal(err)
			}
			second, err := manager.inspectResult(ctx, j.ID)
			if err != nil || second.ReceiptSHA256 != first.ReceiptSHA256 {
				t.Fatal("pinned receipt changed", err)
			}
		})
	}
}

func TestPinnedRuntimeStateBinding(t *testing.T) {
	cfg := config(Parse)
	cfg.Registrations[0].BackendKind = "docker"
	cfg.Registrations[0].RuntimeScope = digest("b")
	s, err := createStore(filepath.Join(t.TempDir(), "pinned"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := request("pinned-state-00001")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareExecution(j.ID, req.InputSHA256); err != nil {
		t.Fatal(err)
	}
	rev := s.revision
	if _, err := s.recordContainer(j.ID, digest("c")); !errors.Is(err, ErrTransition) {
		t.Fatal("handle accepted before scope binding", err)
	}
	if err := s.bindDaemon(j.ID, digest("d")); !errors.Is(err, ErrQuarantined) || s.revision != rev {
		t.Fatal("mismatched scope changed durable state", err)
	}
	if err := s.bindDaemon(j.ID, digest("b")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.recordContainer(j.ID, digest("c")); err != nil {
		t.Fatal(err)
	}
	state := snapshotLedger(s.ledger, configIdentity(cfg), s.revision)
	for _, kind := range []string{"", "podman"} {
		changed := state
		changed.Jobs = append([]storedJob(nil), state.Jobs...)
		changed.Jobs[0].Job.BackendKind = kind
		if _, err := restoreLedger(cfg, changed); err == nil {
			t.Fatal("reinterpreted durable runtime kind", kind)
		}
	}
	state.Jobs[0].Job.DaemonSHA256 = digest("d")
	if _, err := restoreLedger(cfg, state); err == nil {
		t.Fatal("reinterpreted durable runtime scope")
	}
}
