package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

const dockerExecutable = "/usr/bin/docker"

type dockerParserBackend struct {
	identity backendIdentity
}

var _ parserBackend = dockerParserBackend{}

func (b dockerParserBackend) available() error {
	// Select only the system Docker executable, not a manuscript-controlled
	// PATH entry or an arbitrary operator-supplied executable.
	if st, err := os.Stat(dockerExecutable); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%w: system Docker executable unavailable", ErrBackendUnavailable)
	}
	if !b.identity.valid() {
		return ErrBackendUnavailable
	}
	if b.identity != (backendIdentity{}) {
		return verifyRuntimeExecutable(dockerExecutable, b.identity.ExecutableSHA256)
	}
	return nil
}

// dockerCLI is a local, trusted Linux operator dependency. The private config
// directory is created outside the source tree and receives no credentials.
type dockerCLI struct {
	binary   string
	config   string
	expected string
}

func (d dockerCLI) command(ctx context.Context, args ...string) *exec.Cmd {
	prefix := []string{"--host", "unix:///var/run/docker.sock", "--config", d.config}
	cmd := exec.CommandContext(ctx, d.binary, append(prefix, args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + d.config, "LANG=C", "LC_ALL=C"}
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func (d dockerCLI) control(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	stdout := &cappedStream{limit: controlLimit, cancel: cancel}
	stderr := &cappedStream{limit: controlLimit, cancel: cancel}
	cmd := d.command(ctx, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if stdout.overflow || stderr.overflow {
		return nil, ErrCapacity
	}
	if err != nil || ctx.Err() != nil {
		return nil, ErrBackendUnavailable
	}
	return stdout.buffer.Bytes(), nil
}

// parserCreateArgs is the only production container invocation shape. No
// client-controlled command, environment, mount target, or image tag is used.
func parserCreateArgs(p parserProfile, stage string, uid, gid int) ([]string, error) {
	if !p.valid() || !filepath.IsAbs(stage) || strings.ContainsAny(stage, ",\r\n\x00") || uid <= 0 || gid < 0 {
		return nil, ErrInvalid
	}
	args := []string{
		"create", "--pull=never", "--network=none", "--ipc=none",
		"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--memory=256m", "--memory-swap=256m", "--cpus=1", "--pids-limit=64",
		"--ulimit=nofile=256:256", "--ulimit=core=0:0", "--ulimit=fsize=16777216:16777216",
		"--tmpfs=/tmp:rw,noexec,nosuid,nodev,size=16m,mode=1777",
		"--log-driver=none", "--restart=no", "--no-healthcheck", "--label=org.booktool.restricted-parser=true",
		"--user", strconv.Itoa(uid) + ":" + strconv.Itoa(gid),
		"--mount", "type=bind,source=" + stage + ",target=/input,readonly,bind-recursive=disabled",
		"--workdir=/input", "--env=HOME=/tmp", "--env=TMPDIR=/tmp",
		"--entrypoint=/usr/local/bin/ruby", p.imageID,
		"/opt/booktool/asciidoc_ast.rb", "/input", p.entry,
	}
	if p.hostEnvelope {
		args = append([]string{"create", "--cgroup-parent=" + parserSlice}, args[1:]...)
	}
	return args, nil
}

// Docker versions may omit empty Config.Volumes altogether. Parse the
// configuration object rather than dereferencing an optional template key.
func validParserImage(raw []byte, expected string) bool {
	id, config, ok := strings.Cut(strings.TrimSpace(string(raw)), " ")
	if !ok || id != expected {
		return false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(config), &fields); err != nil || fields == nil {
		return false
	}
	for name, value := range fields {
		if strings.EqualFold(name, "Volumes") {
			var volumes map[string]json.RawMessage
			if err := json.Unmarshal(value, &volumes); err != nil || len(volumes) != 0 {
				return false
			}
		}
	}
	return true
}

// remove confirms removal through the same trusted daemon, using the exact
// created container ID, never a client label or a broad cleanup command.
func (d dockerCLI) remove(id string) error {
	if !digestPattern.MatchString(id) {
		return ErrQuarantined
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if d.expected != "" {
		if err := verifyDaemon(ctx, d, d.expected); err != nil {
			return err
		}
	}
	if _, err := d.control(ctx, "rm", "--force", "--volumes", id); err != nil {
		return ErrQuarantined
	}
	raw, err := d.control(ctx, "ps", "-a", "--no-trunc", "--filter", "id="+id, "--format", "{{.ID}}")
	if err != nil || strings.TrimSpace(string(raw)) != "" {
		return ErrQuarantined
	}
	if d.expected != "" {
		return verifyDaemon(ctx, d, d.expected)
	}
	return nil
}

func (b dockerParserBackend) executeStaged(ctx context.Context, p parserProfile, parent workspace.Root, stage string, attempt *attemptBinding, verify func([]byte) error) (result parserResult, err error) {
	if b.identity != p.backend {
		return parserResult{}, ErrDenied
	}
	config, err := os.MkdirTemp(string(parent), "booktool-docker-")
	if err != nil {
		return parserResult{}, err
	}
	defer func() {
		if e := os.RemoveAll(config); e != nil {
			err = errors.Join(err, ErrQuarantined)
			result = parserResult{}
		}
	}()
	docker := dockerCLI{binary: dockerExecutable, config: config}
	if attempt != nil || b.identity != (backendIdentity{}) {
		identity, err := daemonIdentity(ctx, docker)
		if err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
		if b.identity != (backendIdentity{}) && identity != b.identity.RuntimeScopeSHA256 {
			return parserResult{}, ErrQuarantined
		}
		if attempt != nil {
			if err := attempt.bindDaemon(identity); err != nil {
				return parserResult{}, errors.Join(ErrQuarantined, err)
			}
		}
		docker.expected = identity
	}
	if p.hostEnvelope {
		if err := verifyHostEnvelope(ctx, docker); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
	}
	// An image-declared volume would introduce an unbounded writable mount.
	raw, err := docker.control(ctx, "image", "inspect", "--format", "{{.Id}} {{json .Config}}", p.imageID)
	if err != nil {
		return parserResult{}, fmt.Errorf("%w: local image inspection failed", ErrBackendUnavailable)
	}
	if !validParserImage(raw, p.imageID) {
		return parserResult{}, fmt.Errorf("%w: image identity or writable-volume declaration rejected", ErrBackendUnavailable)
	}
	args, err := parserCreateArgs(p, stage, os.Getuid(), os.Getgid())
	if err != nil {
		return parserResult{}, err
	}
	if attempt != nil {
		prefix := []string{"create", "--name", "booktool-job-" + attempt.jobID, "--label=org.booktool.job=" + attempt.jobID, "--label=org.booktool.binding=" + attempt.binding}
		args = append(prefix, args[1:]...)
	}
	if docker.expected != "" {
		if err := verifyDaemon(ctx, docker, docker.expected); err != nil {
			return parserResult{}, err
		}
	}
	raw, err = docker.control(ctx, args...)
	id := strings.TrimSpace(string(raw))
	// A failed/ambiguous create may have left a container behind. Do not
	// guess its identity or claim cleanup. Future recovery must reconcile it.
	if err != nil || !digestPattern.MatchString(id) {
		return parserResult{}, fmt.Errorf("%w: ambiguous container creation", ErrQuarantined)
	}
	defer func() {
		if e := docker.remove(id); e != nil {
			err = errors.Join(err, e)
			result = parserResult{}
		}
	}()
	if attempt != nil {
		if err := attempt.recordID(id); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return parserResult{}, err
	}
	if docker.expected != "" {
		if err := verifyDaemon(ctx, docker, docker.expected); err != nil {
			return parserResult{}, err
		}
	}
	if p.hostEnvelope {
		if err := verifyHostEnvelope(ctx, docker); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stdout := &cappedStream{limit: parserOutputLimit, cancel: cancel}
	stderr := &cappedStream{limit: parserLogLimit, cancel: cancel}
	cmd := docker.command(runCtx, "start", "--attach", id)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	if stdout.overflow || stderr.overflow {
		return parserResult{}, ErrCapacity
	}
	if runCtx.Err() != nil {
		return parserResult{}, runCtx.Err()
	}
	if runErr != nil {
		return parserResult{}, fmt.Errorf("%w: container attachment failed", ErrParserOutput)
	}
	// Check the actual container exit status, not merely CLI attachment success.
	raw, err = docker.control(ctx, "container", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}}", id)
	if err != nil || strings.TrimSpace(string(raw)) != "exited 0 false" {
		return parserResult{}, fmt.Errorf("%w: container exit status rejected", ErrParserOutput)
	}
	if err := verify(stdout.buffer.Bytes()); err != nil {
		return parserResult{}, err
	}
	if p.hostEnvelope {
		if err := verifyHostEnvelope(ctx, docker); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
	}
	return parserResult{Document: append([]byte(nil), stdout.buffer.Bytes()...)}, nil
}
