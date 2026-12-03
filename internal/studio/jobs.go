package studio

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/service"
)

// The job endpoint has its own launch credential and bounded request slot.
// Neither a read-only token nor an unbound Handler grants job authority.
type jobEndpoint struct {
	token    string
	dispatch func(context.Context, []byte) (service.JobResponse, error)
	active   chan struct{}
}

// NewWithJobs is an internal integration boundary for an explicitly
// authorized launcher. It neither opens nor closes a job owner. The caller
// must supply a service bound to the one existing live owner and supervise
// its lifetime. The existing New constructor remains read-only.
func NewWithJobs(host string, inspection *service.Inspection, jobs *service.JobService) (*Handler, error) {
	if jobs == nil {
		return nil, errors.New("job binding required")
	}
	h, err := New(host, inspection)
	if err != nil {
		return nil, err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	h.jobs = &jobEndpoint{token: hex.EncodeToString(secret[:]), dispatch: jobs.DispatchJobs, active: make(chan struct{}, 1)}
	return h, nil
}

// JobLaunchToken is for a trusted launcher, not an API response or static
// asset. Do not include this credential in logs or inspection URLs.
func (h *Handler) JobLaunchToken() string {
	if h.jobs == nil {
		return ""
	}
	return h.jobs.token
}

func (j *jobEndpoint) serve(w http.ResponseWriter, r *http.Request, host string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("Origin") != "http://"+host || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+j.token)) != 1 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if !strings.EqualFold(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "Unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxJobRequestBytes)
	defer r.Body.Close()
	select {
	case j.active <- struct{}{}:
		defer func() { <-j.active }()
	default:
		writeJobError(w, http.StatusTooManyRequests, service.PublicError{Code: service.ResourceLimit, Message: "Job request capacity exhausted."})
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			writeJobError(w, http.StatusRequestEntityTooLarge, service.PublicError{Code: service.ResourceLimit, Message: "Job request too large."})
		} else {
			writeJobError(w, http.StatusBadRequest, service.PublicError{Code: service.InvalidInput, Message: "Invalid job request."})
		}
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := j.dispatch(ctx, raw)
	if err != nil {
		public := service.DescribeJobError(err)
		status := http.StatusInternalServerError
		switch public.Code {
		case service.InvalidInput:
			status = http.StatusBadRequest
		case service.Denied:
			status = http.StatusForbidden
		case service.Unavailable:
			status = http.StatusNotFound
		case service.Stale, "idempotency_conflict":
			status = http.StatusConflict
		case "quarantined":
			status = http.StatusServiceUnavailable
		case service.Canceled:
			status = http.StatusRequestTimeout
		case service.ResourceLimit:
			status = http.StatusTooManyRequests
		}
		writeJobError(w, status, public)
		return
	}
	b, err := json.Marshal(result)
	if err != nil || len(b) > service.MaxJobResponseBytes {
		writeJobError(w, http.StatusInternalServerError, service.PublicError{Code: service.Internal, Message: "Job response unavailable; inspect durable state before retrying."})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func writeJobError(w http.ResponseWriter, status int, e service.PublicError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(e)
}
