//go:build linux

package operations

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// verifyStoreStorage binds the immediate store parent to the dedicated mount.
// Headroom is checked only for new admissions; recovery must remain possible
// after space is reclaimed. It is not a physical allocation.
func verifyStoreStorage(dir string, want *storageEnvelope, admission bool) error {
	if admission {
		return verifyStorageDemand(dir, want, maxStateBytes+(1<<20), 32)
	}
	return verifyStorageDemand(dir, want, 0, 0)
}

func verifyStorageDemand(dir string, want *storageEnvelope, bytes, inodes uint64) error {
	if want == nil {
		return nil
	}
	got, err := inspectStorageEnvelope(filepath.Dir(dir))
	if err != nil {
		return err
	}
	return checkStorageHeadroom(*want, got, bytes, inodes)
}

type storageObservation struct {
	storageEnvelope
	AvailableBytes  uint64
	AvailableInodes uint64
}

func storageBytes(blocks, fragment uint64) (uint64, error) {
	if fragment == 0 || blocks > math.MaxUint64/fragment {
		return 0, ErrInvalid
	}
	return blocks * fragment, nil
}

// checkStorageHeadroom is a diagnostic, not an allocation or a reservation.
// The caller must account for overlapping writes, metadata and retained data.
func checkStorageHeadroom(want storageEnvelope, got storageObservation, bytes, inodes uint64) error {
	if !digestPattern.MatchString(want.Identity) || want.Bytes == 0 || want.Inodes == 0 ||
		want != got.storageEnvelope || got.AvailableBytes > got.Bytes || got.AvailableInodes > got.Inodes {
		return ErrBackendUnavailable
	}
	if bytes > got.AvailableBytes || inodes > got.AvailableInodes {
		return ErrCapacity
	}
	return nil
}

type storageMount struct {
	id     string
	device string
	root   string
	path   string
	rw     bool
	fs     string
}

func decodeStorageMountPath(raw string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			out.WriteByte(raw[i])
			continue
		}
		if i+3 >= len(raw) {
			return "", ErrInvalid
		}
		switch raw[i+1 : i+4] {
		case "040":
			out.WriteByte(' ')
		case "011":
			out.WriteByte('\t')
		case "012":
			out.WriteByte('\n')
		case "134":
			out.WriteByte('\\')
		default:
			return "", ErrInvalid
		}
		i += 3
	}
	return out.String(), nil
}

// A dedicated mount must be the whole filesystem, not a bind of a subtree,
// and have no aliases or child mounts visible in this mount namespace.
func selectStorageMount(reader io.Reader, path, id string) (storageMount, error) {
	scan := bufio.NewScanner(reader)
	var mounts []storageMount
	for scan.Scan() {
		if len(mounts) >= 16384 {
			return storageMount{}, ErrBackendUnavailable
		}
		fields := strings.Fields(scan.Text())
		sep := -1
		for i := 6; i < len(fields); i++ {
			if fields[i] == "-" {
				sep = i
				break
			}
		}
		if sep < 6 || len(fields) != sep+4 {
			return storageMount{}, ErrBackendUnavailable
		}
		root, err := decodeStorageMountPath(fields[3])
		if err != nil {
			return storageMount{}, err
		}
		point, err := decodeStorageMountPath(fields[4])
		if err != nil {
			return storageMount{}, err
		}
		rw := strings.HasPrefix(fields[5]+",", "rw,") && strings.HasPrefix(fields[sep+3]+",", "rw,")
		mounts = append(mounts, storageMount{id: fields[0], device: fields[2], root: root, path: point, rw: rw, fs: fields[sep+1]})
	}
	if err := scan.Err(); err != nil {
		return storageMount{}, err
	}
	var selected storageMount
	for _, m := range mounts {
		if m.path == path {
			if selected.id != "" {
				return storageMount{}, ErrBackendUnavailable
			}
			selected = m
		}
	}
	if path == "/" || id == "" || selected.id != id || selected.root != "/" || selected.fs != "ext4" || !selected.rw {
		return storageMount{}, ErrBackendUnavailable
	}
	for _, m := range mounts {
		if m.id != selected.id && (m.device == selected.device || strings.HasPrefix(m.path, path+"/")) {
			return storageMount{}, ErrBackendUnavailable
		}
	}
	return selected, nil
}

// inspectStorageEnvelope checks an existing dedicated ext4 mount on a trusted
// Linux host. The operator must separately provision non-thin backing storage,
// prevent external writes and keep the mount stable. A remount requires review.
// No mount, format, quota, or privilege-changing operations are performed.
func inspectStorageEnvelope(path string) (storageObservation, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" || os.Geteuid() == 0 {
		return storageObservation{}, ErrInvalid
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return storageObservation{}, ErrBackendUnavailable
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return storageObservation{}, err
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return storageObservation{}, err
	}
	if st.Uid != uint32(os.Geteuid()) || st.Mode&07777 != 0700 {
		return storageObservation{}, ErrBackendUnavailable
	}
	info, err := os.ReadFile("/proc/self/fdinfo/" + strconv.Itoa(fd))
	if err != nil {
		return storageObservation{}, err
	}
	var id string
	for _, line := range strings.Split(string(info), "\n") {
		if value, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			id = strings.TrimSpace(value)
		}
	}
	if n, err := strconv.ParseUint(id, 10, 64); err != nil || n == 0 {
		return storageObservation{}, ErrBackendUnavailable
	}
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return storageObservation{}, err
	}
	defer f.Close()
	mount, err := selectStorageMount(f, path, id)
	if err != nil {
		return storageObservation{}, err
	}
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(fd, &fs); err != nil {
		return storageObservation{}, err
	}
	if fs.Type != 0xef53 || fs.Frsize != 4096 || fs.Blocks == 0 || fs.Files == 0 ||
		fs.Bavail > fs.Blocks || fs.Ffree > fs.Files {
		return storageObservation{}, ErrBackendUnavailable
	}
	total, err := storageBytes(fs.Blocks, uint64(fs.Frsize))
	if err != nil {
		return storageObservation{}, err
	}
	available, err := storageBytes(fs.Bavail, uint64(fs.Frsize))
	if err != nil {
		return storageObservation{}, err
	}
	identity := bytesDigest([]byte(fmt.Sprintf("booktool-storage-v1\x00%s\x00%s\x00%s\x00%v\x00%d\x00%d", path, mount.id, mount.device, fs.Fsid, st.Dev, st.Ino)))
	return storageObservation{
		storageEnvelope: storageEnvelope{Identity: identity, Bytes: total, Inodes: fs.Files},
		AvailableBytes:  available, AvailableInodes: fs.Ffree,
	}, nil
}

func dedicatedStoreEnvelope(path string) (*storageEnvelope, error) {
	obs, err := inspectStorageEnvelope(path)
	if err != nil {
		return nil, err
	}
	return &obs.storageEnvelope, nil
}
