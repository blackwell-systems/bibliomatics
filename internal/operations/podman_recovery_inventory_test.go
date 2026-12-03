//go:build linux

package operations

import (
	"errors"
	"path/filepath"
	"testing"
)

// Real durable transitions and reopen, but synthetic runtime IDs. This
// contract test does not launch containers or claim live cleanup.
func TestPodmanRecoveryInventory(t *testing.T) {
	for _, ambiguous := range []bool{false, true} {
		name := "complete"
		if ambiguous {
			name = "ambiguous-create"
		}
		t.Run(name, func(t *testing.T) {
			cfg := config(Parse)
			cfg.MaxQueued, cfg.MaxRunning, cfg.MaxRetained = 2, 2, 4
			cfg.Registrations[0].BackendKind = "podman"
			cfg.Registrations[0].RuntimeScope = digest("a")
			budget, limits := reservationFixture(t, 2)
			cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
			dir := filepath.Join(t.TempDir(), "jobs")
			s, err := createStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			var jobs []Job
			for i, key := range []string{"podman-inventory-001", "podman-inventory-002"} {
				req := request(key)
				j, _, err := s.Admit(req, req.InputSHA256)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.prepareExecution(j.ID, req.InputSHA256); err != nil {
					t.Fatal(err)
				}
				if err := s.bindDaemon(j.ID, cfg.Registrations[0].RuntimeScope); err != nil {
					t.Fatal(err)
				}
				if !ambiguous || i == 0 {
					j, err = s.recordContainer(j.ID, digest([]string{"b", "c"}[i]))
					if err != nil {
						t.Fatal(err)
					}
				}
				jobs = append(jobs, j)
			}
			running := snapshotLedger(s.ledger, configIdentity(cfg), s.revision)
			if _, err := podmanRecoveryInventory(cfg, running, ""); !errors.Is(err, ErrQuarantined) {
				t.Fatal("running store granted recovery", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := openStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			state := snapshotLedger(reopened.ledger, configIdentity(cfg), reopened.revision)
			a, b := jobs[0].ContainerID, jobs[1].ContainerID
			if ambiguous {
				for _, raw := range []string{"", a} {
					if _, err := podmanRecoveryInventory(cfg, state, raw); !errors.Is(err, ErrQuarantined) {
						t.Fatal("unrecorded create accepted", err)
					}
				}
				return
			}
			for _, raw := range []string{"", a, b, a + "\n" + b, b + "\n" + a} {
				targets, err := podmanRecoveryInventory(cfg, state, raw)
				if err != nil || len(targets) != 2 {
					t.Fatal("valid interrupted inventory rejected", raw, err)
				}
				for _, target := range targets {
					if target.Job.State != Interrupted || target.Job.Reservation == nil {
						t.Fatal("interruption or reservation lost", target)
					}
					want := raw == target.Job.ContainerID || raw == a+"\n"+b || raw == b+"\n"+a
					if target.Present != want {
						t.Fatal("incorrect presence", target)
					}
				}
			}
			for _, raw := range []string{a + "\n" + a, a[:12], digest("d"), a + "\n" + b + "\n" + digest("d")} {
				if _, err := podmanRecoveryInventory(cfg, state, raw); !errors.Is(err, ErrQuarantined) {
					t.Fatal("unsafe observed inventory accepted", raw, err)
				}
			}
			if err := reopened.recordRecovery(jobs[0].ID, recoveryObservation{ContainerID: a, Removed: true, Absent: true}); err != nil {
				t.Fatal(err)
			}
			state = snapshotLedger(reopened.ledger, configIdentity(cfg), reopened.revision)
			if _, err := podmanRecoveryInventory(cfg, state, a+"\n"+b); !errors.Is(err, ErrQuarantined) {
				t.Fatal("reappearing reconciled ID accepted", err)
			}
			if targets, err := podmanRecoveryInventory(cfg, state, b); err != nil || len(targets) != 2 {
				t.Fatal("remaining exact peer rejected", err)
			}
		})
	}
}
