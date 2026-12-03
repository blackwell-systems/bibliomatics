package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
)

const MaxArtifactBytes = 12 << 20

var keyPart = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// ObjectIO is a trusted provider transport, not an arbitrary URL or client
// path. PutAbsent must use the provider's native create-only precondition.
// Read must be authoritative, bounded by limit, and return ErrAbsent only
// for a definite missing object. No overwrite or delete capability exists.
type ObjectIO interface {
	PutAbsent(ctx context.Context, key string, raw []byte, sha256 string) (Outcome, error)
	Read(ctx context.Context, key string, limit int64) ([]byte, error)
}

type ObjectRef struct {
	Key    string
	Size   int64
	Digest string
}

func objectDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func artifactRef(scope, jobID string, raw []byte) (ObjectRef, error) {
	if !keyPart.MatchString(scope) || len(jobID) != 32 || !isLowerHex(jobID) ||
		len(raw) == 0 || len(raw) > MaxArtifactBytes {
		return ObjectRef{}, ErrInvalid
	}
	return ObjectRef{Key: scope + "/results/" + jobID, Size: int64(len(raw)), Digest: objectDigest(raw)}, nil
}

func isLowerHex(s string) bool {
	raw, err := hex.DecodeString(s)
	return err == nil && hex.EncodeToString(raw) == s
}

// PublishArtifact writes a job-addressed immutable object and verifies the
// actual retrieved bytes before a reference can be used by the core.
// An exact existing object is not a new publication or execution success.
func PublishArtifact(ctx context.Context, io ObjectIO, scope, jobID string, raw []byte) (ObjectRef, Outcome, error) {
	ref, err := artifactRef(scope, jobID, raw)
	if err != nil || io == nil {
		return ObjectRef{}, Refused, ErrInvalid
	}
	return publishObject(ctx, io, ref, raw)
}

func publishObject(ctx context.Context, io ObjectIO, ref ObjectRef, raw []byte) (ObjectRef, Outcome, error) {
	if err := ctx.Err(); err != nil {
		return ObjectRef{}, Refused, err
	}
	out, err := io.PutAbsent(ctx, ref.Key, raw, ref.Digest)
	if out != Committed || err != nil {
		// A refused/unknown write may have an existing equal object, but
		// must be resolved independently; never retry or grant success here.
		if out == Refused {
			return ObjectRef{}, Refused, errors.Join(ErrConflict, err)
		}
		return ObjectRef{}, Unknown, errors.Join(ErrUnknown, err)
	}
	if _, err := readVerified(ctx, io, ref, MaxArtifactBytes); err != nil {
		return ObjectRef{}, Unknown, errors.Join(ErrUnknown, err)
	}
	return ref, Committed, nil
}

func readVerified(ctx context.Context, io ObjectIO, ref ObjectRef, max int64) ([]byte, error) {
	if io == nil || ref.Size <= 0 || ref.Size > max || !validDigest(ref.Digest) {
		return nil, ErrInvalid
	}
	raw, err := io.Read(ctx, ref.Key, ref.Size+1)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != ref.Size || objectDigest(raw) != ref.Digest {
		return nil, ErrInvalid
	}
	return raw, nil
}

// ReadArtifact reconstructs the exact authorized key from the scope/job,
// so a stored reference cannot redirect reads into another namespace.
func ReadArtifact(ctx context.Context, io ObjectIO, scope, jobID string, ref ObjectRef) ([]byte, error) {
	if !keyPart.MatchString(scope) || len(jobID) != 32 || !isLowerHex(jobID) || ref.Key != scope+"/results/"+jobID {
		return nil, ErrInvalid
	}
	return readVerified(ctx, io, ref, MaxArtifactBytes)
}
