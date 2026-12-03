package service

import (
	"context"
	"errors"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
)

type Code string

const (
	InvalidInput  Code = "invalid_input"
	Denied        Code = "denied"
	Unavailable   Code = "unavailable"
	Stale         Code = "stale_snapshot"
	Canceled      Code = "canceled"
	ResourceLimit Code = "resource_limit"
	Internal      Code = "infrastructure_error"
)

var ErrRequestLimit = errors.New("inspection request exceeds byte limit")
var ErrResponseLimit = errors.New("inspection response exceeds byte limit")

var ErrUnavailable = errors.New("requested inspection data unavailable")
var ErrEditionMismatch = errors.New("receipt edition does not match operator binding")

// ErrorCode maps errors without exposing filesystem paths to an adapter.
func ErrorCode(err error) Code {
	switch {
	case errors.Is(err, ErrInvalidPage):
		return InvalidInput
	case errors.Is(err, ErrCapabilityDenied):
		return Denied
	case errors.Is(err, ErrUnavailable), errors.Is(err, evidence.ErrArtifactMissing):
		return Unavailable
	case errors.Is(err, ErrStaleCursor), errors.Is(err, ErrEditionMismatch), errors.Is(err, evidence.ErrArtifactChanged):
		return Stale
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return Canceled
	case errors.Is(err, evidence.ErrReadBudget), errors.Is(err, ErrResponseLimit), errors.Is(err, ErrRequestLimit), errors.Is(err, evidence.ErrFileLimit):
		return ResourceLimit
	default:
		return Internal
	}
}

// PublicError is safe for transport diagnostics; local underlying errors may
// include absolute workspace paths. Manuscript text remains untrusted data.
type PublicError struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func DescribeError(err error) PublicError {
	code := ErrorCode(err)
	messages := map[Code]string{
		InvalidInput:  "Invalid inspection request.",
		Denied:        "Operation is not enabled.",
		Unavailable:   "Requested inspection data is unavailable.",
		Stale:         "Snapshot identity changed or differs from the binding.",
		Canceled:      "Inspection canceled.",
		ResourceLimit: "Inspection exceeded a resource limit.",
		Internal:      "Inspection could not be completed.",
	}
	return PublicError{Code: code, Message: messages[code]}
}
