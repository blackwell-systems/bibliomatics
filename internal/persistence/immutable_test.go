package persistence

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

type objectFixture struct {
	objects map[string][]byte
	unknown bool
}

func (f *objectFixture) PutAbsent(_ context.Context, key string, raw []byte, digest string) (Outcome, error) {
	if _, ok := f.objects[key]; ok {
		return Refused, ErrConflict
	}
	if objectDigest(raw) != digest {
		return Refused, ErrInvalid
	}
	f.objects[key] = append([]byte(nil), raw...)
	if f.unknown {
		return Unknown, ErrUnknown
	}
	return Committed, nil
}

func (f *objectFixture) Read(_ context.Context, key string, limit int64) ([]byte, error) {
	raw, ok := f.objects[key]
	if !ok {
		return nil, ErrAbsent
	}
	if int64(len(raw)) > limit {
		return nil, ErrInvalid
	}
	return append([]byte(nil), raw...), nil
}

type pointerFixture struct {
	current GenerationPointer
	refuse  bool
	writes  int
}

func (p *pointerFixture) Load(context.Context) (GenerationPointer, error) {
	if p.current.Identity == (Identity{}) {
		return GenerationPointer{}, ErrAbsent
	}
	return p.current, nil
}

func (p *pointerFixture) Replace(_ context.Context, expected Identity, next GenerationPointer) (Outcome, error) {
	p.writes++
	if p.refuse || p.current.Identity != expected {
		return Refused, ErrConflict
	}
	p.current = next
	return Committed, nil
}

func TestImmutableArtifactProtocol(t *testing.T) {
	ctx := context.Background()
	f := &objectFixture{objects: map[string][]byte{}}
	job := strings.Repeat("a", 32)
	raw := []byte("exact result")
	ref, out, err := PublishArtifact(ctx, f, "scope", job, raw)
	if out != Committed || err != nil {
		t.Fatal(out, err)
	}
	if _, out, err := PublishArtifact(ctx, f, "scope", job, []byte("overwrite")); out != Refused || !errors.Is(err, ErrConflict) {
		t.Fatal("overwrite accepted", out, err)
	}
	if got, err := ReadArtifact(ctx, f, "scope", job, ref); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("original changed", err)
	}
	if _, err := ReadArtifact(ctx, f, "other", job, ref); !errors.Is(err, ErrInvalid) {
		t.Fatal("foreign scope accepted", err)
	}
	f.objects[ref.Key][0] ^= 1
	if _, err := ReadArtifact(ctx, f, "scope", job, ref); !errors.Is(err, ErrInvalid) {
		t.Fatal("corrupt object accepted", err)
	}
}

func TestGenerationPointerPublicationOrder(t *testing.T) {
	ctx := context.Background()
	f := &objectFixture{objects: map[string][]byte{}}
	p := &pointerFixture{}
	cfg := strings.Repeat("a", 64)
	first, err := NewGeneration(1, cfg, bytes.Repeat([]byte{0x7a}, MaxGenerationBytes))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := PublishGenerationPointer(ctx, f, p, "scope", Identity{}, first); out != Committed || err != nil {
		t.Fatal(out, err)
	}
	got, err := LoadGenerationPointer(ctx, f, p, "scope")
	if err != nil || got.Identity != first.Identity || !bytes.Equal(got.Bytes, first.Bytes) {
		t.Fatal("wrong generation", err)
	}
	second, err := NewGeneration(2, cfg, []byte("second"))
	if err != nil {
		t.Fatal(err)
	}
	p.refuse = true
	if out, err := PublishGenerationPointer(ctx, f, p, "scope", first.Identity, second); out != Refused || !errors.Is(err, ErrConflict) {
		t.Fatal(out, err)
	}
	if len(f.objects) != 2 || p.current.Identity != first.Identity {
		t.Fatal("orphan was deleted or promoted")
	}
	f.unknown = true
	third, err := NewGeneration(2, cfg, []byte("other second"))
	if err != nil {
		t.Fatal(err)
	}
	writes := p.writes
	if out, err := PublishGenerationPointer(ctx, f, p, "scope", first.Identity, third); out != Unknown || !errors.Is(err, ErrUnknown) || p.writes != writes {
		t.Fatal("uncertain payload reached pointer", out, err)
	}
	delete(f.objects, p.current.Payload.Key)
	if _, err := LoadGenerationPointer(ctx, f, p, "scope"); !errors.Is(err, ErrAbsent) {
		t.Fatal("missing payload accepted", err)
	}
}
