// Package operations defines the controlled-verification admission and job
// state contract, bounded input preparation, restricted parser backend and
// internal durable state. It has no execution-enabled transport adapter.
// The ledger alone is an in-memory model; durable state does not itself
// authorize launching work.
package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
)

const MaxStartBytes = 4096

var (
	ErrInvalid     = errors.New("invalid operation request")
	ErrDenied      = errors.New("operation not authorized")
	ErrStale       = errors.New("input identity differs from admitted identity")
	ErrConflict    = errors.New("idempotency key conflicts with prior request")
	ErrCapacity    = errors.New("operation capacity exhausted")
	ErrNotFound    = errors.New("job not found")
	ErrTransition  = errors.New("invalid job state transition")
	ErrQuarantined = errors.New("operation ledger requires operator recovery")
)

type Capability uint8

const (
	Parse Capability = 1 << iota
	Check
	ExecuteExamples
	GenerateIndexes
	Render
	VerifyPDF
)

const allCapabilities = Parse | Check | ExecuteExamples | GenerateIndexes | Render | VerifyPDF

var labelPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type StartRequest struct {
	SchemaVersion int    `json:"schema_version"`
	Operation     string `json:"operation"`
	InputSHA256   string `json:"input_sha256"`
	Idempotency   string `json:"idempotency_key"`
}

func (r StartRequest) valid() bool {
	return r.SchemaVersion == 1 && labelPattern.MatchString(r.Operation) && digestPattern.MatchString(r.InputSHA256) && keyPattern.MatchString(r.Idempotency)
}

// DecodeStart rejects alternate field spellings, duplicates, null, unknown
// fields and trailing JSON. No caller-controlled command or path is accepted.
func DecodeStart(raw []byte) (StartRequest, error) {
	var r StartRequest
	if len(raw) > MaxStartBytes {
		return r, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return r, ErrInvalid
	}
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return StartRequest{}, ErrInvalid
		}
		seen[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return StartRequest{}, ErrInvalid
		}
		switch key {
		case "schema_version":
			err = json.Unmarshal(value, &r.SchemaVersion)
		case "operation":
			err = json.Unmarshal(value, &r.Operation)
		case "input_sha256":
			err = json.Unmarshal(value, &r.InputSHA256)
		case "idempotency_key":
			err = json.Unmarshal(value, &r.Idempotency)
		default:
			return StartRequest{}, ErrInvalid
		}
		if err != nil {
			return StartRequest{}, ErrInvalid
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return StartRequest{}, ErrInvalid
	}
	if err := d.Decode(new(any)); err != io.EOF || !r.valid() {
		return StartRequest{}, ErrInvalid
	}
	return r, nil
}

// Registration is trusted operator metadata, not a runnable command.
// Digests bind the future executor's reviewed plan and toolchain identity.
type Registration struct {
	Operation       string
	Capability      Capability
	PlanSHA256      string
	ToolchainSHA256 string
	BackendKind     string `json:",omitempty"`
	RuntimeScope    string `json:",omitempty"`
}

func (r Registration) valid() bool {
	return validRegisteredRuntime(r.BackendKind, r.RuntimeScope) && labelPattern.MatchString(r.Operation) && r.Capability == Parse && digestPattern.MatchString(r.PlanSHA256) && digestPattern.MatchString(r.ToolchainSHA256)
}

// storageEnvelope is an internal operator-owned filesystem identity and capacity.
type storageEnvelope struct {
	Identity string
	Bytes    uint64
	Inodes   uint64
}

type Config struct {
	BindingSHA256   string
	Allowed         Capability
	Registrations   []Registration
	MaxQueued       int
	MaxRunning      int
	MaxRetained     int
	Resources       *ResourcePolicy  `json:",omitempty"`
	Storage         *storageEnvelope `json:",omitempty"`
	StorageNodes    uint64           `json:",omitempty"`
	Supervisor      bool             `json:",omitempty"`
	SQLiteBounded   bool             `json:",omitempty"`
	PostgresBinding string           `json:",omitempty"`
	AWSBinding      string           `json:",omitempty"`
	AWSRemoteResults bool            `json:",omitempty"`
}
