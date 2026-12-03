//go:build linux

package operations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPodmanBoundedStoragePolicy(t *testing.T) {
	scope := podmanScope{Home: "/private/home", GraphRoot: "/private/graph", RunRoot: "/private/run"}
	p := parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc", podman: scope,
		backend: backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: digest("b"), RuntimeScopeSHA256: digest("c")}}
	p.podmanStorage = podmanStoragePolicy{Mount: "/private", Envelope: storageEnvelope{Identity: digest("d"), Bytes: 1 << 30, Inodes: 16384}}
	if !p.valid() {
		t.Fatal("valid bounded profile rejected")
	}
	bad := p
	bad.podman.RunRoot = "/other/run"
	if bad.valid() {
		t.Fatal("runtime root outside envelope accepted")
	}
	bad = p
	bad.podmanStorage.Envelope.Inodes = 0
	if bad.valid() {
		t.Fatal("invalid storage identity accepted")
	}
	bad = p
	bad.backend = backendIdentity{}
	bad.podman = podmanScope{}
	if bad.valid() {
		t.Fatal("Docker inherited Podman storage policy")
	}
}

// The disposable ext4 fixture is provisioned by CI and holds already-loaded
// images. Pressure is introduced by the test operator, never a manuscript.
func TestPodmanPhysicalStorage(t *testing.T) {
	mount := os.Getenv("BOOKTOOL_PODMAN_STORAGE_MOUNT")
	if mount == "" {
		t.Skip("requires disposable dedicated ext4 runtime mount")
	}
	ctx := context.Background()
	initial, err := inspectStorageEnvelope(mount)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Bytes > 7<<30 || initial.Inodes > 200000 ||
		initial.AvailableBytes < 2*podmanStorageHeadroomBytes ||
		initial.AvailableInodes < 2*podmanStorageHeadroomInodes {
		t.Fatal("unexpected disposable mount capacity", initial)
	}
	scope := podmanScope{Home: filepath.Join(mount, "home"), GraphRoot: filepath.Join(mount, "graph"), RunRoot: filepath.Join(mount, "run")}
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := observePodmanScope(ctx, scope, executable)
	if err != nil {
		t.Fatal(err)
	}
	legacy, cfg := managedFixture(t, os.Getenv("BOOKTOOL_PODMAN_PARSER_IMAGE"))
	p := legacy.profile
	p.backend = backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: executable, RuntimeScopeSHA256: identity}
	p.podman = scope
	_, unbounded, err := parserRegistration(legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil {
		t.Fatal(err)
	}
	p.podmanStorage = podmanStoragePolicy{Mount: mount, Envelope: initial.storageEnvelope}
	_, reg, err := parserRegistration(legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil || reg.PlanSHA256 == unbounded.PlanSHA256 {
		t.Fatal("storage policy not bound to plan", err)
	}
	cfg.Registrations[0] = reg
	dir := filepath.Join(t.TempDir(), "bounded-jobs")
	s, err := createStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := newManagedParser(s, legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil {
		t.Fatal(err)
	}
	b := selectedParserBackend(p).(podmanParserExperiment)
	wrong := b
	wrong.storage.Envelope.Identity = digest("0")
	if err := wrong.verifyStorage(false); !errors.Is(err, ErrQuarantined) {
		t.Fatal("changed mount identity accepted", err)
	}
	downgrade := p
	downgrade.podmanStorage = podmanStoragePolicy{}
	if _, err := newManagedParser(s, m.root, downgrade, m.names, m.limits, m.operation); !errors.Is(err, ErrDenied) {
		t.Fatal("storage downgrade accepted", err)
	}
	input, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"blocks", "inodes"} {
		t.Run(mode, func(t *testing.T) {
			fill, err := os.MkdirTemp(mount, "pressure-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(fill)
			got, err := inspectStorageEnvelope(mount)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "blocks":
				f, err := os.OpenFile(filepath.Join(fill, "allocated"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				// Real allocation beyond the filesystem ceiling must fail.
				err = syscall.Fallocate(int(f.Fd()), 0, 0, int64(got.Bytes)+(1<<20))
				if !errors.Is(err, syscall.ENOSPC) {
					f.Close()
					t.Fatal("physical block ceiling not observed", err)
				}
				if err := f.Truncate(0); err != nil {
					f.Close()
					t.Fatal(err)
				}
				got, err = inspectStorageEnvelope(mount)
				if err != nil || got.AvailableBytes <= podmanStorageHeadroomBytes/2 {
					f.Close()
					t.Fatal("unexpected free bytes", got, err)
				}
				size := (got.AvailableBytes - podmanStorageHeadroomBytes/2) / 4096 * 4096
				err = syscall.Fallocate(int(f.Fd()), 0, 0, int64(size))
				closeErr := f.Close()
				if err != nil || closeErr != nil {
					t.Fatal("pressure allocation failed", err, closeErr)
				}
			case "inodes":
				if got.AvailableInodes < podmanStorageHeadroomInodes {
					t.Fatal("unexpected inode pressure")
				}
				count := got.AvailableInodes - podmanStorageHeadroomInodes/2
				for i := uint64(0); i < count; i++ {
					f, err := os.OpenFile(filepath.Join(fill, fmt.Sprint(i)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
					if err != nil {
						t.Fatal(err)
					}
					if err := f.Close(); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := b.verifyStorage(true); !errors.Is(err, ErrCapacity) {
				t.Fatal("runtime headroom not enforced", err)
			}
			if err := b.verifyStorage(false); err != nil {
				t.Fatal("capacity pressure changed identity", err)
			}
			req := request("podman-pressure-" + mode)
			req.InputSHA256 = input.Digest()
			j, replay, err := m.admit(ctx, req)
			if err != nil || replay {
				t.Fatal(j, replay, err)
			}
			done, err := m.run(ctx, j.ID)
			if !errors.Is(err, ErrCapacity) || done.State != Failed || done.ContainerID != "" ||
				done.DaemonSHA256 != "" || done.Reservation != nil {
				t.Fatal("pressure permitted runtime creation or leaked charge", done, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "work-"+j.ID)); !os.IsNotExist(err) {
				t.Fatal("failed attempt left staging", err)
			}
			if err := os.RemoveAll(fill); err != nil {
				t.Fatal(err)
			}
			if current, err := b.list(ctx); err != nil || current != "" {
				t.Fatal("pressure created container", current, err)
			}
			if err := b.verifyStorage(true); err != nil {
				t.Fatal("capacity did not recover", err)
			}
		})
	}
	req := request("podman-storage-success")
	req.InputSHA256 = input.Digest()
	j, replay, err := m.admit(ctx, req)
	if err != nil || replay {
		t.Fatal(j, replay, err)
	}
	done, err := m.run(ctx, j.ID)
	if err != nil || done.State != Succeeded || done.Reservation != nil {
		t.Fatal("bounded execution failed after reclaim", done, err)
	}
	first, err := m.inspectResult(ctx, j.ID)
	if err != nil || first.Status != "current" {
		t.Fatal(first.Status, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	m, err = newManagedParser(reopened, legacy.root, p, legacy.names, legacy.limits, legacy.operation)
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.inspectResult(ctx, j.ID)
	if err != nil || first.ReceiptSHA256 != second.ReceiptSHA256 {
		t.Fatal("bounded receipt changed after restart", err)
	}
}
