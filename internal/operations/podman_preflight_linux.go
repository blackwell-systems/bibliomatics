//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const podmanExecutable = "/usr/bin/podman"
const podmanInfoLimit = 256 << 10

type podmanInfo struct {
	Host struct {
		OS              string `json:"os"`
		CgroupManager   string `json:"cgroupManager"`
		CgroupVersion   string `json:"cgroupVersion"`
		ServiceIsRemote *bool  `json:"serviceIsRemote"`
		Security        struct {
			Rootless       bool `json:"rootless"`
			SeccompEnabled bool `json:"seccompEnabled"`
		} `json:"security"`
	} `json:"host"`
	Store struct {
		GraphRoot      string `json:"graphRoot"`
		RunRoot        string `json:"runRoot"`
		GraphDriver    string `json:"graphDriverName"`
		TransientStore bool   `json:"transientStore"`
	} `json:"store"`
	Version struct {
		Version string `json:"Version"`
	} `json:"version"`
}

func validatePodmanInfo(raw []byte, scope podmanScope) (podmanInfo, error) {
	var info podmanInfo
	if len(raw) == 0 || len(raw) > podmanInfoLimit || json.Unmarshal(raw, &info) != nil {
		return podmanInfo{}, fmt.Errorf("%w: malformed Podman info", ErrBackendUnavailable)
	}
	switch {
	case info.Host.OS != "linux":
		return podmanInfo{}, fmt.Errorf("%w: Podman host OS", ErrBackendUnavailable)
	case info.Host.CgroupManager != "systemd" || info.Host.CgroupVersion != "v2":
		return podmanInfo{}, fmt.Errorf("%w: Podman cgroup manager/version", ErrBackendUnavailable)
	case info.Host.ServiceIsRemote == nil || *info.Host.ServiceIsRemote:
		return podmanInfo{}, fmt.Errorf("%w: Podman remote service state", ErrBackendUnavailable)
	case !info.Host.Security.Rootless || !info.Host.Security.SeccompEnabled:
		return podmanInfo{}, fmt.Errorf("%w: Podman rootless/seccomp state", ErrBackendUnavailable)
	case info.Store.GraphRoot != scope.GraphRoot || info.Store.RunRoot != scope.RunRoot:
		return podmanInfo{}, fmt.Errorf("%w: Podman storage scope mismatch", ErrBackendUnavailable)
	case info.Store.GraphDriver != "vfs" || info.Store.TransientStore:
		return podmanInfo{}, fmt.Errorf("%w: Podman storage driver/mode", ErrBackendUnavailable)
	case info.Version.Version == "":
		return podmanInfo{}, fmt.Errorf("%w: Podman version missing", ErrBackendUnavailable)
	}
	return info, nil
}

// Require private canonical directories, including the actual user-session
// runtime directory. The operator controls ancestors and runtime config.
// This observation is not a proof of cgroup delegation or storage capacity.
func privatePodmanDirectory(path string, uid int) bool {
	if path == "/" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil || canonical != path {
		return false
	}
	st, err := os.Lstat(path)
	if err != nil || !st.IsDir() || st.Mode().Perm() != 0700 {
		return false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(sys.Uid) == uid
}

func (s podmanScope) valid(uid int) bool {
	if uid <= 0 || !s.disjoint() {
		return false
	}
	runtimeDir := "/run/user/" + strconv.Itoa(uid)
	for _, dir := range []string{s.Home, s.GraphRoot, s.RunRoot} {
		if podmanPathsOverlap(dir, runtimeDir) || !privatePodmanDirectory(dir, uid) {
			return false
		}
	}
	return true
}

func podmanLocalArgs(s podmanScope) []string {
	return []string{"--remote=false", "--root", s.GraphRoot, "--runroot", s.RunRoot,
		"--storage-driver=vfs", "--cgroup-manager=systemd", "--events-backend=file"}
}

func podmanInfoArgs(s podmanScope) []string {
	return append(podmanLocalArgs(s), "info", "--format", "json")
}

func inspectLocalPodman(ctx context.Context, s podmanScope, executableSHA256 string) (podmanInfo, error) {
	uid := os.Geteuid()
	runtimeDir := "/run/user/" + strconv.Itoa(uid)
	if !s.valid(uid) {
		return podmanInfo{}, fmt.Errorf("%w: nonprivate Podman scope", ErrBackendUnavailable)
	}
	if !privatePodmanDirectory(runtimeDir, uid) {
		return podmanInfo{}, fmt.Errorf("%w: nonprivate user-session runtime directory", ErrBackendUnavailable)
	}
	if err := verifyRuntimeExecutable(podmanExecutable, executableSHA256); err != nil {
		return podmanInfo{}, err
	}
	raw, err := podmanProbe(ctx, s, runtimeDir, podmanInfoArgs(s), podmanInfoLimit)
	if err != nil {
		return podmanInfo{}, err
	}
	return validatePodmanInfo(raw, s)
}

// Internal fixed-argument inspection helper, never called with request argv.
func podmanProbe(ctx context.Context, s podmanScope, runtimeDir string, args []string, limit int) ([]byte, error) {
	wait, _, err := startPodmanProbe(ctx, s, runtimeDir, args, limit)
	if err != nil {
		return nil, err
	}
	return wait()
}

// Split dispatch from completion so a shared owner can serialize command
// launch against quarantine without serializing concurrent attachments.
// The returned wait must be called exactly once, even after cancellation.
func startPodmanProbe(ctx context.Context, s podmanScope, runtimeDir string, args []string, limit int) (func() ([]byte, error), context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	stdout := &cappedStream{limit: limit, cancel: cancel}
	stderr := &cappedStream{limit: parserLogLimit, cancel: cancel}
	cmd := exec.CommandContext(ctx, podmanExecutable, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + s.Home, "LANG=C", "LC_ALL=C",
		"XDG_RUNTIME_DIR=" + runtimeDir, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + runtimeDir + "/bus"}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, fmt.Errorf("%w: Podman command launch failed", ErrBackendUnavailable)
	}
	return func() ([]byte, error) {
		defer cancel()
		err := cmd.Wait()
		if stdout.overflow || stderr.overflow {
			return nil, ErrCapacity
		}
		if err != nil || ctx.Err() != nil {
			return nil, fmt.Errorf("%w: Podman inspection command failed", ErrBackendUnavailable)
		}
		return stdout.buffer.Bytes(), nil
	}, cancel, nil
}
