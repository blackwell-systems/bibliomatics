package operations

// JobEvent is a committed transition, ordered by the durable store revision.
// It intentionally contains no wall-clock timestamp or untrusted log text.
// The state generation and its history are committed atomically together.
type JobEvent struct {
	Revision uint64 `json:"revision"`
	Kind     string `json:"kind"`
}

const maxJobEvents = 7
const maxDurableJobs = 1024

func historyKind(before, after Job) string {
	switch {
	case before.ID == "" && after.State == Queued:
		return "admitted"
	case before.State == Queued && after.State == Running:
		if after.ExecutionName != "" {
			return "prepared"
		}
		return "started"
	case before.State == Running && after.State == Running:
		if before.DaemonSHA256 == "" && after.DaemonSHA256 != "" {
			return "daemon-bound"
		}
		if before.ContainerID == "" && after.ContainerID != "" {
			return "container-recorded"
		}
		if !before.CancelRequested && after.CancelRequested {
			return "cancel-requested"
		}
	case before.State == Interrupted && after.State == Interrupted && before.Recovery == nil && after.Recovery != nil:
		return "reconciled"
	case !before.State.Terminal() && after.State.Terminal():
		return string(after.State)
	}
	return ""
}

// addHistory compares the prior committed ledger with the candidate ledger.
// It runs before serialization and never records a replay or rejected request.
func addHistory(prior, candidate *Ledger, revision uint64) error {
	for id, job := range candidate.jobs {
		var before Job
		if prior != nil {
			before = prior.jobs[id]
		}
		if before.ID != "" && historyKind(before, job) == "" {
			// No transition is valid only if the complete job is unchanged.
			if !equalJob(before, job) {
				return ErrTransition
			}
			continue
		}
		kind := historyKind(before, job)
		if kind == "" || len(job.History) >= maxJobEvents {
			return ErrTransition
		}
		job.History = append(job.History, JobEvent{Revision: revision, Kind: kind})
		if !validHistory(job, revision) {
			return ErrTransition
		}
		candidate.jobs[id] = job
	}
	return nil
}

func validHistory(j Job, revision uint64) bool {
	if len(j.History) == 0 || len(j.History) > maxJobEvents {
		return false
	}
	var state State
	var last uint64
	var prepared, daemon, container, canceled, reconciled bool
	for _, event := range j.History {
		if event.Revision <= last || event.Revision < 2 || event.Revision > revision || (state.Terminal() && event.Kind != "reconciled") {
			return false
		}
		last = event.Revision
		switch event.Kind {
		case "admitted":
			if state != "" {
				return false
			}
			state = Queued
		case "started", "prepared":
			if state != Queued {
				return false
			}
			state, prepared = Running, event.Kind == "prepared"
		case "daemon-bound":
			if state != Running || !prepared || daemon || container {
				return false
			}
			daemon = true
		case "container-recorded":
			if state != Running || !prepared || container {
				return false
			}
			container = true
		case "cancel-requested":
			if state != Running || canceled {
				return false
			}
			canceled = true
		case "succeeded", "failed":
			if state != Running || canceled {
				return false
			}
			state = State(event.Kind)
		case "canceled":
			if state != Queued && (state != Running || !canceled) {
				return false
			}
			state, canceled = Canceled, true
		case "reconciled":
			if state != Interrupted || !container || reconciled || j.Recovery == nil || j.Recovery.Revision != event.Revision {
				return false
			}
			reconciled = true
		case "interrupted":
			if state != Queued && state != Running {
				return false
			}
			state = Interrupted
		default:
			return false
		}
	}
	return state == j.State && prepared == (j.ExecutionName != "") &&
		daemon == (j.DaemonSHA256 != "") && container == (j.ContainerID != "") && canceled == j.CancelRequested && reconciled == (j.Recovery != nil)
}
