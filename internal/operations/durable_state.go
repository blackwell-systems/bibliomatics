package operations

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
)

const maxStateBytes = 8 << 20

var jobIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type storedJob struct {
	Key string `json:"key"`
	Job Job    `json:"job"`
}

type storedState struct {
	SchemaVersion int         `json:"schema_version"`
	ConfigSHA256  string      `json:"config_sha256"`
	Revision      uint64      `json:"revision"`
	Quarantined   bool        `json:"quarantined"`
	Jobs          []storedJob `json:"jobs"`
}

type stateEnvelope struct {
	State  json.RawMessage `json:"state"`
	SHA256 string          `json:"sha256"`
}

func bytesDigest(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

// Configuration changes require an explicitly different store; reopening a
// store never silently expands authority or rebinds an old idempotency key.
func configIdentity(cfg Config) string {
	cfg.Registrations = append([]Registration(nil), cfg.Registrations...)
	sort.Slice(cfg.Registrations, func(i, j int) bool {
		return cfg.Registrations[i].Operation < cfg.Registrations[j].Operation
	})
	raw, _ := json.Marshal(cfg)
	return bytesDigest(raw)
}

func snapshotLedger(l *Ledger, identity string, revision uint64) storedState {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := storedState{SchemaVersion: 2, ConfigSHA256: identity, Revision: revision,
		Quarantined: l.quarantined, Jobs: make([]storedJob, 0, len(l.jobs))}
	for key, id := range l.keys {
		s.Jobs = append(s.Jobs, storedJob{Key: key.key, Job: copyJob(l.jobs[id])})
	}
	sort.Slice(s.Jobs, func(i, j int) bool { return s.Jobs[i].Job.ID < s.Jobs[j].Job.ID })
	return s
}

func restoreLedger(cfg Config, s storedState) (*Ledger, error) {
	l, err := NewLedger(cfg)
	if err != nil {
		return nil, err
	}
	if s.SchemaVersion != 2 || s.ConfigSHA256 != configIdentity(cfg) || s.Revision == 0 ||
		s.Jobs == nil || len(s.Jobs) > cfg.MaxRetained {
		return nil, ErrInvalid
	}
	if cfg.Resources != nil && !cfg.Resources.valid(cfg.MaxRunning) {
		return nil, ErrInvalid
	}
	l.quarantined = s.Quarantined
	last := ""
	engine := ""
	for _, row := range s.Jobs {
		j := row.Job
		r, ok := l.registrations[j.Operation]
		if !ok || l.allowed&r.Capability != r.Capability || !keyPattern.MatchString(row.Key) ||
			!jobIDPattern.MatchString(j.ID) || j.ID <= last || j.SchemaVersion != 1 ||
			j.BindingSHA256 != l.binding || j.PlanSHA256 != r.PlanSHA256 ||
			j.ToolchainSHA256 != r.ToolchainSHA256 || !digestPattern.MatchString(j.InputSHA256) ||
			!runtimeMatchesRegistration(j, r) ||
			!validStoredJob(j, s.Quarantined) || !validHistory(j, s.Revision) {
			return nil, ErrInvalid
		}
		if j.DaemonSHA256 != "" {
			if engine != "" && engine != j.DaemonSHA256 {
				return nil, ErrInvalid
			}
			engine = j.DaemonSHA256
		}
		key := replayKey{operation: j.Operation, key: row.Key}
		if _, exists := l.keys[key]; exists {
			return nil, ErrInvalid
		}
		l.jobs[j.ID], l.keys[key] = copyJob(j), j.ID
		last = j.ID
		switch j.State {
		case Queued:
			l.queued++
		case Running:
			l.running++
		}
	}
	if l.queued > cfg.MaxQueued || l.running > cfg.MaxRunning {
		return nil, ErrInvalid
	}
	if err := validateDependencyGraph(l); err != nil {
		return nil, err
	}
	if _, err := reservedResources(cfg, l.jobs); err != nil {
		return nil, err
	}
	return l, nil
}

func validStoredJob(j Job, quarantined bool) bool {
	if j.BackendKind != "" && j.BackendKind != "docker" && j.BackendKind != "podman" {
		return false
	}
	if j.BackendKind != "" && j.ContainerID != "" && j.DaemonSHA256 == "" {
		return false
	}
	if j.DaemonSHA256 != "" && (!digestPattern.MatchString(j.DaemonSHA256) || j.ExecutionName == "") {
		return false
	}
	if j.Recovery != nil && (j.State != Interrupted || j.Recovery.ContainerID != j.ContainerID || !digestPattern.MatchString(j.ContainerID) || !j.Recovery.Absent || j.Recovery.Revision == 0) {
		return false
	}
	if j.ExecutionName != "" && (j.ExecutionName != "booktool-job-"+j.ID || j.State == Queued) {
		return false
	}
	if j.ContainerID != "" && (j.ExecutionName == "" || !digestPattern.MatchString(j.ContainerID)) {
		return false
	}
	if j.ExitCode != nil && *j.ExitCode < -1 {
		return false
	}
	if j.State != Succeeded && j.EvidenceSHA256 != "" {
		return false
	}
	switch j.State {
	case Queued:
		return j.ExitCode == nil && !j.CancelRequested
	case Running:
		return j.ExitCode == nil
	case Succeeded:
		return j.ExitCode != nil && *j.ExitCode == 0 && !j.CancelRequested && digestPattern.MatchString(j.EvidenceSHA256)
	case Failed:
		return j.ExitCode != nil && !j.CancelRequested
	case Canceled:
		return j.CancelRequested
	case Interrupted:
		return quarantined
	default:
		return false
	}
}

func encodeState(s storedState) ([]byte, error) {
	payload, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(stateEnvelope{State: payload, SHA256: bytesDigest(payload)})
	if err != nil {
		return nil, err
	}
	if len(raw) > maxStateBytes {
		return nil, ErrCapacity
	}
	return raw, nil
}

func decodeState(raw []byte) (storedState, error) {
	var envelope stateEnvelope
	var state storedState
	if len(raw) == 0 || len(raw) > maxStateBytes ||
		json.Unmarshal(raw, &envelope) != nil || bytesDigest(envelope.State) != envelope.SHA256 ||
		json.Unmarshal(envelope.State, &state) != nil {
		return storedState{}, ErrInvalid
	}
	// Only our canonical encoding is supported. This rejects duplicate or
	// unknown fields, alternate spellings, trailing bytes and null coercion.
	canonical, err := encodeState(state)
	if err != nil || !bytes.Equal(raw, canonical) {
		return storedState{}, ErrInvalid
	}
	return state, nil
}
