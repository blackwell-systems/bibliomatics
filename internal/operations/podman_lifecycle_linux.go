//go:build linux

package operations

import (
	"context"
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

// Experimental, non-durable acceptance backend. It cannot be selected by
// the manager. No attempt callbacks, host envelope claim or recovery
// authority are supported yet. The operator exclusively owns this scope.
type podmanParserExperiment struct {
	scope      podmanScope
	executable string
	identity   string
}

var _ parserBackend = podmanParserExperiment{}

func (b podmanParserExperiment) available() error {
	if !b.scope.valid(os.Geteuid()) || !digestPattern.MatchString(b.identity) {
		return ErrBackendUnavailable
	}
	return verifyRuntimeExecutable(podmanExecutable, b.executable)
}

func (b podmanParserExperiment) verifyScope(ctx context.Context) error {
	actual, err := observePodmanScope(ctx, b.scope, b.executable)
	if err != nil || actual != b.identity {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}

func (b podmanParserExperiment) command(ctx context.Context, limit int, args ...string) ([]byte, error) {
	return podmanProbe(ctx, b.scope, "/run/user/"+strconv.Itoa(os.Geteuid()), append(podmanLocalArgs(b.scope), args...), limit)
}

// Podman keep-id maps the nonroot host owner to the same container UID/GID
// so the private staged 0600 files are readable without changing ownership.
func podmanCreateArgs(p parserProfile, stage string, uid, gid int) ([]string, error) {
	if !p.valid() || p.backend != (backendIdentity{}) || p.hostEnvelope ||
		!filepath.IsAbs(stage) || strings.ContainsAny(stage, ",\r\n\x00") || uid <= 0 || gid <= 0 {
		return nil, ErrInvalid
	}
	return []string{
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
	}, nil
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
	if attempt != nil {
		return parserResult{}, ErrDenied
	}
	lock, err := b.lockScope()
	if err != nil {
		return parserResult{}, err
	}
	defer lock.Close()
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
	raw, err = b.command(ctx, controlLimit, args...)
	id = strings.TrimSpace(string(raw))
	if err != nil || !digestPattern.MatchString(id) {
		return parserResult{}, fmt.Errorf("%w: ambiguous Podman create", ErrQuarantined)
	}
	defer func() {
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
	state, err := b.command(ctx, controlLimit, "container", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}}", id)
	if err != nil {
		return fmt.Errorf("%w: Podman terminal inspection failed", ErrParserOutput)
	}
	return validatePodmanExit(state)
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

func (podmanParserExperiment) reconcile(context.Context, string, Job, parserProfile) (recoveryObservation, error) {
	return recoveryObservation{}, ErrBackendUnavailable
}
