package operations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

const (
	parserOutputLimit = 8 << 20
	parserLogLimit    = 64 << 10
	controlLimit      = 16 << 10
)

var (
	ErrBackendUnavailable = errors.New("restricted parser backend unavailable")
	ErrParserOutput       = errors.New("invalid restricted parser output")
)

// parserProfile is operator-owned and deliberately not a transport request.
// Only a reviewed, local image containing the fixed parser script is supported.
type parserProfile struct {
	imageID       string
	entry         string
	hostEnvelope bool
}

func (p parserProfile) valid() bool {
	return strings.HasPrefix(p.imageID, "sha256:") &&
		digestPattern.MatchString(strings.TrimPrefix(p.imageID, "sha256:")) &&
		validInputPath(p.entry) && strings.HasSuffix(p.entry, ".adoc")
}

// cappedStream retains at most limit bytes, stops retaining bytes on overflow
// and cancels the attachment. The daemon cleanup is independent of this context.
type cappedStream struct {
	buffer   bytes.Buffer
	limit    int
	overflow bool
	cancel   context.CancelFunc
}

func (w *cappedStream) Write(p []byte) (int, error) {
	n := min(len(p), w.limit-w.buffer.Len())
	if n > 0 {
		_, _ = w.buffer.Write(p[:n])
	}
	if n < len(p) {
		w.overflow = true
		w.cancel()
	}
	return len(p), nil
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

// parserResult is not a receipt or a job completion. An eventual durable
// manager must persist verified artifacts and independently authorize work.
type parserResult struct {
	Document []byte
}

// runRestrictedParser is an internal experimental backend. It is not wired
// to any transport. The durable manager uses the attempt-aware variant.
// A trusted local Docker daemon, reviewed image and private staging parent
// are preconditions, not guarantees against hostile privileged host writers.
func runRestrictedParser(ctx context.Context, p parserProfile, root, parent workspace.Root, names []string, limits SnapshotLimits, expected string) (parserResult, error) {
	return runParserAttempt(ctx, p, root, parent, names, limits, expected, nil)
}

// attemptBinding is supplied only by the internal durable manager. The
// unique name is persisted before create and the exact ID before start.
type attemptBinding struct {
	jobID      string
	binding    string
	bindDaemon func(string) error
	recordID   func(string) error
}

func runParserAttempt(ctx context.Context, p parserProfile, root, parent workspace.Root, names []string, limits SnapshotLimits, expected string, attempt *attemptBinding) (result parserResult, err error) {
	if attempt != nil && (!jobIDPattern.MatchString(attempt.jobID) || !digestPattern.MatchString(attempt.binding) || (attempt.recordID == nil || attempt.bindDaemon == nil)) {
		return parserResult{}, ErrInvalid
	}
	if runtime.GOOS != "linux" || os.Getuid() <= 0 || !p.valid() {
		return parserResult{}, fmt.Errorf("%w: Linux nonroot identity and fixed image profile required", ErrBackendUnavailable)
	}
	if err := ctx.Err(); err != nil {
		return parserResult{}, err
	}
	allowedEntry := false
	for _, name := range names {
		if name == p.entry {
			allowedEntry = true
		}
	}
	if !allowedEntry {
		return parserResult{}, ErrDenied
	}
	// Select only the system Docker executable, not a manuscript-controlled
	// PATH entry or an arbitrary operator-supplied executable.
	binary := "/usr/bin/docker"
	if st, err := os.Stat(binary); err != nil || !st.Mode().IsRegular() {
		return parserResult{}, fmt.Errorf("%w: system Docker executable unavailable", ErrBackendUnavailable)
	}
	stage, err := stageInputs(ctx, root, parent, names, limits, expected)
	if err != nil {
		return parserResult{}, err
	}
	defer func() {
		if errors.Is(err, ErrQuarantined) {
			return
		}
		if e := os.RemoveAll(stage); e != nil {
			err = errors.Join(err, ErrQuarantined)
			result = parserResult{}
		}
	}()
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
	docker := dockerCLI{binary: binary, config: config}
	if attempt != nil {
		identity, err := daemonIdentity(ctx, docker)
		if err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
		if err := attempt.bindDaemon(identity); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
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
	if err := validateParserDocument(stdout.buffer.Bytes(), p.entry, names); err != nil {
		return parserResult{}, err
	}
	stagedRoot, err := workspace.Open(stage)
	if err != nil {
		return parserResult{}, err
	}
	for _, candidate := range []workspace.Root{stagedRoot, root} {
		m, err := CaptureInputs(ctx, candidate, names, limits)
		if err != nil {
			return parserResult{}, err
		}
		if m.Digest() != expected {
			return parserResult{}, ErrStale
		}
	}
	if p.hostEnvelope {
		if err := verifyHostEnvelope(ctx, docker); err != nil {
			return parserResult{}, errors.Join(ErrQuarantined, err)
		}
	}
	return parserResult{Document: append([]byte(nil), stdout.buffer.Bytes()...)}, nil
}

// The initial profile supports only present, explicitly allowlisted
// inputs. A missing optional include in the staged copy could otherwise
// hide an existing source file omitted from the registration.
func validateParserDocument(raw []byte, entry string, names []string) error {
	doc, err := document.Decode(raw)
	if err != nil || doc.Format != "asciidoc" || doc.Entry != entry || doc.Parser == nil ||
		doc.Parser.Name != "asciidoctor" || doc.Parser.Version != "2.0.23" ||
		len(doc.Nodes) == 0 || doc.Nodes[0].Kind != "document" || len(doc.Findings()) != 0 {
		return fmt.Errorf("%w: semantic snapshot validation failed", ErrParserOutput)
	}
	allowed := map[string]bool{}
	for _, name := range names {
		allowed[name] = true
	}
	if !allowed[entry] || len(doc.MissingOptional) != 0 {
		return ErrParserOutput
	}
	for _, name := range doc.Includes {
		if !allowed[name] {
			return ErrParserOutput
		}
	}
	for _, event := range doc.IncludeEvents {
		if event.State != "present" || !allowed[event.Path] {
			return ErrParserOutput
		}
	}
	for _, node := range doc.Nodes {
		if node.Path != "" && !allowed[node.Path] {
			return ErrParserOutput
		}
	}
	return nil
}

// Keep this package's output bound explicit, even if a writer changes later.
var _ io.Writer = (*cappedStream)(nil)
