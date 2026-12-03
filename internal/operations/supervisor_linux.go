//go:build linux

package operations

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Fixed operator-owned service. Its descendants inherit the kernel
// budget, but the Docker daemon and container runtime do not.
const supervisorCgroup = "/system.slice/booktool-supervisor.service"

func supervisorMembership(raw []byte) bool {
	return strings.TrimSpace(string(raw)) == "0::"+supervisorCgroup
}

func verifySupervisorFiles(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return ErrBackendUnavailable
	}
	for name, want := range map[string]string{
		"memory.max": "1073741824", "memory.swap.max": "0", "pids.max": "128",
	} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || strings.TrimSpace(string(raw)) != want {
			return ErrBackendUnavailable
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cpu.max"))
	fields := strings.Fields(string(raw))
	if err != nil || len(fields) != 2 {
		return ErrBackendUnavailable
	}
	quota, qerr := strconv.ParseUint(fields[0], 10, 64)
	period, perr := strconv.ParseUint(fields[1], 10, 64)
	if qerr != nil || perr != nil || period == 0 || period > 1000000 || quota != period {
		return ErrBackendUnavailable
	}
	return nil
}

// The profile is opt-in and bound into the store configuration. The
// trusted operator provisions and maintains the service; the toolkit
// never creates a service or changes host privileges.
func verifySupervisor(required bool) error {
	if !required {
		return nil
	}
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil || !supervisorMembership(raw) || os.Geteuid() == 0 {
		return ErrBackendUnavailable
	}
	dir := "/sys/fs/cgroup" + supervisorCgroup
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil || fs.Type != 0x63677270 {
		return ErrBackendUnavailable
	}
	return verifySupervisorFiles(dir)
}
