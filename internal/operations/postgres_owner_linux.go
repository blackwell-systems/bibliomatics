//go:build linux

package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A local owner identity is not a distributed fencing token. Never clone,
// relocate or transfer this store; a new host must not recover its runtime.
func bindPostgresLocalOwner(dir string, lock *os.File, deployment string) (string, error) {
	return bindPostgresLocalOwnerAt(dir, lock, deployment, "owner.lock")
}

func bindPostgresLocalOwnerAt(dir string, lock *os.File, deployment, name string) (string, error) {
	if !postgresDeploymentValid(deployment) || lock == nil || (name != "owner.lock" && name != migrationPendingOwner) {
		return "", ErrInvalid
	}
	st, err := lock.Stat()
	if err != nil || !privateFile(st) {
		return "", ErrInvalid
	}
	pathInfo, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || !os.SameFile(st, pathInfo) {
		return "", ErrInvalid
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		return "", err
	}
	switch fs.Type {
	case 0xef53, 0x58465342, 0x9123683e: // ext4, XFS, Btrfs
	default:
		return "", ErrDenied
	}
	machine, err := os.ReadFile("/etc/machine-id")
	if err != nil || len(machine) > 64 {
		return "", ErrInvalid
	}
	id := strings.TrimSpace(string(machine))
	if len(id) != 32 || !postgresDeploymentValid(id+id) {
		return "", ErrInvalid
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return "", ErrInvalid
	}
	raw, err := json.Marshal(struct {
		Version                    int
		Deployment, Machine, Store string
		Device, Inode              uint64
		UID                        uint32
	}{1, deployment, id, dir, uint64(owner.Dev), owner.Ino, owner.Uid})
	if err != nil {
		return "", err
	}
	return bytesDigest(raw), nil
}
