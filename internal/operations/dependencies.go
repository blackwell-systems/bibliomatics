package operations

import (
	"errors"
	"slices"
	"sort"
)

const maxDependencies = 8

var (
	errDependencyPending = errors.New("operation dependency pending")
	errDependencyFailed  = errors.New("operation dependency did not succeed")
)

// The initial graph allows edges only to existing jobs with the same
// immutable parser identity. Existing-only admission makes cycles
// impossible without a graph search. No caller can modify an admitted edge.
func canonicalDependencies(ids []string) ([]string, error) {
	if len(ids) > maxDependencies {
		return nil, ErrCapacity
	}
	out := append([]string(nil), ids...)
	sort.Strings(out)
	for i, id := range out {
		if !jobIDPattern.MatchString(id) || (i > 0 && id == out[i-1]) {
			return nil, ErrInvalid
		}
	}
	return out, nil
}

func sameParserIdentity(a, b Job) bool {
	return a.Operation == b.Operation && a.BindingSHA256 == b.BindingSHA256 &&
		a.PlanSHA256 == b.PlanSHA256 && a.ToolchainSHA256 == b.ToolchainSHA256 &&
		a.InputSHA256 == b.InputSHA256
}

// Only identical registered read-only parser profiles on identical input
// identities may overlap. No generic compatibility inference from names,
// paths or a client assertion is permitted.
func compatibleAttempts(l *Ledger, a, b Job) bool {
	ar, aok := l.registrations[a.Operation]
	br, bok := l.registrations[b.Operation]
	return aok && bok && ar.Capability == Parse && br.Capability == Parse &&
		sameParserIdentity(a, b)
}

func dependencyState(j Job, jobs map[string]Job) error {
	pending := false
	for _, id := range j.DependsOn {
		p, ok := jobs[id]
		if !ok || !sameParserIdentity(j, p) {
			return ErrInvalid
		}
		if p.State == Succeeded {
			continue
		}
		if p.State.Terminal() {
			return errDependencyFailed
		}
		pending = true
	}
	if pending {
		return errDependencyPending
	}
	return nil
}

func validateDependencyGraph(l *Ledger) error {
	for _, j := range l.jobs {
		ids, err := canonicalDependencies(j.DependsOn)
		if err != nil || !slices.Equal(ids, j.DependsOn) {
			return ErrInvalid
		}
		for _, id := range ids {
			p, ok := l.jobs[id]
			if !ok || !sameParserIdentity(j, p) || p.History[0].Revision >= j.History[0].Revision {
				return ErrInvalid
			}
			// Every started dependent must follow a durable successful
			// predecessor, including when the dependent later failed.
			if len(j.History) > 1 && (j.History[1].Kind == "started" || j.History[1].Kind == "prepared") {
				if p.State != Succeeded || p.History[len(p.History)-1].Revision >= j.History[1].Revision {
					return ErrInvalid
				}
			}
		}
		if j.State == Running {
			for _, peer := range l.jobs {
				if peer.ID != j.ID && peer.State == Running && !compatibleAttempts(l, j, peer) {
					return ErrInvalid
				}
			}
		}
	}
	return nil
}
