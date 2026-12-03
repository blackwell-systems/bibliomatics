//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func podmanTwoSlotFixture(root workspace.Root, entry string) (parserProfile, []string, SnapshotLimits, Config, error) {
	p, _, limits, cfg, err := podmanRecoveryFixture(root, os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE"))
	if err != nil {
		return p, nil, limits, cfg, err
	}
	p.entry, p.podmanParallel = entry, true
	names := []string{entry}
	binding, reg, err := parserRegistration(root, p, names, limits, "refresh_snapshot")
	cfg.BindingSHA256, cfg.Registrations = binding, []Registration{reg}
	cfg.MaxRunning, cfg.MaxRetained = 2, 4
	budget := parserDemand(limits)
	for i := range budget {
		budget[i] *= 2
	}
	cfg.Resources = &ResourcePolicy{Budget: budget, Demand: parserDemand(limits)}
	return p, names, limits, cfg, err
}

func podmanParallelManager(t *testing.T, root workspace.Root, entry, dir string) (*managedParser, Config) {
	t.Helper()
	p, names, limits, cfg, err := podmanTwoSlotFixture(root, entry)
	if err != nil {
		t.Fatal(err)
	}
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := newManagedParser(s, root, p, names, limits, "refresh_snapshot"); !errors.Is(err, ErrDenied) {
		t.Fatal("single-slot constructor accepted parallel registration", err)
	}
	m, err := newManagedParserWithSlots(s, root, p, names, limits, "refresh_snapshot", 2)
	if err != nil {
		t.Fatal(err)
	}
	return m, cfg
}

func podmanAdmitPair(t *testing.T, m *managedParser) [2]Job {
	t.Helper()
	input, err := CaptureInputs(context.Background(), m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	var pair [2]Job
	for i, key := range []string{"podman-parallel-0001", "podman-parallel-0002"} {
		req := request(key)
		req.InputSHA256 = input.Digest()
		j, replay, err := m.admit(context.Background(), req)
		if err != nil || replay {
			t.Fatal(j, replay, err)
		}
		pair[i] = j
	}
	return pair
}

func requirePodmanParallelFixture(t *testing.T) {
	t.Helper()
	if os.Getenv("BOOKTOOL_PODMAN_AGGREGATE_CGROUP") == "" || os.Getenv("BOOKTOOL_PODMAN_LIFECYCLE_SCOPE") == "" || os.Getenv("BOOKTOOL_PODMAN_PROBE_IMAGE") == "" {
		t.Skip("requires disposable aggregate Podman fixture")
	}
}

// This deliberately delayed test-only image invokes the actual parser
// script after a delay, allowing overlap before a valid document appears.
func TestPodmanManagedParallel(t *testing.T) {
	requirePodmanParallelFixture(t)
	for _, cancelFirst := range []bool{false, true} {
		name := "two-receipts"
		if cancelFirst {
			name = "cancel-one"
		}
		t.Run(name, func(t *testing.T) {
			root, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(string(root), "delay.adoc"), []byte("= Parallel\n\nVerified.\n"), 0600); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "jobs")
			m, cfg := podmanParallelManager(t, root, "delay.adoc", dir)
			s := m.store
			b := m.backend.(*parallelPodmanBackend).base
			pair := podmanAdmitPair(t, m)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			type outcome struct {
				job Job
				err error
			}
			done := make(chan outcome, 2)
			remaining := 2
			defer func() {
				cancel()
				for remaining > 0 {
					<-done
					remaining--
				}
			}()
			for _, j := range pair {
				go func(id string) {
					job, err := m.run(ctx, id)
					done <- outcome{job, err}
				}(j.ID)
			}
			overlap, stop := context.WithTimeout(ctx, 20*time.Second)
			defer stop()
			for {
				if overlap.Err() != nil {
					t.Fatal("managed overlap not observed")
				}
				select {
				case result := <-done:
					remaining--
					t.Fatal("attempt completed before overlap", result.job, result.err)
				default:
				}
				first, e1 := s.Status(pair[0].ID)
				second, e2 := s.Status(pair[1].ID)
				if e1 == nil && e2 == nil && first.State == Running && second.State == Running &&
					first.Reservation != nil && second.Reservation != nil &&
					first.ContainerID != "" && second.ContainerID != "" {
					raw, err := b.command(overlap, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
					if err == nil && podmanExactInventory(string(raw), first.ContainerID, second.ContainerID) {
						for _, j := range []Job{first, second} {
							payload, monitor, err := observePodmanWorkload(overlap, b, j.ContainerID)
							if err != nil || !podmanAggregateDescendant(b.aggregate.Cgroup, payload.Cgroup) || !podmanAggregateDescendant(b.aggregate.Cgroup, monitor.Cgroup) {
								t.Fatal("managed workload not contained", err)
							}
						}
						break
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
			if err := s.Close(); !errors.Is(err, ErrCapacity) {
				t.Fatal("store ownership released with active jobs", err)
			}
			if err := s.holdRecovery(); !errors.Is(err, ErrCapacity) {
				t.Fatal("recovery admitted during execution", err)
			}
			if other, err := b.lockScope(); !errors.Is(err, ErrCapacity) {
				if other != nil {
					other.Close()
				}
				t.Fatal("scope lease was not exclusive", err)
			}
			if cancelFirst {
				if _, err := m.cancelJob(pair[0].ID); err != nil {
					t.Fatal(err)
				}
			}
			receipts := map[string]string{}
			for remaining > 0 {
				select {
				case result := <-done:
					remaining--
					if result.job.Reservation != nil || errors.Is(result.err, ErrQuarantined) {
						t.Fatal("unconfirmed cleanup", result.job, result.err)
					}
					if cancelFirst && result.job.ID == pair[0].ID {
						if result.job.State != Canceled {
							t.Fatal("wrong canceled state", result.job, result.err)
						}
						continue
					}
					if result.err != nil || result.job.State != Succeeded {
						t.Fatal("peer or parallel parser failed", result.job, result.err)
					}
					receipt, err := m.inspectResult(ctx, result.job.ID)
					if err != nil || receipt.Status != "current" {
						t.Fatal("receipt unavailable", err)
					}
					receipts[result.job.ID] = receipt.ReceiptSHA256
				case <-ctx.Done():
					t.Fatal("parallel terminal outcomes timed out")
				}
			}
			if len(receipts) != 2 && !cancelFirst || len(receipts) != 1 && cancelFirst {
				t.Fatal("wrong receipt count", len(receipts))
			}
			if raw, err := b.list(ctx); err != nil || raw != "" {
				t.Fatal("containers remained", raw, err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := openStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			m, err = newManagedParserWithSlots(reopened, root, m.profile, m.names, m.limits, m.operation, 2)
			if err != nil {
				t.Fatal(err)
			}
			for id, digest := range receipts {
				receipt, err := m.inspectResult(ctx, id)
				if err != nil || receipt.ReceiptSHA256 != digest {
					t.Fatal("parallel receipt changed", err)
				}
			}
			used, err := reservedResources(cfg, reopened.ledger.jobs)
			if err != nil || used != (resourceVector{}) || reopened.ledger.quarantined {
				t.Fatal("confirmed completion retained charges or quarantine", used, err)
			}
		})
	}
}

func TestPodmanParallelCrashHelper(t *testing.T) {
	dir := os.Getenv("BOOKTOOL_PODMAN_PARALLEL_CRASH_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	root, err := workspace.Open(os.Getenv("BOOKTOOL_PODMAN_PARALLEL_CRASH_ROOT"))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := podmanParallelManager(t, root, "cancel.adoc", dir)
	pair := podmanAdmitPair(t, m)
	done := make(chan error, 2)
	for _, j := range pair {
		go func(id string) {
			_, err := m.run(context.Background(), id)
			done <- err
		}(j.ID)
	}
	t.Fatal("parallel crash helper returned before owner death", <-done)
}

func TestPodmanParallelProcessDeath(t *testing.T) {
	requirePodmanParallelFixture(t)
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "cancel.adoc"), []byte("= Parallel death\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "jobs")
	p, names, limits, cfg, err := podmanTwoSlotFixture(root, "cancel.adoc")
	if err != nil {
		t.Fatal(err)
	}
	b := newParallelPodmanBackend(p).(*parallelPodmanBackend).base
	cmd := exec.Command(os.Args[0], "-test.run=^TestPodmanParallelCrashHelper$")
	cmd.Env = append(os.Environ(), "BOOKTOOL_PODMAN_PARALLEL_CRASH_DIR="+dir, "BOOKTOOL_PODMAN_PARALLEL_CRASH_ROOT="+string(root))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	var pair [2]Job
	for {
		if ctx.Err() != nil {
			t.Fatal("two persisted running jobs not observed")
		}
		state, err := readStateFile(filepath.Join(dir, "state.json"))
		if err == nil && len(state.Jobs) == 2 {
			a, c := state.Jobs[0].Job, state.Jobs[1].Job
			if a.State == Running && c.State == Running && a.Reservation != nil && c.Reservation != nil &&
				a.DaemonSHA256 == b.identity && c.DaemonSHA256 == b.identity &&
				digestPattern.MatchString(a.ContainerID) && digestPattern.MatchString(c.ContainerID) {
				raw, err := b.command(ctx, controlLimit, "ps", "--filter", "status=running", "--no-trunc", "--format", "{{.ID}}")
				if err == nil && podmanExactInventory(string(raw), a.ContainerID, c.ContainerID) {
					pair = [2]Job{a, c}
					break
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("owner did not die abruptly")
	}
	s, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParserWithSlots(s, root, p, names, limits, "refresh_snapshot", 2)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := range pair {
		recovered, err := s.Status(j.ID)
		if err != nil || recovered.State != Interrupted || recovered.Reservation == nil || recovered.ContainerID != j.ContainerID {
			t.Fatal("lost durable interrupted handle or charge", recovered, err)
		}
		observation, err := m.reconcileInterrupted(context.Background(), j.ID)
		if err != nil || !observation.Absent || !observation.Removed || observation.ContainerID != j.ContainerID {
			t.Fatal("exact reconciliation failed", observation, err)
		}
		raw, err := b.list(context.Background())
		if err != nil || i == 0 && !podmanExactInventory(raw, pair[1].ContainerID) || i == 1 && raw != "" {
			t.Fatal("recovery changed peer inventory", raw, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "work-"+j.ID)); err != nil {
			t.Fatal("lost interrupted scratch", err)
		}
	}
	used, err := reservedResources(cfg, s.ledger.jobs)
	if err != nil || used != cfg.Resources.Budget || !s.ledger.quarantined {
		t.Fatal("recovery released uncertain reservations", used, err)
	}
	req := request("podman-parallel-new")
	req.InputSHA256 = pair[0].InputSHA256
	if _, _, err := m.admit(context.Background(), req); !errors.Is(err, ErrQuarantined) {
		t.Fatal("fresh execution allowed after recovery", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, j := range pair {
		recovered, err := reopened.Status(j.ID)
		if err != nil || recovered.Recovery == nil || recovered.Reservation == nil || recovered.State != Interrupted {
			t.Fatal("recovery history lost after restart", recovered, err)
		}
	}
}
