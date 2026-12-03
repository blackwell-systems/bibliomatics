//go:build linux

package operations

import (
	"errors"
	"path/filepath"
	"testing"
)

func resourceStoreFixture(t *testing.T) (*durableStore, Config) {
	t.Helper()
	cfg := config(Parse)
	budget, limits := reservationFixture(t, uint64(cfg.MaxRunning))
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, cfg
}

func TestDurableResourceReservation(t *testing.T) {
	s, cfg := resourceStoreFixture(t)
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.prepareExecution(j.ID, j.InputSHA256)
	if err != nil || j.Reservation == nil || *j.Reservation != cfg.Resources.Demand {
		t.Fatal(j, err)
	}
	j.Reservation[resourceMemory] = 1
	got, err := s.Status(j.ID)
	if err != nil || *got.Reservation != cfg.Resources.Demand {
		t.Fatal("mutable reservation escaped", got, err)
	}
	if _, err := s.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	got, err = s.Status(j.ID)
	if err != nil || got.Reservation == nil {
		t.Fatal("cancel request released reservation", got, err)
	}
	got, err = s.finish(j.ID, completion{exitCode: -1, cleanupProven: true})
	if err != nil || got.State != Canceled || got.Reservation != nil {
		t.Fatal(got, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err = reopened.Status(j.ID)
	if err != nil || got.Reservation != nil || got.State != Canceled {
		t.Fatal(got, err)
	}
}

func TestDurableResourceRecovery(t *testing.T) {
	s, cfg := resourceStoreFixture(t)
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.prepareExecution(j.ID, j.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.recordContainer(j.ID, digest("c"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Status(j.ID)
	if err != nil || got.State != Interrupted || got.Reservation == nil || *got.Reservation != cfg.Resources.Demand {
		t.Fatal(got, err)
	}
	if err := reopened.recordRecovery(j.ID, recoveryObservation{ContainerID: j.ContainerID, Absent: true}); err != nil {
		t.Fatal(err)
	}
	got, err = reopened.Status(j.ID)
	if err != nil || got.Reservation == nil {
		t.Fatal("observation released uncertain reservation", got, err)
	}
	state := snapshotLedger(reopened.ledger, configIdentity(cfg), reopened.revision)
	state.Jobs[0].Job.Reservation = nil
	if _, err := restoreLedger(cfg, state); !errors.Is(err, ErrInvalid) {
		t.Fatal("missing interrupted charge accepted", err)
	}
}

func TestDurableReservationAggregateCapacity(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxRunning, cfg.MaxRetained = 2, 4
	budget, limits := reservationFixture(t, 2)
	// Two slots are configured, but memory permits only one.
	budget[resourceMemory] = parserDemand(limits)[resourceMemory]
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _, err := s.Admit(request("aaaaaaaaaaaaaaaa"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := s.Admit(request("bbbbbbbbbbbbbbbb"), digest("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareExecution(a.ID, a.InputSHA256); err != nil {
		t.Fatal(err)
	}
	rev := s.revision
	if _, err := s.prepareExecution(b.ID, b.InputSHA256); !errors.Is(err, ErrCapacity) || s.revision != rev {
		t.Fatal("overcommit or partial transition", err)
	}
	if _, err := s.Cancel(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareExecution(b.ID, b.InputSHA256); !errors.Is(err, ErrCapacity) {
		t.Fatal("pending cancellation released resources", err)
	}
	if _, err := s.finish(a.ID, completion{exitCode: -1, cleanupProven: true}); err != nil {
		t.Fatal(err)
	}
	got, err := s.prepareExecution(b.ID, b.InputSHA256)
	if err != nil || got.State != Running || got.Reservation == nil {
		t.Fatal(got, err)
	}
}

func TestDurableReservationTwoAttemptsRecovery(t *testing.T) {
	cfg := config(Parse)
	cfg.MaxRunning, cfg.MaxRetained = 2, 4
	budget, limits := reservationFixture(t, 2)
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, key := range []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"} {
		j, _, err := s.Admit(request(key), digest("a"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.prepareExecution(j.ID, j.InputSHA256); err != nil {
			t.Fatal(err)
		}
	}
	used, err := reservedResources(cfg, s.ledger.jobs)
	if err != nil || used != budget {
		t.Fatal(used, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(s.dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	used, err = reservedResources(cfg, reopened.ledger.jobs)
	if err != nil || used != budget || !reopened.ledger.quarantined {
		t.Fatal(used, err)
	}
	for _, j := range reopened.ledger.jobs {
		if j.State != Interrupted || j.Reservation == nil {
			t.Fatal(j)
		}
	}
}
