//go:build linux

package operations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// One instance belongs to one durable manager. The external flock is
// held from first entry to last cleanup. Mutations are serialized, while
// attachments may overlap. No new attempt may enter a poisoned owner.
type parallelPodmanBackend struct {
	base        podmanParserExperiment
	profile     parserProfile
	mu          sync.Mutex
	lease       *os.File
	active      int
	known       map[string]attemptBinding
	attachments map[string]context.CancelFunc
	poisoned    bool
}

var _ parserBackend = (*parallelPodmanBackend)(nil)

func newParallelPodmanBackend(p parserProfile) parserBackend {
	if !p.valid() || !p.podmanParallel {
		return nil
	}
	return &parallelPodmanBackend{
		base:        podmanParserExperiment{scope: p.podman, executable: p.backend.ExecutableSHA256, identity: p.backend.RuntimeScopeSHA256, storage: p.podmanStorage, aggregate: p.podmanAggregate, owner: p.podmanOwner},
		profile:     p,
		known:       make(map[string]attemptBinding),
		attachments: make(map[string]context.CancelFunc),
	}
}

func (b *parallelPodmanBackend) available() error {
	return b.base.available()
}

// Called only with mu held. Unknown inventory or lost scope poisons the
// owner; do not guess which container can safely be removed.
func (b *parallelPodmanBackend) check(ctx context.Context) error {
	if b.poisoned {
		return ErrQuarantined
	}
	if err := b.base.verifyScope(ctx); err != nil {
		return err
	}
	ids := make([]string, 0, len(b.known))
	for id, attempt := range b.known {
		if err := b.base.verifyOwned(ctx, id, attempt.jobID, attempt.binding, b.profile.imageID); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	raw, err := b.base.list(ctx)
	if err != nil || !podmanExactInventory(raw, ids...) {
		return ErrQuarantined
	}
	return nil
}

func (b *parallelPodmanBackend) enter(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.poisoned {
		return ErrQuarantined
	}
	if b.active >= 2 {
		return ErrCapacity
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.active == 0 {
		lease, err := b.base.lockScope()
		if err != nil {
			return err
		}
		b.lease = lease
	}
	b.active++
	return nil
}

// Caller holds mu. Cancel already-dispatched attachments immediately.
// This fences new CLI dispatches, not the independent runtime itself.
func (b *parallelPodmanBackend) poison() {
	b.poisoned = true
	for _, cancel := range b.attachments {
		cancel()
	}
}

// The launch callback is internal and called under the same mutex as
// poison. It must return promptly after starting the bounded command.
func (b *parallelPodmanBackend) dispatchAttachment(ctx context.Context, id string, launch func() (func() ([]byte, error), context.CancelFunc, error)) (func() ([]byte, error), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.poisoned {
		return nil, ErrQuarantined
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, ok := b.known[id]; !ok || b.attachments[id] != nil {
		b.poison()
		return nil, ErrQuarantined
	}
	wait, cancel, err := launch()
	if err != nil {
		if errors.Is(err, ErrQuarantined) {
			b.poison()
		}
		return nil, err
	}
	b.attachments[id] = cancel
	return func() ([]byte, error) {
		raw, err := wait()
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.attachments, id)
		if b.poisoned {
			return nil, errors.Join(ErrQuarantined, err)
		}
		return raw, err
	}, nil
}

func (b *parallelPodmanBackend) leave(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if errors.Is(err, ErrQuarantined) {
		b.poison()
	}
	b.active--
	if b.active == 0 {
		if len(b.known) != 0 {
			b.poison()
		}
		b.lease.Close()
		b.lease = nil
	}
}

func (b *parallelPodmanBackend) create(ctx context.Context, stage string, attempt *attemptBinding) (id string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	defer func() {
		if errors.Is(err, ErrQuarantined) {
			b.poison()
		}
	}()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := b.check(ctx); err != nil {
		return "", errors.Join(ErrQuarantined, err)
	}
	if err := b.base.verifyStorage(true); err != nil {
		return "", err
	}
	args, err := podmanCreateArgs(b.profile, stage, os.Geteuid(), os.Getegid())
	if err != nil {
		return "", err
	}
	raw, err := b.base.command(ctx, controlLimit, "image", "inspect", "--format", "{{.Id}} {{json .Config}}", b.profile.imageID)
	if err != nil {
		return "", err
	}
	image, config, ok := strings.Cut(strings.TrimSpace(string(raw)), " ")
	if !ok || !validParserImage([]byte("sha256:"+strings.TrimPrefix(image, "sha256:")+" "+config), b.profile.imageID) {
		return "", ErrBackendUnavailable
	}
	if err := b.check(ctx); err != nil {
		return "", errors.Join(ErrQuarantined, err)
	}
	if err := b.base.verifyStorage(true); err != nil {
		return "", err
	}
	if err := attempt.bindDaemon(b.base.identity); err != nil {
		return "", errors.Join(ErrQuarantined, err)
	}
	args = append([]string{"create", "--name", "booktool-job-" + attempt.jobID,
		"--label=org.booktool.job=" + attempt.jobID, "--label=org.booktool.binding=" + attempt.binding}, args[1:]...)
	raw, err = b.base.command(ctx, controlLimit, args...)
	id = strings.TrimSpace(string(raw))
	if err != nil || !digestPattern.MatchString(id) {
		return "", ErrQuarantined
	}
	if _, exists := b.known[id]; exists {
		return "", ErrQuarantined
	}
	b.known[id] = *attempt
	// Persist full ID before any start. On uncertain publication retain
	// the container and scratch; never guess at recovery authority.
	if err := b.check(ctx); err != nil {
		return "", errors.Join(ErrQuarantined, err)
	}
	if err := attempt.recordID(id); err != nil {
		return "", errors.Join(ErrQuarantined, err)
	}
	return id, nil
}

func (b *parallelPodmanBackend) cleanup(id string) (err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	defer func() {
		if err != nil {
			b.poison()
			err = errors.Join(ErrQuarantined, err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, ok := b.known[id]; !ok {
		return ErrQuarantined
	}
	if err := b.check(ctx); err != nil {
		return err
	}
	if _, err := b.base.command(ctx, controlLimit, "rm", "--force", "--volumes", id); err != nil {
		return err
	}
	delete(b.known, id)
	return b.check(ctx)
}

func (b *parallelPodmanBackend) executeStaged(ctx context.Context, p parserProfile, _ workspace.Root, stage string, attempt *attemptBinding, verify func([]byte) error) (result parserResult, err error) {
	if p != b.profile || attempt == nil {
		return parserResult{}, ErrDenied
	}
	if err := b.enter(ctx); err != nil {
		return parserResult{}, err
	}
	defer func() { b.leave(err) }()
	id, err := b.create(ctx, stage, attempt)
	if err != nil {
		return parserResult{}, err
	}
	defer func() {
		if e := b.cleanup(id); e != nil {
			err = errors.Join(err, e)
			result = parserResult{}
		}
	}()
	wait, err := b.dispatchAttachment(ctx, id, func() (func() ([]byte, error), context.CancelFunc, error) {
		if err := b.check(ctx); err != nil {
			return nil, nil, errors.Join(ErrQuarantined, err)
		}
		return startPodmanProbe(ctx, b.base.scope, "/run/user/"+strconv.Itoa(os.Geteuid()),
			append(podmanLocalArgs(b.base.scope), "start", "--attach", id), parserOutputLimit)
	})
	if err != nil {
		return parserResult{}, err
	}
	raw, err := wait()
	if err != nil {
		if errors.Is(err, ErrQuarantined) {
			return parserResult{}, err
		}
		if ctx.Err() != nil {
			return parserResult{}, ctx.Err()
		}
		if errors.Is(err, ErrCapacity) {
			return parserResult{}, err
		}
		return parserResult{}, fmt.Errorf("%w: Podman attachment failed", ErrParserOutput)
	}
	if err := b.base.confirmExit(ctx, id); err != nil {
		return parserResult{}, err
	}
	if err := verify(raw); err != nil {
		return parserResult{}, err
	}
	return parserResult{Document: raw}, nil
}

func (*parallelPodmanBackend) reconcile(context.Context, string, Job, parserProfile) (recoveryObservation, error) {
	// A single job is insufficient authority for multi-job reconciliation.
	return recoveryObservation{}, ErrQuarantined
}

// The manager holds the durable recovery lease and has no active attempts.
// Revalidate the complete inventory and every present target before mutation;
// afterwards require exactly the previously observed peer IDs to remain.
func reconcileParallelPodman(ctx context.Context, p parserProfile, cfg Config, state storedState, jobID string) (recoveryObservation, error) {
	owner, ok := newParallelPodmanBackend(p).(*parallelPodmanBackend)
	if !ok {
		return recoveryObservation{}, ErrQuarantined
	}
	b := owner.base
	lock, err := b.lockScope()
	if err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	defer lock.Close()
	if err := b.verifyScope(ctx); err != nil {
		return recoveryObservation{}, err
	}
	raw, err := b.list(ctx)
	if err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	targets, err := podmanRecoveryInventory(cfg, state, raw)
	if err != nil {
		return recoveryObservation{}, err
	}
	var selected podmanRecoveryTarget
	var peers []string
	for _, target := range targets {
		j := target.Job
		if j.DaemonSHA256 != b.identity || p.imageID != "sha256:"+j.ToolchainSHA256 {
			return recoveryObservation{}, ErrQuarantined
		}
		if target.Present {
			if err := b.verifyOwned(ctx, j.ContainerID, j.ID, j.BindingSHA256, p.imageID); err != nil {
				return recoveryObservation{}, err
			}
		}
		if j.ID == jobID {
			selected = target
		} else if target.Present {
			peers = append(peers, j.ContainerID)
		}
	}
	if selected.Job.ID != jobID || !digestPattern.MatchString(selected.Job.ContainerID) {
		return recoveryObservation{}, ErrQuarantined
	}
	current, err := b.list(ctx)
	if err != nil || !podmanExactInventory(current, strings.Fields(raw)...) {
		return recoveryObservation{}, ErrQuarantined
	}
	if selected.Present {
		if _, err := b.command(ctx, controlLimit, "rm", "--force", "--volumes", selected.Job.ContainerID); err != nil {
			return recoveryObservation{}, errors.Join(ErrQuarantined, err)
		}
	}
	current, err = b.list(ctx)
	if err != nil || !podmanExactInventory(current, peers...) {
		return recoveryObservation{}, ErrQuarantined
	}
	if err := b.verifyScope(ctx); err != nil {
		return recoveryObservation{}, err
	}
	return recoveryObservation{ContainerID: selected.Job.ContainerID, Removed: selected.Present, Absent: true}, nil
}
