// Package persistence defines an experimental, storage-only provider contract.
// It is internal to Bibliomatics. It grants no runtime or publication authority.
package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

const MaxGenerationBytes = 8 << 20

var (
	ErrInvalid  = errors.New("invalid persistence generation")
	ErrConflict = errors.New("persistence precondition conflict")
	ErrAbsent   = errors.New("persistence generation absent")
	ErrUnknown  = errors.New("persistence outcome unknown")
	ErrClosed   = errors.New("persistence session closed")
)

type Identity struct {
	Revision uint64
	Config   string
	Digest   string
}

type Generation struct {
	Identity Identity
	Bytes    []byte
}

type Outcome uint8

const (
	Unknown Outcome = iota
	Refused
	Committed
)

// Session is held by a trusted, exclusive local owner. A provider must
// conditionally replace the generation in one durable transaction. A
// successful database operation is never a runtime ownership token.
type Session interface {
	Load(context.Context) (Generation, error)
	CompareAndCommit(context.Context, Identity, Generation) (Outcome, error)
	Close() error
}

func validDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	raw, err := hex.DecodeString(value)
	return err == nil && hex.EncodeToString(raw) == value
}

func NewGeneration(revision uint64, config string, raw []byte) (Generation, error) {
	if len(raw) == 0 || len(raw) > MaxGenerationBytes {
		return Generation{}, ErrInvalid
	}
	sum := sha256.Sum256(raw)
	g := Generation{Identity: Identity{Revision: revision, Config: config, Digest: hex.EncodeToString(sum[:])}, Bytes: append([]byte(nil), raw...)}
	if err := g.Validate(); err != nil {
		return Generation{}, err
	}
	return g, nil
}

// Validate verifies bounded bytes and metadata integrity. It deliberately
// does not interpret the core's canonical ledger encoding; core must
// independently validate the decoded configuration and revision.
func (g Generation) Validate() error {
	if g.Identity.Revision == 0 || !validDigest(g.Identity.Config) || !validDigest(g.Identity.Digest) ||
		len(g.Bytes) == 0 || len(g.Bytes) > MaxGenerationBytes {
		return ErrInvalid
	}
	sum := sha256.Sum256(g.Bytes)
	if hex.EncodeToString(sum[:]) != g.Identity.Digest {
		return ErrInvalid
	}
	return nil
}

func ValidateSuccessor(expected Identity, next Generation) error {
	if err := next.Validate(); err != nil {
		return err
	}
	if expected == (Identity{}) {
		if next.Identity.Revision != 1 {
			return ErrConflict
		}
		return nil
	}
	if expected.Revision == 0 || !validDigest(expected.Config) || !validDigest(expected.Digest) {
		return ErrInvalid
	}
	if expected.Revision == ^uint64(0) || next.Identity.Revision != expected.Revision+1 || next.Identity.Config != expected.Config {
		return ErrConflict
	}
	return nil
}

// Resolve requires a fresh authoritative observation from an exclusively
// owned session, not an asynchronous replica or an inferred timeout.
func Resolve(expected Identity, next Generation, observed Identity) Outcome {
	if ValidateSuccessor(expected, next) != nil {
		return Unknown
	}
	if observed == next.Identity {
		return Committed
	}
	if observed == expected {
		return Refused
	}
	return Unknown
}
