package operations

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sync"
)

type State string

const (
	Queued      State = "queued"
	Running     State = "running"
	Succeeded   State = "succeeded"
	Failed      State = "failed"
	Canceled    State = "canceled"
	Interrupted State = "interrupted"
)

func (s State) Terminal() bool {
	return s == Succeeded || s == Failed || s == Canceled || s == Interrupted
}

type Job struct {
	SchemaVersion   int             `json:"schema_version"`
	ID              string          `json:"id"`
	Operation       string          `json:"operation"`
	BindingSHA256   string          `json:"binding_sha256"`
	PlanSHA256      string          `json:"plan_sha256"`
	ToolchainSHA256 string          `json:"toolchain_sha256"`
	InputSHA256     string          `json:"input_sha256"`
	State           State           `json:"state"`
	CancelRequested bool            `json:"cancel_requested"`
	EvidenceSHA256  string          `json:"evidence_sha256,omitempty"`
	ExitCode        *int            `json:"exit_code,omitempty"`
	ExecutionName   string          `json:"execution_name,omitempty"`
	ContainerID     string          `json:"container_id,omitempty"`
	DaemonSHA256    string          `json:"daemon_sha256,omitempty"`
	History         []JobEvent      `json:"history,omitempty"`
	Recovery        *RecoveryRecord `json:"recovery,omitempty"`
	Reservation     *resourceVector `json:"reservation,omitempty"`
	DependsOn       []string        `json:"depends_on,omitempty"`
	BackendKind     string          `json:"backend_kind,omitempty"`
}

// Ledger is a bounded in-memory state model. No job in this ledger grants
// execution permission. Nothing calls an executor or writes a job to disk.
type Ledger struct {
	mu            sync.Mutex
	binding       string
	allowed       Capability
	registrations map[string]Registration
	jobs          map[string]Job
	keys          map[replayKey]string
	maxQueued     int
	maxRunning    int
	maxRetained   int
	queued        int
	running       int
	quarantined   bool
}

type replayKey struct {
	operation string
	key       string
}

func NewLedger(cfg Config) (*Ledger, error) {
	if !digestPattern.MatchString(cfg.BindingSHA256) || cfg.Allowed&^allCapabilities != 0 ||
		cfg.MaxQueued < 1 || cfg.MaxQueued > 1024 || cfg.MaxRunning < 1 || cfg.MaxRunning > 32 ||
		cfg.MaxRetained < cfg.MaxQueued+cfg.MaxRunning || cfg.MaxRetained > 10000 ||
		len(cfg.Registrations) > 64 {
		return nil, ErrInvalid
	}
	l := &Ledger{
		binding: cfg.BindingSHA256, allowed: cfg.Allowed,
		registrations: map[string]Registration{}, jobs: map[string]Job{}, keys: map[replayKey]string{},
		maxQueued: cfg.MaxQueued, maxRunning: cfg.MaxRunning, maxRetained: cfg.MaxRetained,
	}
	for _, r := range cfg.Registrations {
		if !r.valid() || l.registrations[r.Operation].Operation != "" {
			return nil, ErrInvalid
		}
		l.registrations[r.Operation] = r
	}
	return l, nil
}

func copyJob(j Job) Job {
	j.DependsOn = append([]string(nil), j.DependsOn...)
	if j.Reservation != nil {
		reservation := *j.Reservation
		j.Reservation = &reservation
	}
	j.History = append([]JobEvent(nil), j.History...)
	if j.Recovery != nil {
		recovery := *j.Recovery
		j.Recovery = &recovery
	}
	if j.ExitCode != nil {
		code := *j.ExitCode
		j.ExitCode = &code
	}
	return j
}

// Admit models authorization, replay and bounded admission. currentInput is
// trusted server-side metadata, never a client-provided authorization token.
// Exact replay returns the prior job, even if the source changed since then.
func (l *Ledger) Admit(req StartRequest, currentInput string) (Job, bool, error) {
	return l.admitAfter(req, currentInput, nil)
}

func (l *Ledger) admitAfter(req StartRequest, currentInput string, dependencies []string) (Job, bool, error) {
	ids, err := canonicalDependencies(dependencies)
	if err != nil {
		return Job{}, false, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !req.valid() {
		return Job{}, false, ErrInvalid
	}
	reg, ok := l.registrations[req.Operation]
	if !ok || l.allowed&reg.Capability != reg.Capability {
		return Job{}, false, ErrDenied
	}
	key := replayKey{req.Operation, req.Idempotency}
	if id, ok := l.keys[key]; ok {
		j := l.jobs[id]
		if j.InputSHA256 != req.InputSHA256 || !slices.Equal(j.DependsOn, ids) {
			return Job{}, false, ErrConflict
		}
		return copyJob(j), true, nil
	}
	if l.quarantined {
		return Job{}, false, ErrQuarantined
	}
	if !digestPattern.MatchString(currentInput) || currentInput != req.InputSHA256 {
		return Job{}, false, ErrStale
	}
	if l.queued >= l.maxQueued || len(l.jobs) >= l.maxRetained {
		return Job{}, false, ErrCapacity
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Job{}, false, err
	}
	id := hex.EncodeToString(raw[:])
	if _, exists := l.jobs[id]; exists {
		return Job{}, false, ErrConflict
	}
	j := Job{SchemaVersion: 1, ID: id, Operation: reg.Operation, BindingSHA256: l.binding,
		PlanSHA256: reg.PlanSHA256, ToolchainSHA256: reg.ToolchainSHA256,
		InputSHA256: req.InputSHA256, State: Queued, DependsOn: ids, BackendKind: reg.BackendKind}
	for _, id := range ids {
		p, ok := l.jobs[id]
		if !ok || !sameParserIdentity(j, p) {
			return Job{}, false, ErrDenied
		}
	}
	l.jobs[id], l.keys[key] = j, id
	l.queued++
	return copyJob(j), false, nil
}

func (l *Ledger) Status(id string) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	j, ok := l.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	return copyJob(j), nil
}

// begin is an internal transition for state-model tests. A future executor
// must independently verify its isolation and immutable input preconditions.
func (l *Ledger) begin(id, currentInput string) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	j, ok := l.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	if l.quarantined {
		return Job{}, ErrQuarantined
	}
	if j.State != Queued {
		return Job{}, ErrTransition
	}
	if j.InputSHA256 != currentInput {
		return Job{}, ErrStale
	}
	if err := dependencyState(j, l.jobs); err != nil {
		return Job{}, err
	}
	for _, peer := range l.jobs {
		if peer.State == Running && !compatibleAttempts(l, j, peer) {
			return Job{}, ErrCapacity
		}
	}
	if l.running >= l.maxRunning {
		return Job{}, ErrCapacity
	}
	j.State = Running
	l.queued--
	l.running++
	l.jobs[id] = j
	return copyJob(j), nil
}

// Cancel marks a queued job canceled or records a running cancellation
// request. It does not claim that a running process has stopped.
func (l *Ledger) Cancel(id string) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	j, ok := l.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	if j.State.Terminal() {
		return copyJob(j), nil
	}
	j.CancelRequested = true
	if j.State == Queued {
		j.State = Canceled
		l.queued--
	}
	l.jobs[id] = j
	return copyJob(j), nil
}

// completion is trusted internal executor evidence, never a request type.
type completion struct {
	exitCode       int
	cleanupProven  bool
	evidenceSHA256 string
	inputSHA256    string
}

func (l *Ledger) finish(id string, c completion) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	j, ok := l.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	if j.State != Running || c.exitCode < -1 {
		return Job{}, ErrTransition
	}
	// Uncertain cleanup cannot be reported as canceled or successful.
	switch {
	case !c.cleanupProven:
		j.State = Interrupted
		l.quarantined = true
	case j.CancelRequested:
		j.State = Canceled
	case c.exitCode == 0 && c.inputSHA256 == j.InputSHA256 && digestPattern.MatchString(c.evidenceSHA256):
		j.State = Succeeded
		j.EvidenceSHA256 = c.evidenceSHA256
	default:
		j.State = Failed
	}
	j.ExitCode = &c.exitCode
	if c.cleanupProven {
		j.Reservation = nil
	}
	l.running--
	l.jobs[id] = j
	return copyJob(j), nil
}

// interrupt is the state-model recovery transition. It does not prove
// process cleanup or implement persistence across actual manager restarts.
func (l *Ledger) interrupt() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, j := range l.jobs {
		if j.State == Queued || j.State == Running {
			j.State = Interrupted
			l.jobs[id] = j
		}
	}
	l.queued, l.running = 0, 0
	l.quarantined = true
}

// prepareExecution persists a unique, job-derived container name before the
// daemon can receive a create request. The name is not client input.
func (l *Ledger) prepareExecution(id, input string) (Job, error) {
	j, err := l.begin(id, input)
	if err != nil {
		return Job{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	j.ExecutionName = "booktool-job-" + j.ID
	l.jobs[id] = j
	return copyJob(j), nil
}

func (l *Ledger) recordContainer(id, containerID string) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	j, ok := l.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	if j.State != Running || j.ExecutionName != "booktool-job-"+j.ID ||
		j.ContainerID != "" || !digestPattern.MatchString(containerID) ||
		(j.BackendKind != "" && j.DaemonSHA256 != l.registrations[j.Operation].RuntimeScope) {
		return Job{}, ErrTransition
	}
	j.ContainerID = containerID
	l.jobs[id] = j
	return copyJob(j), nil
}
