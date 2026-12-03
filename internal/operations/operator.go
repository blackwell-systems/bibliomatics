package operations

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// OperatorConfig is trusted local launcher configuration, not an agent
// request. The first CLI supports one fixed parser profile per private store.
type OperatorConfig struct {
	Root            string
	Store           string
	ImageID         string
	Entry           string
	Inputs          []string
	AllowParse      bool
	Backend         string
	RuntimeMount    string
	PodmanReport    *PodmanPreflightReport
	postgresBinding string // trusted internal launcher only
	awsBinding      string // trusted internal launcher only
	awsRemoteResults bool // trusted internal launcher only
}

const operatorOperation = "refresh_snapshot"

type operatorBinding struct {
	root    workspace.Root
	dir     string
	profile parserProfile
	names   []string
	limits  SnapshotLimits
	config  Config
}

func bindOperator(c OperatorConfig) (operatorBinding, error) {
	var b operatorBinding
	if runtime.GOOS != "linux" {
		return b, ErrBackendUnavailable
	}
	if !c.AllowParse {
		return b, ErrDenied
	}
	if c.Root == "" || c.Store == "" || !filepath.IsAbs(c.Store) || filepath.Clean(c.Store) != c.Store {
		return b, ErrInvalid
	}
	root, err := workspace.Open(c.Root)
	if err != nil {
		return b, err
	}
	parent, err := workspace.Open(filepath.Dir(c.Store))
	if err != nil || string(parent) != filepath.Dir(c.Store) {
		return b, ErrInvalid
	}
	if _, err := root.Relative(c.Store); err == nil {
		return b, ErrInvalid
	}
	if _, err := workspace.Root(c.Store).Relative(string(root)); err == nil {
		return b, ErrInvalid
	}
	p := parserProfile{imageID: c.ImageID, entry: c.Entry}
	switch c.Backend {
	case "", "docker":
		if c.RuntimeMount != "" || c.PodmanReport != nil {
			return b, ErrInvalid
		}
	case "podman":
		p, err = bindPodmanOperator(c, root)
		if err != nil {
			return b, err
		}
	default:
		return b, ErrInvalid
	}
	if (c.postgresBinding != "" || c.awsBinding != "") && (c.Backend != "" && c.Backend != "docker") {
		return b, ErrDenied
	}
	limits := SnapshotLimits{Files: 1024, FileBytes: 16 << 20, Bytes: 128 << 20}
	names, err := snapshotPaths(c.Inputs, limits)
	if err != nil {
		return b, err
	}
	binding, reg, err := parserRegistration(root, p, names, limits, operatorOperation)
	if err != nil {
		return b, err
	}
	cfg := Config{BindingSHA256: binding, Allowed: Parse, Registrations: []Registration{reg},
		MaxQueued: 1, MaxRunning: 1, MaxRetained: 128, PostgresBinding: c.postgresBinding, AWSBinding: c.awsBinding, AWSRemoteResults: c.awsRemoteResults,
		Resources: &ResourcePolicy{Budget: parserDemand(limits), Demand: parserDemand(limits)}}
	return operatorBinding{root: root, dir: c.Store, profile: p, names: names, limits: limits, config: cfg}, nil
}

type StoreInfo struct {
	SchemaVersion int    `json:"schema_version"`
	Operation     string `json:"operation"`
	InputSHA256   string `json:"input_sha256"`
}

func InitOperator(ctx context.Context, c OperatorConfig) (StoreInfo, error) {
	return initOperatorWithProvider(ctx, c, nil)
}

func initOperatorWithProvider(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory) (StoreInfo, error) {
	return initOperatorWithStorage(ctx, c, factory, false)
}

func initOperatorWithStorage(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory, bounded bool) (StoreInfo, error) {
	b, err := bindOperator(c)
	if err != nil {
		return StoreInfo{}, err
	}
	if err := bindBoundedLocalProvider(&b, c, bounded); err != nil {
		return StoreInfo{}, err
	}
	if b.profile.backend.Kind == "podman" {
		actual, err := InspectPodmanOperator(ctx, PodmanPreflightConfig{Mount: c.RuntimeMount, ImageID: c.ImageID})
		if err != nil {
			return StoreInfo{}, err
		}
		if !samePodmanPreflight(*c.PodmanReport, actual) {
			return StoreInfo{}, ErrDenied
		}
	}
	input, err := CaptureInputs(ctx, b.root, b.names, b.limits)
	if err != nil {
		return StoreInfo{}, err
	}
	s, err := createStoreWithProvider(ctx, b.dir, b.config, factory)
	if err != nil {
		return StoreInfo{}, err
	}
	if err := s.Close(); err != nil {
		return StoreInfo{}, err
	}
	return StoreInfo{SchemaVersion: 1, Operation: operatorOperation, InputSHA256: input.Digest()}, nil
}

// OperatorSession holds the exclusive store lock. Open never creates a
// missing store, and deliberately reconciles abandoned active state before
// accepting requests. It is not a read-only inspection transport.
type OperatorSession struct {
	manager *managedParser
}

func OpenOperator(c OperatorConfig) (*OperatorSession, error) {
	return openOperatorWithProvider(context.Background(), c, nil)
}

func openOperatorWithProvider(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory) (*OperatorSession, error) {
	return openOperatorWithStorage(ctx, c, factory, false)
}

func openOperatorWithStorage(ctx context.Context, c OperatorConfig, factory LocalStateProviderFactory, bounded bool) (*OperatorSession, error) {
	b, err := bindOperator(c)
	if err != nil {
		return nil, err
	}
	if err := bindBoundedLocalProvider(&b, c, bounded); err != nil {
		return nil, err
	}
	s, err := openStoreWithProvider(ctx, b.dir, b.config, factory)
	if err != nil {
		return nil, err
	}
	m, err := newManagedParser(s, b.root, b.profile, b.names, b.limits, operatorOperation)
	if err != nil {
		s.Close()
		return nil, err
	}
	return &OperatorSession{manager: m}, nil
}

func (s *OperatorSession) Close() error { return s.manager.store.Close() }

func (s *OperatorSession) Input(ctx context.Context) (StoreInfo, error) {
	m := s.manager
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		return StoreInfo{}, err
	}
	return StoreInfo{SchemaVersion: 1, Operation: operatorOperation, InputSHA256: input.Digest()}, nil
}

type RunOutcome struct {
	SchemaVersion int  `json:"schema_version"`
	Replay        bool `json:"replay"`
	Job           Job  `json:"job"`
}

// Run admits and executes only a newly admitted job in this foreground
// session. Exact replay returns the durable original, never reruns it.
func (s *OperatorSession) Run(ctx context.Context, input, key string) (RunOutcome, error) {
	if err := ctx.Err(); err != nil {
		return RunOutcome{}, err
	}
	m := s.manager
	req := StartRequest{SchemaVersion: 1, Operation: operatorOperation, InputSHA256: input, Idempotency: key}
	j, replay, err := m.admit(ctx, req)
	if err != nil {
		return RunOutcome{}, err
	}
	out := RunOutcome{SchemaVersion: 1, Replay: replay, Job: j}
	if replay {
		return out, nil
	}
	done, err := m.run(ctx, j.ID)
	if done.ID != "" {
		out.Job = done
	} else if recorded, statusErr := m.store.Status(j.ID); statusErr == nil {
		// No detached work is supported. A pre-start failure must not
		// leave a queued job available for a later automatic execution.
		if recorded.State == Queued {
			canceled, cancelErr := m.cancelJob(j.ID)
			if cancelErr != nil {
				return RunOutcome{}, errors.Join(err, ErrQuarantined, cancelErr)
			}
			recorded = canceled
		}
		out.Job = recorded
	} else {
		return RunOutcome{}, errors.Join(err, ErrQuarantined, statusErr)
	}
	return out, err
}

func (s *OperatorSession) Status(id string) (Job, error) {
	if !jobIDPattern.MatchString(id) {
		return Job{}, ErrInvalid
	}
	return s.manager.store.Status(id)
}

type JobList struct {
	SchemaVersion int    `json:"schema_version"`
	Revision      uint64 `json:"revision"`
	Quarantined   bool   `json:"quarantined"`
	Jobs          []Job  `json:"jobs"`
}

func (s *OperatorSession) List() (JobList, error) {
	return s.manager.store.listJobs()
}

func (s *OperatorSession) Result(ctx context.Context, id string) (ParserInspection, error) {
	if !jobIDPattern.MatchString(id) {
		return ParserInspection{}, ErrInvalid
	}
	return s.manager.inspectResult(ctx, id)
}

func (s *OperatorSession) Reconcile(ctx context.Context, id string) (Job, error) {
	if !jobIDPattern.MatchString(id) {
		return Job{}, ErrInvalid
	}
	if _, err := s.manager.reconcileInterrupted(ctx, id); err != nil {
		return Job{}, err
	}
	return s.manager.store.Status(id)
}
