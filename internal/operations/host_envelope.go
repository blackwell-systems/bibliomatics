package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The first physical envelope is a dedicated, operator-provisioned systemd
// slice. This internal profile is not a caller-selected cgroup path.
const parserSlice = "booktool.slice"

func verifySliceFiles(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return ErrBackendUnavailable
	}
	for name, want := range map[string]string{
		"memory.max": "536870912", "memory.swap.max": "0", "pids.max": "128",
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
	if qerr != nil || perr != nil || period == 0 || period > 1000000 || quota != 2*period {
		return ErrBackendUnavailable
	}
	return nil
}

func verifyHostEnvelope(ctx context.Context, d daemonControl) error {
	raw, err := d.control(ctx, "info", "--format", "{{.CgroupDriver}} {{.CgroupVersion}}")
	if err != nil || strings.TrimSpace(string(raw)) != "systemd 2" {
		return errors.Join(ErrBackendUnavailable, err)
	}
	return verifySliceFiles(filepath.Join("/sys/fs/cgroup", parserSlice))
}
