package evidence

import (
	"context"
	"errors"
	"sync"
)

// ErrReadBudget is an inspection limit, not a stale-evidence finding.
var ErrReadBudget = errors.New("evidence inspection byte budget exhausted")

type budgetKey struct{}

type readBudget struct {
	mu        sync.Mutex
	remaining int64
}

// WithReadBudget shares a byte allowance across nested evidence reads.
// An existing budget is retained, so rechecks cannot reset the allowance.
// The budget covers bytes read via evidence readers, not all process I/O.
func WithReadBudget(ctx context.Context, bytes int64) context.Context {
	if ctx.Value(budgetKey{}) != nil {
		return ctx
	}
	return context.WithValue(ctx, budgetKey{}, &readBudget{remaining: bytes})
}

func (r contextReader) readBudgeted(p []byte) (int, error) {
	b, _ := r.ctx.Value(budgetKey{}).(*readBudget)
	if b == nil {
		return r.r.Read(p)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.remaining <= 0 {
		return 0, ErrReadBudget
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := r.r.Read(p)
	b.remaining -= int64(n)
	return n, err
}
