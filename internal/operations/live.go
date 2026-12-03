package operations

import (
	"context"
	"errors"
	"sync"
)

// LiveOperator owns one store and a bounded dispatcher. It is an internal application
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
	return startLiveOperator(session), nil
}

// Internal acceptance fixtures can supply a two-slot session. The public
// constructor continues to open the fixed one-slot operator profile.
func startLiveOperator(session *OperatorSession) *LiveOperator {
	ctx, stop := context.WithCancel(context.Background())
	l := &LiveOperator{session: session, ctx: ctx, stop: stop, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go l.worker()
	return l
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
	return l.submitAfter(ctx, req, nil)
}

// submitAfter is internal workflow sequencing, not a transport request.
func (l *LiveOperator) submitAfter(ctx context.Context, req StartRequest, dependencies []string) (Admission, error) {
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
		j, replay, err := l.session.manager.store.admitAfter(req, "", dependencies)
		if err == nil && replay {
			return Admission{SchemaVersion: 1, Replay: true, Job: j}, nil
		}
		if errors.Is(err, ErrConflict) || errors.Is(err, ErrInvalid) || errors.Is(err, ErrDenied) {
			return Admission{}, err
		}
		return Admission{}, ErrQuarantined
	}
	j, replay, err := l.session.manager.admitAfter(ctx, req, dependencies)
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
	j, err := l.session.manager.cancelJob(id)
	if err == nil {
		select {
		case l.wake <- struct{}{}:
		default:
		}
	}
	return j, err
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

type dispatchOutcome struct {
	job Job
	err error
}

// dispatch prepares the oldest queued job synchronously under the admission
// lock. Only the execution phase runs in another goroutine. A temporary
// capacity refusal leaves the head queued until an active attempt settles.
func (l *LiveOperator) dispatch(active int, done chan<- dispatchOutcome) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing || l.failed || l.ctx.Err() != nil {
		return false, nil
	}
	list, err := l.session.List()
	if err != nil {
		return false, err
	}
	if list.Quarantined {
		return false, ErrQuarantined
	}
	for _, j := range list.Jobs {
		if j.State != Queued {
			continue
		}
		attempt, err := l.session.manager.prepare(l.ctx, j.ID)
		if errors.Is(err, errDependencyPending) && active > 0 {
			return false, nil
		}
		if errors.Is(err, ErrCapacity) && active > 0 {
			return false, nil
		}
		if err != nil {
			if errors.Is(err, ErrQuarantined) {
				return false, err
			}
			// The head cannot start (stale input, invalid source, or
			// permanent capacity exhaustion, or a failed dependency). Never silently retry it.
			if _, cancelErr := l.session.manager.cancelJob(j.ID); cancelErr != nil {
				return false, cancelErr
			}
			continue
		}
		go func() {
			job, err := l.session.manager.complete(attempt)
			done <- dispatchOutcome{job: job, err: err}
		}()
		return true, nil
	}
	return false, nil
}

func (l *LiveOperator) stopDispatch(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failed = true
	l.closeErr = errors.Join(l.closeErr, err)
	m := l.session.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopPeers("")
}

func (l *LiveOperator) worker() {
	defer close(l.done)
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.closeErr = errors.Join(l.closeErr, l.cancelQueued(), l.session.Close())
	}()
	slots := l.session.manager.store.cfg.MaxRunning
	completed := make(chan dispatchOutcome, slots)
	active := 0
	stopping := false
	failed := false
	for {
		if !stopping && !failed {
			for active < slots {
				started, err := l.dispatch(active, completed)
				if err != nil {
					l.stopDispatch(err)
					failed = true
					break
				}
				if !started {
					break
				}
				active++
			}
		}
		if stopping && active == 0 {
			return
		}
		// Disable the closed context channel while draining active jobs.
		stop := l.ctx.Done()
		if stopping {
			stop = nil
		}
		select {
		case <-stop:
			stopping = true
		case <-l.wake:
		case outcome := <-completed:
			active--
			if outcome.job.State == Interrupted || errors.Is(outcome.err, ErrQuarantined) || !outcome.job.State.Terminal() {
				l.stopDispatch(errors.Join(ErrQuarantined, outcome.err))
				failed = true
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
