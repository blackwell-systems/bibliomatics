//go:build linux

package operations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestDedicatedStorageExhaustion(t *testing.T) {
	root := os.Getenv("BOOKTOOL_TEST_STORAGE_MOUNT")
	if root == "" {
		t.Skip("requires disposable dedicated ext4 mount")
	}
	initial, err := inspectStorageEnvelope(root)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Bytes > 128<<20 || initial.Inodes > 512 || initial.Bytes < 16<<20 {
		t.Fatal("not the bounded disposable test filesystem", initial)
	}
	for _, mode := range []string{"blocks", "inodes"} {
		t.Run(mode, func(t *testing.T) {
			dir := filepath.Join(root, "jobs-"+mode)
			cfg := config(Parse)
			cfg.Storage = &initial.storageEnvelope
			s, err := createStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			defer s.Close()
			// Mutating the original configuration cannot change the open store.
			changed := *cfg.Storage
			cfg.Storage.Bytes++
			if s.cfg.Storage.Bytes != changed.Bytes {
				t.Fatal("storage configuration was not copied")
			}
			cfg.Storage.Bytes = changed.Bytes
			req := request("storage-original-001")
			j, replay, err := s.Admit(req, req.InputSHA256)
			if err != nil || replay {
				t.Fatal(j, replay, err)
			}
			fill, err := os.MkdirTemp(root, "exhaust-"+mode+"-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(fill)
			switch mode {
			case "blocks":
				p := filepath.Join(fill, "blocks")
				f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				err = syscall.Fallocate(int(f.Fd()), 0, 0, int64(initial.Bytes)+1<<20)
				if !errors.Is(err, syscall.ENOSPC) {
					f.Close()
					t.Fatal("expected physical allocation refusal", err)
				}
				// Consume remaining blocks in filesystem-block-sized extents.
				for i := int64(0); i < int64(initial.Bytes)/4096+1; i++ {
					err = syscall.Fallocate(int(f.Fd()), 0, i*4096, 4096)
					if errors.Is(err, syscall.ENOSPC) {
						break
					}
					if err != nil {
						f.Close()
						t.Fatal(err)
					}
				}
				if closeErr := f.Close(); closeErr != nil {
					t.Fatal(closeErr)
				}
				if !errors.Is(err, syscall.ENOSPC) {
					t.Fatal("block exhaustion not observed")
				}
			case "inodes":
				var exhausted bool
				for i := uint64(0); i <= initial.Inodes; i++ {
					f, err := os.OpenFile(filepath.Join(fill, fmt.Sprintf("%d", i)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
					if errors.Is(err, syscall.ENOSPC) {
						exhausted = true
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					if err := f.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if !exhausted {
					t.Fatal("inode exhaustion not observed")
				}
			}
			got, err := inspectStorageEnvelope(root)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "blocks" && got.AvailableBytes >= maxStateBytes || mode == "inodes" && got.AvailableInodes != 0 {
				t.Fatal("expected exhausted resource", got)
			}
			other := request("storage-refused-0001")
			if _, _, err := s.Admit(other, other.InputSHA256); !errors.Is(err, ErrCapacity) {
				t.Fatal("new admission not denied", err)
			}
			if prior, replay, err := s.Admit(req, req.InputSHA256); err != nil || !replay || prior.ID != j.ID {
				t.Fatal("existing replay lost", prior, replay, err)
			}
			// A state write under actual exhaustion must not acknowledge success.
			if _, err := s.begin(j.ID, req.InputSHA256); !errors.Is(err, ErrQuarantined) {
				t.Fatal("uncertain state write was not quarantined", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(fill); err != nil {
				t.Fatal(err)
			}
			reopened, err := openStore(dir, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			prior, replay, err := reopened.Admit(req, req.InputSHA256)
			if err != nil || !replay || prior.ID != j.ID || prior.State != Interrupted {
				t.Fatal("recovered uncertain job incorrectly", prior, replay, err)
			}
			if _, _, err := reopened.Admit(other, other.InputSHA256); !errors.Is(err, ErrQuarantined) {
				t.Fatal("new admission after recovery", err)
			}
			if err := reopened.Close(); err != nil {
				t.Fatal(err)
			}
			changed = *cfg.Storage
			changed.Inodes++
			cfg.Storage = &changed
			if other, err := openStore(dir, cfg); err == nil {
				other.Close()
				t.Fatal("accepted a changed storage envelope")
			}
		})
	}
}
