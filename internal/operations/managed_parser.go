package operations

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// parserRegistration binds the exact operator workspace, allowlist, limits
// and profile version to the existing registration contract. The reviewed
// local image ID is independently bound as the toolchain identity.
func parserRegistration(root workspace.Root, p parserProfile, names []string, limits SnapshotLimits, operation string) (string, Registration, error) {
	var empty Registration
	if root == "" || !filepath.IsAbs(string(root)) || !p.valid() || !labelPattern.MatchString(operation) {
		return "", empty, ErrInvalid
	}
	canonical, err := workspace.Open(string(root))
	if err != nil || canonical != root {
		return "", empty, ErrInvalid
	}
	sorted, err := snapshotPaths(names, limits)
	if err != nil {
		return "", empty, err
	}
	found := false
	for _, name := range sorted {
		found = found || name == p.entry
	}
	if !found {
		return "", empty, ErrDenied
	}
	// Version the fixed invocation and allowlist semantics. Future changes
	// must use a different profile version and registration identity.
	plan := struct {
		Version         int                    `json:"version"`
		Entry           string                 `json:"entry"`
		Inputs          []string               `json:"inputs"`
		Limits          SnapshotLimits         `json:"limits"`
		HostEnvelope    bool                   `json:"host_envelope,omitempty"`
		Backend         *backendIdentity       `json:"backend,omitempty"`
		Podman          *podmanScope           `json:"podman,omitempty"`
		PodmanStorage   *podmanStoragePolicy   `json:"podman_storage,omitempty"`
		PodmanAggregate *podmanAggregatePolicy `json:"podman_aggregate,omitempty"`
		PodmanParallel  bool                   `json:"podman_parallel,omitempty"`
		PodmanOwner     bool                   `json:"podman_owner_service,omitempty"`
	}{Version: 1, Entry: p.entry, Inputs: sorted, Limits: limits, HostEnvelope: p.hostEnvelope}
	if p.backend != (backendIdentity{}) {
		plan.Version = 2
		plan.Backend = &p.backend
	}
	if p.backend.Kind == "podman" {
		plan.Version = 3
		plan.Podman = &p.podman
		if p.podmanStorage != (podmanStoragePolicy{}) {
			plan.Version = 4
			plan.PodmanStorage = &p.podmanStorage
		}
		if p.podmanAggregate != (podmanAggregatePolicy{}) {
			plan.Version = 5
			plan.PodmanAggregate = &p.podmanAggregate
		}
		if p.podmanParallel {
			plan.Version = 6
			plan.PodmanParallel = true
		}
		if p.podmanOwner {
			plan.Version = 7
			plan.PodmanOwner = true
		}
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", empty, err
	}
	binding := bytesDigest([]byte("booktool-parser-workspace-v1\x00" + string(root)))
	return binding, Registration{Operation: operation, Capability: Parse,
		PlanSHA256: bytesDigest(raw), ToolchainSHA256: strings.TrimPrefix(p.imageID, "sha256:"),
		BackendKind: p.backend.Kind, RuntimeScope: p.backend.RuntimeScopeSHA256}, nil
}

// managedParser is an internal synchronous parser integration. It owns
// no background worker or transport. The caller must keep the store open
// for the entire lifetime and stop work before closing it.
type managedParser struct {
	mu        sync.Mutex
	store     *durableStore
	root      workspace.Root
	profile   parserProfile
	names     []string
	limits    SnapshotLimits
	operation string
	active    map[string]context.CancelFunc
	stopped   bool
	backend   parserBackend
}

func newManagedParser(s *durableStore, root workspace.Root, p parserProfile, names []string, limits SnapshotLimits, operation string) (*managedParser, error) {
	return newManagedParserWithSlots(s, root, p, names, limits, operation, 1)
}

// Only the internal two-slot acceptance test selects more than one slot.
// Public operator and live sessions retain their existing one-slot profile.
func newManagedParserWithSlots(s *durableStore, root workspace.Root, p parserProfile, names []string, limits SnapshotLimits, operation string, slots int) (*managedParser, error) {
	if s == nil || slots < 1 || slots > 2 {
		return nil, ErrInvalid
	}
	if p.backend.Kind == "podman" && ((slots == 2) != p.podmanParallel || s.cfg.Resources == nil || s.cfg.Storage != nil || s.cfg.Supervisor) {
		return nil, ErrDenied
	}
	binding, registration, err := parserRegistration(root, p, names, limits, operation)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := root.Relative(s.dir); err == nil {
		return nil, ErrInvalid
	}
	if s.cfg.Resources != nil && s.cfg.Resources.Demand != parserDemand(limits) {
		return nil, ErrDenied
	}
	if s.cfg.Storage != nil && (s.cfg.Resources == nil || s.cfg.StorageNodes != storageInputNodes(names)) {
		return nil, ErrDenied
	}
	if slots > 1 && s.cfg.Resources == nil {
		return nil, ErrDenied
	}
	if s.cfg.BindingSHA256 != binding || s.cfg.MaxRunning != slots || s.cfg.Allowed&Parse == 0 ||
		len(s.cfg.Registrations) != 1 || s.cfg.Registrations[0] != registration {
		return nil, ErrDenied
	}
	names, err = snapshotPaths(names, limits)
	if err != nil {
		return nil, err
	}
	var backend parserBackend
	if p.podmanParallel {
		backend = newParallelPodmanBackend(p)
		if backend == nil {
			return nil, ErrBackendUnavailable
		}
	}
	return &managedParser{store: s, root: root, profile: p, names: names, limits: limits, operation: operation, active: map[string]context.CancelFunc{}, backend: backend}, nil
}

func (m *managedParser) admit(ctx context.Context, req StartRequest) (Job, bool, error) {
	return m.admitAfter(ctx, req, nil)
}

func (m *managedParser) admitAfter(ctx context.Context, req StartRequest, dependencies []string) (Job, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !req.valid() {
		return Job{}, false, ErrInvalid
	}
	if req.Operation != m.operation {
		return Job{}, false, ErrDenied
	}
	// Exact replay may succeed even when the current source is unavailable.
	// Passing an empty current identity can only replay, never admit.
	if j, replay, err := m.store.admitAfter(req, "", dependencies); !errors.Is(err, ErrStale) {
		return j, replay, err
	}
	if m.stopped {
		return Job{}, false, ErrQuarantined
	}
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		return Job{}, false, err
	}
	return m.store.admitAfter(req, input.Digest(), dependencies)
}

// A prepared attempt owns its lease until complete returns. The dispatcher
// prepares attempts synchronously in FIFO order, then executes independently.
type preparedAttempt struct {
	job    Job
	parent context.Context
	ctx    context.Context
	cancel context.CancelFunc
}

func (m *managedParser) prepare(ctx context.Context, id string) (preparedAttempt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return preparedAttempt{}, ErrQuarantined
	}
	if err := ctx.Err(); err != nil {
		return preparedAttempt{}, err
	}
	if len(m.active) >= m.store.cfg.MaxRunning {
		return preparedAttempt{}, ErrCapacity
	}
	if err := m.store.holdAttempt(); err != nil {
		if errors.Is(err, ErrQuarantined) {
			m.stopPeers(id)
		}
		return preparedAttempt{}, err
	}
	held := true
	defer func() {
		if held {
			m.store.releaseAttempt()
		}
	}()
	job, err := m.store.Status(id)
	if err != nil {
		if errors.Is(err, ErrQuarantined) {
			m.stopPeers(id)
		}
		return preparedAttempt{}, err
	}
	if job.Operation != m.operation || job.State != Queued {
		return preparedAttempt{}, ErrTransition
	}
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		return preparedAttempt{}, err
	}
	if err := ctx.Err(); err != nil {
		return preparedAttempt{}, err
	}
	job, err = m.store.prepareExecution(id, input.Digest())
	if err != nil {
		if errors.Is(err, ErrQuarantined) {
			m.stopPeers(id)
		}
		return preparedAttempt{}, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.active[id] = cancel
	held = false
	return preparedAttempt{job: job, parent: ctx, ctx: runCtx, cancel: cancel}, nil
}

func (m *managedParser) run(ctx context.Context, id string) (Job, error) {
	attempt, err := m.prepare(ctx, id)
	if err != nil {
		return Job{}, err
	}
	return m.complete(attempt)
}

func (m *managedParser) complete(attempt preparedAttempt) (out Job, errOut error) {
	job := attempt.job
	id := job.ID
	result, runErr := m.execute(attempt.ctx, job)
	attempt.cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	defer func() {
		delete(m.active, id)
		m.store.releaseAttempt()
		if out.State == Interrupted || errors.Is(errOut, ErrQuarantined) {
			m.stopPeers(id)
		}
	}()
	// Serialize terminal publication with cancel admission. A cancellation
	// acknowledged before this point must not publish success.
	latest, err := m.store.Status(id)
	if err != nil {
		return Job{}, errors.Join(ErrQuarantined, err)
	}
	if (attempt.parent.Err() == context.Canceled || m.stopped) && !latest.CancelRequested {
		latest, err = m.store.Cancel(id)
		if err != nil {
			return Job{}, errors.Join(ErrQuarantined, err)
		}
		if runErr == nil {
			runErr = context.Canceled
		}
	}
	if runErr == nil && !latest.CancelRequested {
		fresh, err := CaptureInputs(attempt.parent, m.root, m.names, m.limits)
		if err != nil {
			runErr = err
		} else if fresh.Digest() != job.InputSHA256 {
			runErr = ErrStale
		}
		if runErr == nil {
			done, err := m.store.finishDocument(id, job.InputSHA256, m.profile.entry, m.names, result)
			if err == nil || errors.Is(err, ErrQuarantined) {
				return done, err
			}
			runErr = err
		}
	}
	// Any uncertainty about the attempt or its cleanup is terminal and
	// quarantines future work. Never retry a possibly executed operation.
	done, err := m.store.finish(id, completion{exitCode: -1, cleanupProven: !errors.Is(runErr, ErrQuarantined)})
	if err != nil {
		return Job{}, errors.Join(ErrQuarantined, runErr, err)
	}
	return done, runErr
}

func (m *managedParser) execute(ctx context.Context, job Job) (result parserResult, err error) {
	// The durable running record predates creation of this exact scratch
	// namespace. Never reuse a directory left by a previous owner.
	dir := filepath.Join(m.store.dir, "work-"+job.ID)
	if err := os.Mkdir(dir, 0700); err != nil {
		return parserResult{}, errors.Join(ErrQuarantined, err)
	}
	defer func() {
		// Preserve uncertain attempt scratch for explicit reconciliation.
		if errors.Is(err, ErrQuarantined) {
			result = parserResult{}
			return
		}
		if e := os.RemoveAll(dir); e != nil {
			err = errors.Join(err, ErrQuarantined)
			result = parserResult{}
		}
	}()
	parent, err := workspace.Open(dir)
	if err != nil {
		return parserResult{}, err
	}
	backend := m.backend
	if backend == nil {
		backend = selectedParserBackend(m.profile)
	}
	return runParserAttemptWithBackend(ctx, backend, m.profile, m.root, parent, m.names, m.limits, job.InputSHA256,
		&attemptBinding{jobID: job.ID, binding: job.BindingSHA256, bindDaemon: func(identity string) error {
			return m.store.bindDaemon(job.ID, identity)
		}, recordID: func(containerID string) error {
			_, err := m.store.recordContainer(job.ID, containerID)
			return err
		}})
}

func (m *managedParser) cancelJob(id string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, err := m.store.Cancel(id)
	if errors.Is(err, ErrQuarantined) {
		m.stopPeers("")
	}
	if cancel := m.active[id]; err == nil && j.State == Running && cancel != nil {
		cancel()
	}
	return j, err
}

// stopPeers is called under the manager mutex on uncertain outcomes. All
// other already-reserved attempts receive cancellation even if persistence
// has failed. No new attempt can enter this owner after uncertainty.
func (m *managedParser) stopPeers(except string) {
	m.stopped = true
	for id, cancel := range m.active {
		if id != except {
			_, _ = m.store.Cancel(id)
			cancel()
		}
	}
}
