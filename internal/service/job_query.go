package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

const MaxJobRequestBytes = operations.MaxStartBytes + 256
const MaxJobResponseBytes = 128 << 10

// JobRequest uses a separate protocol from publication queries. Start
// embeds the existing exact admission envelope, not an arbitrary command.
type JobRequest struct {
	Action string
	ID     string
	Start  json.RawMessage
}

func DecodeJobRequest(raw []byte) (JobRequest, error) {
	var req JobRequest
	if len(raw) > MaxJobRequestBytes {
		return req, operations.ErrCapacity
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return req, operations.ErrInvalid
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		if err != nil || !ok || seen[key] {
			return JobRequest{}, operations.ErrInvalid
		}
		seen[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return JobRequest{}, operations.ErrInvalid
		}
		switch key {
		case "action":
			err = json.Unmarshal(value, &req.Action)
		case "id":
			err = json.Unmarshal(value, &req.ID)
		case "start":
			req.Start = value
		default:
			return JobRequest{}, operations.ErrInvalid
		}
		if err != nil {
			return JobRequest{}, operations.ErrInvalid
		}
	}
	if t, err := d.Token(); err != nil || t != json.Delim('}') {
		return JobRequest{}, operations.ErrInvalid
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return JobRequest{}, operations.ErrInvalid
	}
	switch req.Action {
	case "input", "list":
		if seen["id"] || seen["start"] {
			return JobRequest{}, operations.ErrInvalid
		}
	case "status", "cancel", "receipt":
		if !sharedJobID.MatchString(req.ID) || seen["start"] {
			return JobRequest{}, operations.ErrInvalid
		}
	case "submit":
		if seen["id"] || !seen["start"] {
			return JobRequest{}, operations.ErrInvalid
		}
		if _, err := operations.DecodeStart(req.Start); err != nil {
			return JobRequest{}, err
		}
	default:
		return JobRequest{}, operations.ErrInvalid
	}
	return req, nil
}

type JobResponse struct {
	SchemaVersion int             `json:"schema_version"`
	Action        string          `json:"action"`
	Payload       json.RawMessage `json:"payload"`
}

// DispatchJobs checks capabilities through the bound service methods. It
// must never be routed through the read-only publication query endpoint.
func (s *JobService) DispatchJobs(ctx context.Context, raw []byte) (JobResponse, error) {
	if err := ctx.Err(); err != nil {
		return JobResponse{}, err
	}
	req, err := DecodeJobRequest(raw)
	if err != nil {
		return JobResponse{}, err
	}
	var payload any
	switch req.Action {
	case "input":
		payload, err = s.Input(ctx)
	case "list":
		payload, err = s.List(ctx)
	case "status":
		payload, err = s.Status(ctx, req.ID)
	case "receipt":
		payload, err = s.Receipt(ctx, req.ID)
	case "submit":
		payload, err = s.Submit(ctx, req.Start)
	case "cancel":
		payload, err = s.Cancel(ctx, req.ID)
	}
	if err != nil {
		return JobResponse{}, err
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return JobResponse{}, err
	}
	if len(b) > MaxJobResponseBytes-256 {
		return JobResponse{}, operations.ErrCapacity
	}
	return JobResponse{SchemaVersion: 1, Action: req.Action, Payload: b}, nil
}

// DescribeJobError never leaks backend errors or local filesystem paths.
// The durable owner can return a conflict or quarantine independently of
// an HTTP status; callers must preserve the operation-specific code.
func DescribeJobError(err error) PublicError {
	switch {
	case errors.Is(err, operations.ErrInvalid):
		return PublicError{Code: InvalidInput, Message: "Invalid job request."}
	case errors.Is(err, operations.ErrDenied):
		return PublicError{Code: Denied, Message: "Job operation is not enabled."}
	case errors.Is(err, operations.ErrNotFound):
		return PublicError{Code: Unavailable, Message: "Job unavailable."}
	case errors.Is(err, operations.ErrStale):
		return PublicError{Code: Stale, Message: "Input identity changed."}
	case errors.Is(err, operations.ErrConflict):
		return PublicError{Code: "idempotency_conflict", Message: "Request conflicts with an existing durable key."}
	case errors.Is(err, operations.ErrCapacity):
		return PublicError{Code: ResourceLimit, Message: "Job or request capacity exhausted."}
	case errors.Is(err, operations.ErrQuarantined):
		return PublicError{Code: "quarantined", Message: "Job owner requires operator recovery."}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return PublicError{Code: Canceled, Message: "Job request canceled; check durable state before retrying."}
	default:
		return PublicError{Code: Internal, Message: "Job request could not be completed."}
	}
}
