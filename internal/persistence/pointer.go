package persistence

import (
	"context"
	"errors"
)

// GenerationPointer is small enough for a native conditional database
// update even when the canonical generation itself is 8 MiB.
type GenerationPointer struct {
	Identity Identity
	Payload  ObjectRef
}

// PointerIO is scoped to a single explicitly provisioned store and
// exclusive owner. Replace must atomically compare the expected identity
// and owner authority using a native provider transaction. Load must be
// authoritative (not an asynchronous replica).
type PointerIO interface {
	Load(context.Context) (GenerationPointer, error)
	Replace(context.Context, Identity, GenerationPointer) (Outcome, error)
}

func payloadRef(scope string, g Generation) (ObjectRef, error) {
	if !keyPart.MatchString(scope) || g.Validate() != nil {
		return ObjectRef{}, ErrInvalid
	}
	return ObjectRef{Key: scope + "/generations/" + g.Identity.Digest, Size: int64(len(g.Bytes)), Digest: g.Identity.Digest}, nil
}

// PublishGenerationPointer publishes verified immutable bytes before a
// conditional pointer update. A failed pointer transaction leaves an
// potential orphan; this layer neither accounts for, deletes nor promotes it.
func PublishGenerationPointer(ctx context.Context, objects ObjectIO, pointers PointerIO, scope string, expected Identity, next Generation) (Outcome, error) {
	if objects == nil || pointers == nil {
		return Refused, ErrInvalid
	}
	if err := ValidateSuccessor(expected, next); err != nil {
		return Refused, err
	}
	ref, err := payloadRef(scope, next)
	if err != nil {
		return Refused, err
	}
	if _, out, err := publishObject(ctx, objects, ref, next.Bytes); out != Committed || err != nil {
		return out, err
	}
	out, err := pointers.Replace(ctx, expected, GenerationPointer{Identity: next.Identity, Payload: ref})
	if out == Committed && err == nil {
		return Committed, nil
	}
	if out == Refused {
		return Refused, errors.Join(ErrConflict, err)
	}
	return Unknown, errors.Join(ErrUnknown, err)
}

func LoadGenerationPointer(ctx context.Context, objects ObjectIO, pointers PointerIO, scope string) (Generation, error) {
	if objects == nil || pointers == nil || !keyPart.MatchString(scope) {
		return Generation{}, ErrInvalid
	}
	p, err := pointers.Load(ctx)
	if err != nil {
		return Generation{}, err
	}
	if p.Payload.Key != scope+"/generations/"+p.Identity.Digest || p.Payload.Digest != p.Identity.Digest {
		return Generation{}, ErrInvalid
	}
	raw, err := readVerified(ctx, objects, p.Payload, MaxGenerationBytes)
	if err != nil {
		return Generation{}, err
	}
	g := Generation{Identity: p.Identity, Bytes: raw}
	if err := g.Validate(); err != nil {
		return Generation{}, err
	}
	return g, nil
}
