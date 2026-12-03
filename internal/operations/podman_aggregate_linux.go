//go:build linux

package operations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func podmanAggregateDescendant(parent, child string) bool {
	return parent != "/" && filepath.IsAbs(parent) && filepath.Clean(parent) == parent &&
		filepath.IsAbs(child) && filepath.Clean(child) == child &&
		strings.HasPrefix(child, parent+"/")
}

func checkPodmanAggregateLimits(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" ||
		filepath.Base(path) != podmanAggregateSlice {
		return ErrInvalid
	}
	dir := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(path, "/"))
	for name, want := range map[string]string{"memory.max": "1073741824", "memory.swap.max": "0", "pids.max": "128"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || strings.TrimSpace(string(raw)) != want {
			return fmt.Errorf("aggregate controller %s: unexpected value %q: %v", name, raw, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cpu.max"))
	if err != nil {
		return err
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 {
		return ErrInvalid
	}
	quota, err := strconv.ParseUint(fields[0], 10, 64)
	period, err2 := strconv.ParseUint(fields[1], 10, 64)
	if err != nil || err2 != nil || period == 0 || quota%period != 0 || quota/period != 2 {
		return fmt.Errorf("aggregate CPU quota mismatch: %q", raw)
	}
	return nil
}

// Bind the exact user slice kernel object and its reviewed controller
// limits. The trusted operator must keep delegation and slice stable.
// This is not protection against a privileged or same-UID host actor.
func observePodmanAggregate(path string) (podmanAggregatePolicy, error) {
	uid := os.Geteuid()
	expected := fmt.Sprintf("/user.slice/user-%d.slice/user@%d.service/%s", uid, uid, podmanAggregateSlice)
	if uid <= 0 || path != expected {
		return podmanAggregatePolicy{}, ErrBackendUnavailable
	}
	dir := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(path, "/"))
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return podmanAggregatePolicy{}, ErrBackendUnavailable
	}
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return podmanAggregatePolicy{}, err
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	var fs syscall.Statfs_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return podmanAggregatePolicy{}, err
	}
	if err := syscall.Fstatfs(fd, &fs); err != nil || fs.Type != 0x63677270 {
		return podmanAggregatePolicy{}, ErrBackendUnavailable
	}
	if err := checkPodmanAggregateLimits(path); err != nil {
		return podmanAggregatePolicy{}, err
	}
	var after syscall.Stat_t
	if err := syscall.Stat(dir, &after); err != nil || after.Dev != st.Dev || after.Ino != st.Ino {
		return podmanAggregatePolicy{}, ErrBackendUnavailable
	}
	identity := bytesDigest([]byte(fmt.Sprintf("bibliomatics-podman-aggregate-v1\x00%s\x00%d\x00%d", path, st.Dev, st.Ino)))
	return podmanAggregatePolicy{Cgroup: path, Identity: identity}, nil
}

func (b podmanParserExperiment) verifyAggregate() error {
	if b.aggregate == (podmanAggregatePolicy{}) {
		return nil
	}
	if !b.aggregate.valid(b.storage) {
		return ErrQuarantined
	}
	actual, err := observePodmanAggregate(b.aggregate.Cgroup)
	if err != nil || actual != b.aggregate {
		return errors.Join(ErrQuarantined, err)
	}
	return nil
}
