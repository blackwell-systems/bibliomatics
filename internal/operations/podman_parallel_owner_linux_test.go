//go:build linux

package operations

import (
	"context"
	"errors"
	"testing"
)

func TestPodmanAttachmentQuarantine(t *testing.T) {
	a, c := digest("a"), digest("c")
	b := &parallelPodmanBackend{
		known:       map[string]attemptBinding{a: {}, c: {}},
		attachments: make(map[string]context.CancelFunc),
	}
	ctx := context.Background()
	attachment, cancel := context.WithCancel(ctx)
	defer cancel()
	launches := 0
	launch := func() (func() ([]byte, error), context.CancelFunc, error) {
		launches++
		return func() ([]byte, error) {
			return []byte("not publishable after poison"), nil
		}, cancel, nil
	}
	wait, err := b.dispatchAttachment(ctx, a, launch)
	if err != nil || launches != 1 {
		t.Fatal("valid dispatch rejected", err)
	}
	b.mu.Lock()
	b.poison()
	b.mu.Unlock()
	if attachment.Err() != context.Canceled {
		t.Fatal("poison did not cancel existing attachment")
	}
	if _, err := b.dispatchAttachment(ctx, c, launch); !errors.Is(err, ErrQuarantined) || launches != 1 {
		t.Fatal("new launch admitted after poison", err)
	}
	if raw, err := wait(); !errors.Is(err, ErrQuarantined) || len(raw) != 0 || len(b.attachments) != 0 {
		t.Fatal("poisoned attachment published bytes or leaked tracking", err)
	}
}

func TestPodmanAttachmentCanceledBeforeDispatch(t *testing.T) {
	id := digest("a")
	b := &parallelPodmanBackend{
		known:       map[string]attemptBinding{id: {}},
		attachments: make(map[string]context.CancelFunc),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := b.dispatchAttachment(ctx, id, func() (func() ([]byte, error), context.CancelFunc, error) {
		t.Fatal("canceled attempt launched")
		return nil, nil, ErrInvalid
	})
	if !errors.Is(err, context.Canceled) || b.poisoned {
		t.Fatal("definite pre-dispatch cancellation mishandled", err)
	}
}
