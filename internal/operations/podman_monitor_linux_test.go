//go:build linux

package operations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Diagnostic acceptance observation only. A PID plus its start time is
// used to distinguish process generations. No signal or cleanup authority
// is inferred from these host observations.
type podmanProcessObservation struct {
	PID       int
	Start     uint64
	Cgroup    string
	Effective int
}

func podmanProcessGeneration(pid int) (uint64, string, error) {
	if pid <= 1 {
		return 0, "", ErrInvalid
	}
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, "", err
	}
	// comm can contain spaces and parentheses; split after its final ')'.
	end := strings.LastIndex(string(raw), ") ")
	if end < 0 {
		return 0, "", ErrInvalid
	}
	fields := strings.Fields(string(raw[end+2:]))
	if len(fields) <= 19 {
		return 0, "", ErrInvalid
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || start == 0 || len(fields[0]) != 1 {
		return 0, "", ErrInvalid
	}
	return start, fields[0], nil
}

func observePodmanProcess(pid int) (podmanProcessObservation, error) {
	start, state, err := podmanProcessGeneration(pid)
	if err != nil || state == "Z" || state == "X" {
		return podmanProcessObservation{}, ErrBackendUnavailable
	}
	dir := filepath.Join("/proc", strconv.Itoa(pid))
	raw, err := os.ReadFile(filepath.Join(dir, "cgroup"))
	if err != nil {
		return podmanProcessObservation{}, err
	}
	path, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "0::")
	if !ok || !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" || strings.ContainsAny(path, "\r\n") {
		return podmanProcessObservation{}, ErrBackendUnavailable
	}
	raw, err = os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		return podmanProcessObservation{}, err
	}
	uid := -1
	for _, line := range strings.Split(string(raw), "\n") {
		if value, ok := strings.CutPrefix(line, "Uid:"); ok {
			fields := strings.Fields(value)
			if len(fields) != 4 {
				return podmanProcessObservation{}, ErrInvalid
			}
			uid, err = strconv.Atoi(fields[1])
			if err != nil {
				return podmanProcessObservation{}, err
			}
		}
	}
	after, state, err := podmanProcessGeneration(pid)
	if err != nil || after != start || state == "Z" || state == "X" || uid != os.Geteuid() || uid == 0 {
		return podmanProcessObservation{}, ErrBackendUnavailable
	}
	return podmanProcessObservation{PID: pid, Start: start, Cgroup: path, Effective: uid}, nil
}

func observePodmanWorkload(ctx context.Context, b podmanParserExperiment, id string) (payload, monitor podmanProcessObservation, err error) {
	if !digestPattern.MatchString(id) {
		return payload, monitor, ErrInvalid
	}
	raw, err := b.command(ctx, controlLimit, "container", "inspect", "--format", "{{.State.Status}} {{.State.Pid}} {{.State.ConmonPid}}", id)
	if err != nil {
		return payload, monitor, err
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 3 || fields[0] != "running" {
		return payload, monitor, ErrBackendUnavailable
	}
	pid, e := strconv.Atoi(fields[1])
	conmon, e2 := strconv.Atoi(fields[2])
	if e != nil || e2 != nil || pid == conmon {
		return payload, monitor, ErrInvalid
	}
	payload, err = observePodmanProcess(pid)
	if err != nil {
		return payload, monitor, err
	}
	monitor, err = observePodmanProcess(conmon)
	if err != nil {
		return payload, monitor, err
	}
	// Read the kernel controller files for the actual payload cgroup, not
	// only Podman's reported configuration. Monitor placement is logged
	// separately; no monitor limit is inferred from the payload's limits.
	dir := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(payload.Cgroup, "/"))
	for name, want := range map[string]string{"memory.max": "268435456", "memory.swap.max": "0", "pids.max": "64"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || strings.TrimSpace(string(raw)) != want {
			return payload, monitor, fmt.Errorf("payload controller %s: unexpected value %q: %v", name, raw, err)
		}
	}
	raw, err = os.ReadFile(filepath.Join(dir, "cpu.max"))
	if err != nil {
		return payload, monitor, err
	}
	quota := strings.Fields(string(raw))
	if len(quota) != 2 || quota[0] != quota[1] {
		return payload, monitor, fmt.Errorf("payload CPU quota mismatch: %q", raw)
	}
	if n, err := strconv.ParseUint(quota[0], 10, 64); err != nil || n == 0 {
		return payload, monitor, ErrInvalid
	}
	return payload, monitor, nil
}

func waitPodmanProcessEnded(ctx context.Context, observed podmanProcessObservation) error {
	for {
		start, state, err := podmanProcessGeneration(observed.PID)
		if os.IsNotExist(err) || err == nil && (start != observed.Start || state == "Z" || state == "X") {
			return nil
		}
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("process generation %d/%d still alive: %w", observed.PID, observed.Start, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
