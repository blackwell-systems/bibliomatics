//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Experimental local rootless backend. Internal single-slot registration
// only; the operator exclusively owns this scope. No public selection,
// aggregate host envelope or whole-host storage claim.
type podmanParserExperiment struct {
	scope      podmanScope
	executable string
	identity   string
	storage    podmanStoragePolicy
	aggregate  podmanAggregatePolicy
	owner      bool
}

var _ parserBackend = podmanParserExperiment{}

func selectPodmanBackend(p parserProfile) parserBackend {
	if !p.validBackendScope() || p.backend.Kind != "podman" || p.podmanParallel {
		return nil
	}
	return podmanParserExperiment{scope: p.podman, executable: p.backend.ExecutableSHA256, identity: p.backend.RuntimeScopeSHA256, storage: p.podmanStorage, aggregate: p.podmanAggregate, owner: p.podmanOwner}
}

func (b podmanParserExperiment) available() error {
	if err := b.verifyOwner(); err != nil {
		return err
	}
	if !b.scope.valid(os.Geteuid()) || !digestPattern.MatchString(b.identity) {
		return ErrBackendUnavailable
	}
	return verifyRuntimeExecutable(podmanExecutable, b.executable)
}

func (b podmanParserExperiment) verifyScope(ctx context.Context) error {
	if err := b.verifyOwner(); err != nil {
		return err
	}
	if err := b.verifyAggregate(); err != nil {
		return err
	}
	if err := b.verifyStorage(false); err != nil {
		return err
	}
	actual, err := observePodmanScope(ctx, b.scope, b.executable)
	if err != nil || actual != b.identity {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}

func (b podmanParserExperiment) command(ctx context.Context, limit int, args ...string) ([]byte, error) {
	if err := b.verifyOwner(); err != nil {
		return nil, err
	}
	return podmanProbe(ctx, b.scope, "/run/user/"+strconv.Itoa(os.Geteuid()), append(podmanLocalArgs(b.scope), args...), limit)
}

// Podman keep-id maps the nonroot host owner to the same container UID/GID
// so the private staged 0600 files are readable without changing ownership.
func podmanCreateArgs(p parserProfile, stage string, uid, gid int) ([]string, error) {
	if !p.valid() || (p.backend != (backendIdentity{}) && p.backend.Kind != "podman") || p.hostEnvelope ||
		!filepath.IsAbs(stage) || strings.ContainsAny(stage, ",\r\n\x00") || uid <= 0 || gid <= 0 {
		return nil, ErrInvalid
	}
	args := []string{
		"create", "--pull=never", "--network=none", "--ipc=none", "--pid=private",
		"--userns=keep-id", "--user", strconv.Itoa(uid) + ":" + strconv.Itoa(gid),
		"--read-only", "--read-only-tmpfs=false", "--image-volume=ignore",
		"--cap-drop=ALL", "--security-opt=no-new-privileges", "--cgroupns=private",
		"--memory=256m", "--memory-swap=256m", "--cpus=1", "--pids-limit=64",
		"--ulimit=nofile=256:256", "--ulimit=core=0:0", "--ulimit=fsize=16777216:16777216",
		"--tmpfs=/tmp:rw,noexec,nosuid,nodev,size=16m,mode=1777",
		"--log-driver=none", "--restart=no", "--no-healthcheck",
		"--label=org.booktool.restricted-parser=true",
		"--mount", "type=bind,source=" + stage + ",destination=/input,ro,bind-nonrecursive",
		"--workdir=/input", "--env=HOME=/tmp", "--env=TMPDIR=/tmp",
		"--entrypoint=/usr/local/bin/ruby", p.imageID,
		"/opt/booktool/asciidoc_ast.rb", "/input", p.entry,
	}
	if p.podmanAggregate != (podmanAggregatePolicy{}) {
		args = append([]string{"create", "--cgroups=enabled", "--cgroup-parent=" + podmanAggregateSlice}, args[1:]...)
	}
	return args, nil
}

func (b podmanParserExperiment) list(ctx context.Context) (string, error) {
	raw, err := b.command(ctx, controlLimit, "ps", "-a", "--no-trunc", "--format", "{{.ID}}")
	return strings.TrimSpace(string(raw)), err
}

// The exclusive disposable scope must contain exactly this container, or
// cleanup is uncertain. Never remove by broad labels or by partial ID.
func (b podmanParserExperiment) remove(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if !digestPattern.MatchString(id) {
		return ErrQuarantined
	}
	if err := b.verifyScope(ctx); err != nil {
		return err
	}
	if current, err := b.list(ctx); err != nil || current != id {
		return ErrQuarantined
	}
	if _, err := b.command(ctx, controlLimit, "rm", "--force", "--volumes", id); err != nil {
		return errors.Join(ErrQuarantined, err)
	}
	if current, err := b.list(ctx); err != nil || current != "" {
		return ErrQuarantined
	}
	return b.verifyScope(ctx)
}

// Serialize cooperating experimental owners of the same private scope.
// Keep the lock inode in place across attempts. This does not establish
// exclusive ownership against an unrelated Podman client or host mutation.
func (b podmanParserExperiment) lockScope() (*os.File, error) {
	if !b.scope.valid(os.Geteuid()) {
		return nil, ErrBackendUnavailable
	}
	path := filepath.Join(b.scope.Home, ".bibliomatics-scope.lock")
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	f := os.NewFile(uintptr(fd), path)
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 {
		f.Close()
		return nil, ErrBackendUnavailable
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(sys.Uid) != os.Geteuid() || sys.Nlink != 1 {
		f.Close()
		return nil, ErrBackendUnavailable
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrCapacity
		}
		return nil, ErrBackendUnavailable
	}
	return f, nil
}

func (b podmanParserExperiment) executeStaged(ctx context.Context, p parserProfile, _ workspace.Root, stage string, attempt *attemptBinding, verify func([]byte) error) (result parserResult, err error) {
	if p.podmanParallel {
		return parserResult{}, ErrDenied
	}
	if attempt != nil {
		if p.backend.Kind != "podman" || p.backend.ExecutableSHA256 != b.executable ||
			p.backend.RuntimeScopeSHA256 != b.identity || p.podman != b.scope || p.podmanStorage != b.storage || p.podmanAggregate != b.aggregate || p.podmanOwner != b.owner {
			return parserResult{}, ErrDenied
		}
	} else if p.backend != (backendIdentity{}) {
		return parserResult{}, ErrDenied
	}
	if err := b.verifyAggregate(); err != nil {
		return parserResult{}, err
	}
	if err := b.verifyStorage(false); err != nil {
		return parserResult{}, err
	}
	lock, err := b.lockScope()
	if err != nil {
		return parserResult{}, err
	}
	defer lock.Close()
	if err := b.verifyStorage(true); err != nil {
		return parserResult{}, err
	}
	args, err := podmanCreateArgs(p, stage, os.Geteuid(), os.Getegid())
	if err != nil {
		return parserResult{}, err
	}
	if err := b.verifyScope(ctx); err != nil {
		return parserResult{}, err
	}
	if current, err := b.list(ctx); err != nil || current != "" {
		return parserResult{}, ErrQuarantined
	}
	raw, err := b.command(ctx, controlLimit, "image", "inspect", "--format", "{{.Id}} {{json .Config}}", p.imageID)
	if err != nil {
		return parserResult{}, fmt.Errorf("%w: local Podman image inspection", ErrBackendUnavailable)
	}
	id, config, ok := strings.Cut(strings.TrimSpace(string(raw)), " ")
	if !ok || !validParserImage([]byte("sha256:"+strings.TrimPrefix(id, "sha256:")+" "+config), p.imageID) {
		return parserResult{}, fmt.Errorf("%w: Podman image identity or volumes", ErrBackendUnavailable)
	}
	if err := b.verifyScope(ctx); err != nil {
		return parserResult{}, err
	}
	if err := b.verifyStorage(true); err != nil {
		return parserResult{}, err
	}
	if attempt != nil {
		if err := attempt.bindDaemon(b.identity); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
		args = append([]string{"create", "--name", "booktool-job-" + attempt.jobID,
			"--label=org.booktool.job=" + attempt.jobID, "--label=org.booktool.binding=" + attempt.binding}, args[1:]...)
	}
	raw, err = b.command(ctx, controlLimit, args...)
	id = strings.TrimSpace(string(raw))
	if err != nil || !digestPattern.MatchString(id) {
		return parserResult{}, fmt.Errorf("%w: ambiguous Podman create", ErrQuarantined)
	}
	defer func() {
		if attempt != nil {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if e := b.verifyOwned(cleanupCtx, id, attempt.jobID, attempt.binding, p.imageID); e != nil {
				err = errors.Join(err, e)
				result = parserResult{}
				return
			}
		}
		if e := b.remove(id); e != nil {
			err = errors.Join(err, e)
			result = parserResult{}
		}
	}()
	if err := b.verifyScope(ctx); err != nil {
		return parserResult{}, err
	}
	if current, err := b.list(ctx); err != nil || current != id {
		return parserResult{}, ErrQuarantined
	}
	if attempt != nil {
		if err := b.verifyOwned(ctx, id, attempt.jobID, attempt.binding, p.imageID); err != nil {
			return parserResult{}, err
		}
		if err := attempt.recordID(id); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
	}
	raw, err = b.command(ctx, parserOutputLimit, "start", "--attach", id)
	if err != nil {
		if ctx.Err() != nil {
			return parserResult{}, ctx.Err()
		}
		if errors.Is(err, ErrCapacity) {
			return parserResult{}, err
		}
		return parserResult{}, fmt.Errorf("%w: Podman attachment failed", ErrParserOutput)
	}
	if err := b.confirmExit(ctx, id); err != nil {
		return parserResult{}, err
	}
	if err := verify(raw); err != nil {
		return parserResult{}, err
	}
	return parserResult{Document: raw}, nil
}

// Attachment completion alone is not a terminal-state observation. Wait
// for the runtime's exited condition, then independently inspect the full
// status tuple. Never publish on a nonzero, OOM, missing or unknown state.
func (b podmanParserExperiment) confirmExit(ctx context.Context, id string) error {
	if !digestPattern.MatchString(id) {
		return ErrInvalid
	}
	code, err := b.command(ctx, controlLimit, "wait", "--condition=exited", id)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: Podman wait failed", ErrParserOutput)
	}
	if strings.TrimSpace(string(code)) != "0" {
		return fmt.Errorf("%w: Podman wait returned nonzero or malformed exit code", ErrParserOutput)
	}
	return awaitPodmanExit(ctx, func(ctx context.Context) ([]byte, error) {
		return b.command(ctx, controlLimit, "container", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}}", id)
	})
}

// Podman can expose stopped before its final exited state, even after
// wait returns zero. Retry only that exact successful transitional tuple
// within a short deadline. It is never itself accepted as success.
func awaitPodmanExit(ctx context.Context, inspect func(context.Context) ([]byte, error)) error {
	observation, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if observation.Err() != nil {
			return fmt.Errorf("%w: Podman terminal observation timed out", ErrParserOutput)
		}
		state, err := inspect(observation)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w: Podman terminal inspection failed", ErrParserOutput)
		}
		if err := validatePodmanExit(state); err == nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if observation.Err() != nil {
				return fmt.Errorf("%w: Podman terminal observation timed out", ErrParserOutput)
			}
			return nil
		} else if strings.Join(strings.Fields(string(state)), " ") != "stopped 0 false" {
			return err
		}
		select {
		case <-observation.Done():
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func validatePodmanExit(raw []byte) error {
	fields := strings.Fields(string(raw))
	if len(fields) != 3 {
		return fmt.Errorf("%w: malformed Podman exit observation", ErrParserOutput)
	}
	switch fields[0] {
	case "exited":
		if fields[1] == "0" && fields[2] == "false" {
			return nil
		}
		return fmt.Errorf("%w: Podman exited unsuccessfully or OOM", ErrParserOutput)
	case "running", "stopping", "stopped", "created", "configured", "paused":
		return fmt.Errorf("%w: Podman reported %s, not exited", ErrParserOutput, fields[0])
	default:
		return fmt.Errorf("%w: unknown Podman exit state", ErrParserOutput)
	}
}

func podmanOwned(raw []byte, id, job, binding, image string) bool {
	fields := strings.SplitN(strings.TrimSpace(string(raw)), " ", 4)
	if len(fields) != 4 || fields[0] != id || fields[1] != "booktool-job-"+job ||
		"sha256:"+strings.TrimPrefix(fields[2], "sha256:") != image {
		return false
	}
	var labels map[string]string
	return json.Unmarshal([]byte(fields[3]), &labels) == nil &&
		labels["org.booktool.restricted-parser"] == "true" &&
		labels["org.booktool.job"] == job && labels["org.booktool.binding"] == binding
}

func (b podmanParserExperiment) verifyOwned(ctx context.Context, id, job, binding, image string) error {
	if err := b.verifyScope(ctx); err != nil {
		return err
	}
	raw, err := b.command(ctx, controlLimit, "container", "inspect", "--format", "{{.Id}} {{.Name}} {{.Image}} {{json .Config.Labels}}", id)
	if err != nil || !podmanOwned(raw, id, job, binding, image) {
		return ErrQuarantined
	}
	return nil
}

// Recovery only records same-scope exact-ID absence; it never replays,
// clears quarantine, releases retained resources or removes uncertain scratch.
func (b podmanParserExperiment) reconcile(ctx context.Context, _ string, j Job, p parserProfile) (recoveryObservation, error) {
	h, err := j.runtimeHandle()
	if err != nil || j.State != Interrupted || h.Kind != "podman" ||
		h.ScopeSHA256 != b.identity || p.backend.Kind != "podman" ||
		p.backend.RuntimeScopeSHA256 != b.identity || p.backend.ExecutableSHA256 != b.executable ||
		p.podman != b.scope || p.podmanStorage != b.storage || p.podmanAggregate != b.aggregate || p.podmanOwner != b.owner || p.imageID != "sha256:"+j.ToolchainSHA256 {
		return recoveryObservation{}, ErrQuarantined
	}
	if err := b.verifyAggregate(); err != nil {
		return recoveryObservation{}, err
	}
	if err := b.verifyStorage(false); err != nil {
		return recoveryObservation{}, err
	}
	lock, err := b.lockScope()
	if err != nil {
		return recoveryObservation{}, errors.Join(ErrQuarantined, err)
	}
	defer lock.Close()
	if err := b.verifyScope(ctx); err != nil {
		return recoveryObservation{}, err
	}
	current, err := b.list(ctx)
	if err != nil || (current != "" && current != h.ID) {
		return recoveryObservation{}, ErrQuarantined
	}
	if current == "" {
		if err := b.verifyScope(ctx); err != nil {
			return recoveryObservation{}, err
		}
		return recoveryObservation{ContainerID: h.ID, Absent: true}, nil
	}
	if err := b.verifyOwned(ctx, h.ID, j.ID, j.BindingSHA256, p.imageID); err != nil {
		return recoveryObservation{}, err
	}
	if err := b.remove(h.ID); err != nil {
		return recoveryObservation{}, err
	}
	return recoveryObservation{ContainerID: h.ID, Removed: true, Absent: true}, nil
}
