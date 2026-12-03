//go:build linux

package operations

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// The rootless user namespace must map its internal root to the nonroot
// host owner. Additional mappings must not include host root, overlap, or
// exceed the Linux ID range. Require at least one subordinate ID range.
// This is a preflight observation, not a container namespace guarantee.
type podmanIDRange struct {
	Inside, Outside, Count uint64
}

func parsePodmanIDMap(raw []byte, owner int) ([]podmanIDRange, error) {
	const end = uint64(1<<32 - 1)
	if owner <= 0 || len(raw) == 0 || len(raw) > controlLimit {
		return nil, ErrBackendUnavailable
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 2 || len(lines) > 340 {
		return nil, ErrBackendUnavailable
	}
	var ranges []podmanIDRange
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, ErrBackendUnavailable
		}
		var n [3]uint64
		for i, field := range fields {
			v, err := strconv.ParseUint(field, 10, 32)
			if err != nil {
				return nil, ErrBackendUnavailable
			}
			n[i] = v
		}
		r := podmanIDRange{n[0], n[1], n[2]}
		if r.Count == 0 || r.Outside == 0 || r.Inside+r.Count > end || r.Outside+r.Count > end {
			return nil, ErrBackendUnavailable
		}
		if len(ranges) == 0 && r != (podmanIDRange{0, uint64(owner), 1}) {
			return nil, ErrBackendUnavailable
		}
		for _, prev := range ranges {
			if r.Inside < prev.Inside+prev.Count && prev.Inside < r.Inside+r.Count ||
				r.Outside < prev.Outside+prev.Count && prev.Outside < r.Outside+r.Count {
				return nil, ErrBackendUnavailable
			}
		}
		ranges = append(ranges, r)
	}
	return ranges, nil
}

type podmanDirectoryID struct {
	Path   string
	Device uint64
	Inode  uint64
}

func podmanDirectoryIdentity(path string, uid int) (podmanDirectoryID, error) {
	if !privatePodmanDirectory(path, uid) {
		return podmanDirectoryID{}, ErrBackendUnavailable
	}
	st, err := os.Lstat(path)
	if err != nil {
		return podmanDirectoryID{}, ErrBackendUnavailable
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(sys.Uid) != uid || !st.IsDir() || st.Mode().Perm() != 0700 {
		return podmanDirectoryID{}, ErrBackendUnavailable
	}
	return podmanDirectoryID{path, uint64(sys.Dev), sys.Ino}, nil
}

// An experimental scope observation binds the runtime executable, version,
// host boot, private storage objects and actual UID/GID maps. A reboot or
// changed directory is deliberately not treated as the same scope. This
// does not authenticate storage contents or prove absence of old attempts.
func observePodmanScope(ctx context.Context, s podmanScope, executable string) (string, error) {
	info, err := inspectLocalPodman(ctx, s, executable)
	if err != nil {
		return "", err
	}
	uid, gid := os.Geteuid(), os.Getegid()
	runtimeDir := "/run/user/" + strconv.Itoa(uid)
	var dirs []podmanDirectoryID
	for _, dir := range []string{s.Home, s.GraphRoot, s.RunRoot, runtimeDir} {
		d, err := podmanDirectoryIdentity(dir, uid)
		if err != nil {
			return "", err
		}
		dirs = append(dirs, d)
	}
	readMap := func(name string, owner int) ([]podmanIDRange, error) {
		args := append(podmanLocalArgs(s), "unshare", "/bin/cat", filepath.Join("/proc/self", name))
		raw, err := podmanProbe(ctx, s, runtimeDir, args, controlLimit)
		if err != nil {
			return nil, err
		}
		return parsePodmanIDMap(raw, owner)
	}
	uids, err := readMap("uid_map", uid)
	if err != nil {
		return "", err
	}
	gids, err := readMap("gid_map", gid)
	if err != nil {
		return "", err
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil || len(strings.TrimSpace(string(boot))) != 36 {
		return "", ErrBackendUnavailable
	}
	for _, expected := range dirs {
		actual, err := podmanDirectoryIdentity(expected.Path, uid)
		if err != nil || actual != expected {
			return "", ErrBackendUnavailable
		}
	}
	raw, err := json.Marshal(struct {
		Version, Executable, Boot string
		UID, GID                   int
		Directories                []podmanDirectoryID
		UIDMap, GIDMap              []podmanIDRange
	}{info.Version.Version, executable, strings.TrimSpace(string(boot)), uid, gid, dirs, uids, gids})
	if err != nil {
		return "", err
	}
	return bytesDigest(append([]byte("bibliomatics-podman-scope-observation-v1\x00"), raw...)), nil
}
