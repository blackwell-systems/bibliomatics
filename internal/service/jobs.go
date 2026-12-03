package service

import (
	"context"
	"regexp"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

// JobCapability is intentionally disjoint from inspection Capability.
// A read-only inspection binding never grants job admission or cancellation.
type JobCapability uint8

const (
	InspectJobs JobCapability = 1 << iota
	SubmitParserJob
	CancelParserJob
	ReadParserReceipt
)

const AllJobCapabilities = InspectJobs | SubmitParserJob | CancelParserJob | ReadParserReceipt

const maxSharedJobs = 128

var sharedJobID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var sharedJobDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

// jobOwner is not an execution backend. It is the single existing live owner
// shared by trusted adapters. Only tests substitute a fake.
type jobOwner interface {
	Input(context.Context) (operations.StoreInfo, error)
	List() (operations.JobList, error)
	Status(string) (operations.Job, error)
	Submit(context.Context, operations.StartRequest) (operations.Admission, error)
	Cancel(string) (operations.Job, error)
	Result(context.Context, string) (operations.ParserInspection, error)
}

var _ jobOwner = (*operations.LiveOperator)(nil)

// JobService does not open, close or own the scheduler. A trusted launcher
// must bind all adapters to the same already-open owner and drain it on exit.
// Permissions are for one operator-owned store, not per-tenant isolation.
type JobService struct {
	owner   jobOwner
	allowed JobCapability
}

func BindJobs(owner *operations.LiveOperator, allowed JobCapability) (*JobService, error) {
	if owner == nil {
		return nil, operations.ErrDenied
	}
	return bindJobs(owner, allowed)
}

func bindJobs(owner jobOwner, allowed JobCapability) (*JobService, error) {
	if owner == nil || allowed == 0 || allowed&^AllJobCapabilities != 0 {
		return nil, operations.ErrDenied
	}
	return &JobService{owner: owner, allowed: allowed}, nil
}

func (s *JobService) require(ctx context.Context, capability JobCapability) error {
	if s == nil || s.owner == nil || s.allowed&capability != capability {
		return operations.ErrDenied
	}
	return ctx.Err()
}

// JobView exposes committed state, not process identifiers, host paths,
// recovery records, command arguments or raw output.
type JobView struct {
	ID              string           `json:"id"`
	Operation       string           `json:"operation"`
	InputSHA256     string           `json:"input_sha256"`
	State           operations.State `json:"state"`
	CancelRequested bool             `json:"cancel_requested"`
	LastRevision    uint64           `json:"last_revision"`
}

func jobView(j operations.Job) JobView {
	r := JobView{ID: j.ID, Operation: j.Operation, InputSHA256: j.InputSHA256, State: j.State, CancelRequested: j.CancelRequested}
	if len(j.History) > 0 {
		r.LastRevision = j.History[len(j.History)-1].Revision
	}
	return r
}

type JobListView struct {
	SchemaVersion int       `json:"schema_version"`
	Revision      uint64    `json:"revision"`
	Quarantined   bool      `json:"quarantined"`
	Jobs          []JobView `json:"jobs"`
}

type JobAdmissionView struct {
	SchemaVersion int     `json:"schema_version"`
	Replay        bool    `json:"replay"`
	Job           JobView `json:"job"`
}

type ParserReceiptView struct {
	SchemaVersion  int    `json:"schema_version"`
	Status         string `json:"status"`
	JobID          string `json:"job_id"`
	Scope          string `json:"scope"`
	ReceiptSHA256  string `json:"receipt_sha256,omitempty"`
	InputSHA256    string `json:"input_sha256,omitempty"`
	DocumentSHA256 string `json:"document_sha256,omitempty"`
	CommitRevision uint64 `json:"commit_revision,omitempty"`
}

func (s *JobService) Input(ctx context.Context) (operations.StoreInfo, error) {
	if err := s.require(ctx, InspectJobs); err != nil {
		return operations.StoreInfo{}, err
	}
	r, err := s.owner.Input(ctx)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return operations.StoreInfo{}, err
	}
	return r, nil
}

func (s *JobService) List(ctx context.Context) (JobListView, error) {
	if err := s.require(ctx, InspectJobs); err != nil {
		return JobListView{}, err
	}
	r, err := s.owner.List()
	if err != nil {
		return JobListView{}, err
	}
	if len(r.Jobs) > maxSharedJobs {
		return JobListView{}, operations.ErrCapacity
	}
	out := JobListView{SchemaVersion: 1, Revision: r.Revision, Quarantined: r.Quarantined, Jobs: []JobView{}}
	for _, j := range r.Jobs {
		out.Jobs = append(out.Jobs, jobView(j))
	}
	if err := ctx.Err(); err != nil {
		return JobListView{}, err
	}
	return out, nil
}

func (s *JobService) Status(ctx context.Context, id string) (JobView, error) {
	if err := s.require(ctx, InspectJobs); err != nil {
		return JobView{}, err
	}
	if !sharedJobID.MatchString(id) {
		return JobView{}, operations.ErrInvalid
	}
	j, err := s.owner.Status(id)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return JobView{}, err
	}
	return jobView(j), nil
}

// Submit accepts the existing strict parser admission envelope only. The
// owner checks current input and durable idempotency; no arbitrary profile,
// command, dependency, filesystem path or backend is supplied by the client.
func (s *JobService) Submit(ctx context.Context, raw []byte) (JobAdmissionView, error) {
	if err := s.require(ctx, SubmitParserJob); err != nil {
		return JobAdmissionView{}, err
	}
	req, err := operations.DecodeStart(raw)
	if err != nil {
		return JobAdmissionView{}, err
	}
	if req.Operation != "refresh_snapshot" {
		return JobAdmissionView{}, operations.ErrDenied
	}
	r, err := s.owner.Submit(ctx, req)
	if err != nil {
		return JobAdmissionView{}, err
	}
	// Admission may have committed as the client disconnected. Never replace
	// an acknowledged durable admission with a post-commit context error.
	return JobAdmissionView{SchemaVersion: 1, Replay: r.Replay, Job: jobView(r.Job)}, nil
}

func (s *JobService) Cancel(ctx context.Context, id string) (JobView, error) {
	if err := s.require(ctx, CancelParserJob); err != nil {
		return JobView{}, err
	}
	if !sharedJobID.MatchString(id) {
		return JobView{}, operations.ErrInvalid
	}
	j, err := s.owner.Cancel(id)
	if err != nil {
		return JobView{}, err
	}
	// A running cancellation request is not a terminal canceled state.
	return jobView(j), nil
}

// Receipt exposes metadata only. A managed parser receipt must never be
// confused with a full publication evidence receipt or release approval.
func (s *JobService) Receipt(ctx context.Context, id string) (ParserReceiptView, error) {
	if err := s.require(ctx, ReadParserReceipt); err != nil {
		return ParserReceiptView{}, err
	}
	if !sharedJobID.MatchString(id) {
		return ParserReceiptView{}, operations.ErrInvalid
	}
	r, err := s.owner.Result(ctx, id)
	if err != nil {
		return ParserReceiptView{}, err
	}
	out := ParserReceiptView{SchemaVersion: 1, Status: r.Status, JobID: id, Scope: "controlled-parser-only"}
	switch r.Status {
	case "current":
		if r.JobID != id || r.Receipt == nil || r.Receipt.Scope != out.Scope || r.Receipt.JobID != id ||
			!sharedJobDigest.MatchString(r.ReceiptSHA256) || !sharedJobDigest.MatchString(r.Receipt.InputSHA256) ||
			!sharedJobDigest.MatchString(r.Receipt.DocumentSHA256) {
			return ParserReceiptView{}, operations.ErrInvalid
		}
		out.ReceiptSHA256 = r.ReceiptSHA256
		out.InputSHA256 = r.Receipt.InputSHA256
		out.DocumentSHA256 = r.Receipt.DocumentSHA256
		out.CommitRevision = r.Receipt.CommitRevision
	case "stale", "unavailable":
	default:
		return ParserReceiptView{}, operations.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return ParserReceiptView{}, err
	}
	return out, nil
}
