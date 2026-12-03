package operations

import (
	"context"
	"errors"
	"sync"
)

// LiveOperator owns one store and one worker. It is an internal application
// boundary for future adapters, not a server or transport authorization.
// The operator must close it before exiting; no detached worker is created.
type LiveOperator struct {
	mu       sync.Mutex
	session  *OperatorSession
	ctx      context.Context
	stop     context.CancelFunc
	wake     chan struct{}
	done     chan struct{}
	closing  bool
	failed   bool
	closeErr error
}

func OpenLiveOperator(c OperatorConfig) (*LiveOperator, error) {
	session, err := OpenOperator(c)
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancel(context.Background())
	l := &LiveOperator{session: session, ctx: ctx, stop: stop, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go l.worker()
	return l, nil
}

type Admission struct {
	SchemaVersion int  `json:"schema_version"`
	Replay        bool `json:"replay"`
	Job           Job  `json:"job"`
}

// Submit commits admission before waking the worker. Cancellation of the
// request context after admission cannot cancel an accepted job. A caller
// must use the separately authorized Cancel operation for that purpose.
func (l *LiveOperator) Submit(ctx context.Context, req StartRequest) (Admission, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return Admission{}, ErrQuarantined
	}
	if err := ctx.Err(); err != nil {
		return Admission{}, err
	}
	if l.failed {
		// A stopped scheduler may still replay an existing durable key.
		// Empty current input cannot authorize a fresh admission.
		j, replay, err := l.session.manager.store.Admit(req, "")
		if err == nil && replay {
			return Admission{SchemaVersion: 1, Replay: true, Job: j}, nil
		}
		if errors.Is(err, ErrConflict) || errors.Is(err, ErrInvalid) || errors.Is(err, ErrDenied) {
			return Admission{}, err
		}
		return Admission{}, ErrQuarantined
	}
	j, replay, err := l.session.manager.admit(ctx, req)
	if err != nil {
		return Admission{}, err
	}
	if !replay {
		select {
		case l.wake <- struct{}{}:
		default:
		}
	}
	return Admission{SchemaVersion: 1, Replay: replay, Job: j}, nil
}

func (l *LiveOperator) Status(id string) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return Job{}, ErrQuarantined
	}
	return l.session.Status(id)
}

func (l *LiveOperator) List() (JobList, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return JobList{}, ErrQuarantined
	}
	return l.session.List()
}

func (l *LiveOperator) Input(ctx context.Context) (StoreInfo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return StoreInfo{}, ErrQuarantined
	}
	return l.session.Input(ctx)
}

func (l *LiveOperator) Result(ctx context.Context, id string) (ParserInspection, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return ParserInspection{}, ErrQuarantined
	}
	return l.session.Result(ctx, id)
}

func (l *LiveOperator) Cancel(id string) (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return Job{}, ErrQuarantined
	}
	if !jobIDPattern.MatchString(id) {
		return Job{}, ErrInvalid
	}
	return l.session.manager.cancelJob(id)
}

// next selects the earliest durable queued job, never a transport-supplied
// ordering. The single worker and existing attempt lease enforce one slot.
func (l *LiveOperator) next() (Job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing || l.failed {
		return Job{}, ErrQuarantined
	}
	list, err := l.session.List()
	if err != nil {
		return Job{}, err
	}
	if list.Quarantined {
		return Job{}, ErrQuarantined
	}
	for _, j := range list.Jobs {
		if j.State == Queued {
			return j, nil
		}
	}
	return Job{}, nil
}

// cancelQueued never retries a job left queued by a stale input or by
// shutdown. It does not pretend that any active execution has stopped.
func (l *LiveOperator) cancelQueued() error {
	list, err := l.session.List()
	if err != nil {
		return err
	}
	for _, j := range list.Jobs {
		if j.State == Queued {
			if _, err := l.session.manager.cancelJob(j.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *LiveOperator) worker() {
	defer close(l.done)
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.closeErr = errors.Join(l.closeErr, l.cancelQueued(), l.session.Close())
	}()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.wake:
		}
		for l.ctx.Err() == nil {
			j, err := l.next()
			if err != nil {
				l.mu.Lock()
				l.failed = true
				l.mu.Unlock()
				// Keep the exclusive owner available for status and
				// explicit shutdown; do not dispatch more work.
				<-l.ctx.Done()
				return
			}
			if j.ID == "" {
				break
			}
			_, runErr := l.session.manager.run(l.ctx, j.ID)
			recorded, statusErr := l.session.Status(j.ID)
			if statusErr == nil && recorded.State == Queued {
				_, statusErr = l.session.manager.cancelJob(j.ID)
			}
			if statusErr != nil || errors.Is(runErr, ErrQuarantined) || recorded.State == Interrupted {
				l.mu.Lock()
				l.failed = true
				l.mu.Unlock()
				<-l.ctx.Done()
				return
			}
		}
	}
}

// Close rejects further submissions, signals the active attempt, drains
// queued jobs to canceled, waits for cleanup, then releases store ownership.
// Concurrent Close callers wait for the same worker and terminal result.
func (l *LiveOperator) Close() error {
	l.mu.Lock()
	if !l.closing {
		l.closing = true
		l.stop()
	}
	l.mu.Unlock()
	<-l.done
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closeErr
}
