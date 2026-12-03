//go:build linux && cgo

package sqlite

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

// Only the dedicated disposable ext4 fixture invokes this test. It
// establishes actual provider refusal under ENOSPC, not an integrated
// physical storage reservation or a general SQLite capacity formula.
func TestSQLitePhysicalExhaustion(t *testing.T) {
	mount := os.Getenv("BIBLIOMATICS_SQLITE_PRESSURE_MOUNT")
	if mount == "" {
		t.Skip("requires disposable capacity-limited ext4 mount")
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(mount, &fs); err != nil {
		t.Fatal(err)
	}
	if fs.Type != 0xef53 || fs.Blocks*uint64(fs.Bsize) > 64<<20 {
		t.Fatal("not the small disposable ext4 fixture")
	}
	ctx := context.Background()
	dir := filepath.Join(mount, "jobs")
	s, first := seed(t, dir)
	pressure := filepath.Join(mount, "pressure")
	f, err := os.OpenFile(pressure, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = f.Close()
		_ = os.Remove(pressure)
	})
	var offset int64
	for _, chunk := range []int64{1 << 20, 4096} {
		for {
			err := syscall.Fallocate(int(f.Fd()), 0, offset, chunk)
			if errors.Is(err, syscall.ENOSPC) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			offset += chunk
			if offset > 64<<20 {
				t.Fatal("unexpectedly unbounded fixture")
			}
		}
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	next := generation(t, 2, bytes.Repeat([]byte{0x7a}, persistence.MaxGenerationBytes))
	out, err := s.CompareAndCommit(ctx, first.Identity, next)
	if err == nil || out == persistence.Committed {
		t.Fatal("publication acknowledged on exhausted filesystem", out, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(pressure); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Load(ctx)
	if err != nil || got.Identity != first.Identity || !bytes.Equal(got.Bytes, first.Bytes) {
		t.Fatal("old generation not recovered after capacity failure", err)
	}
	if out, err := reopened.CompareAndCommit(ctx, first.Identity, next); out != persistence.Committed || err != nil {
		t.Fatal("fresh reviewed transaction after pressure removal failed", out, err)
	}
}
