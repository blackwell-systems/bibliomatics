package operations

import (
	"sort"
	"strings"
)

// Compare complete sets of full IDs, never prefixes or labels.
func podmanExactInventory(raw string, ids ...string) bool {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !digestPattern.MatchString(id) || want[id] {
			return false
		}
		want[id] = true
	}
	for _, id := range strings.Fields(raw) {
		if !want[id] {
			return false
		}
		delete(want, id)
	}
	return len(want) == 0
}

type podmanRecoveryTarget struct {
	Job     Job
	Present bool
}

// Construct a recovery plan from a validated state generation and full-ID
// inventory. This does not authorize runtime mutation. A caller must hold
// both exclusive leases and verify scope, ownership labels and inventory
// before each mutation. A bound scope without a recorded ID is ambiguous,
// even with an empty listing. Already-reconciled IDs must not reappear.
func podmanRecoveryInventory(cfg Config, state storedState, raw string) ([]podmanRecoveryTarget, error) {
	if !state.Quarantined || len(cfg.Registrations) != 1 || cfg.MaxRunning != 2 || cfg.Resources == nil {
		return nil, ErrQuarantined
	}
	reg := cfg.Registrations[0]
	if reg.BackendKind != "podman" || !reg.valid() {
		return nil, ErrQuarantined
	}
	if _, err := restoreLedger(cfg, state); err != nil {
		return nil, ErrQuarantined
	}
	known := map[string]Job{}
	historical := map[string]bool{}
	for _, row := range state.Jobs {
		j := row.Job
		if j.State == Running || j.State == Queued {
			return nil, ErrQuarantined
		}
		if j.ContainerID != "" {
			if historical[j.ContainerID] {
				return nil, ErrQuarantined
			}
			historical[j.ContainerID] = true
		}
		if j.State != Interrupted || (j.DaemonSHA256 == "" && j.ContainerID == "") {
			continue
		}
		h, err := j.runtimeHandle()
		if err != nil || h.Kind != "podman" || h.ScopeSHA256 != reg.RuntimeScope || j.Reservation == nil {
			return nil, ErrQuarantined
		}
		known[h.ID] = j
	}
	if len(known) > cfg.MaxRunning {
		return nil, ErrQuarantined
	}
	present := map[string]bool{}
	for _, id := range strings.Fields(raw) {
		j, ok := known[id]
		if !ok || present[id] || j.Recovery != nil {
			return nil, ErrQuarantined
		}
		present[id] = true
	}
	out := make([]podmanRecoveryTarget, 0, len(known))
	for id, j := range known {
		out = append(out, podmanRecoveryTarget{Job: copyJob(j), Present: present[id]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Job.ID < out[j].Job.ID })
	return out, nil
}
