package persistence

import "context"

// ResultObject represents a bounded inventory entry in a fixed result scope.
// It conveys no job authority. The core validates all contents and history.
type ResultObject struct {
	JobID string
	Size  int64
}

// ResultStore is an internal, immutable result-only provider boundary.
// Inventory must be complete within limit, or fail; no partial inventories.
// Publication must be create-only and verify exact readback. No deletion.
type ResultStore interface {
	Inventory(ctx context.Context, limit int) ([]ResultObject, error)
	ReadResult(ctx context.Context, jobID string) ([]byte, error)
	PublishResult(ctx context.Context, jobID string, raw []byte) (Outcome, error)
}

// ResultSession is an explicitly selected combined state/result profile.
type ResultSession interface {
	Session
	Results() ResultStore
}
