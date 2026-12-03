//go:build linux

package operations

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestStorageEnvelopeHeadroom(t *testing.T) {
	want := storageEnvelope{Identity: strings.Repeat("a", 64), Bytes: 4096, Inodes: 32}
	got := storageObservation{storageEnvelope: want, AvailableBytes: 2048, AvailableInodes: 16}
	if err := checkStorageHeadroom(want, got, 2048, 16); err != nil {
		t.Fatal(err)
	}
	for _, demand := range [][2]uint64{{2049, 16}, {2048, 17}, {math.MaxUint64, 1}} {
		if err := checkStorageHeadroom(want, got, demand[0], demand[1]); !errors.Is(err, ErrCapacity) {
			t.Fatal("exhaustion accepted", demand, err)
		}
	}
	for _, changed := range []storageObservation{
		{storageEnvelope: storageEnvelope{Identity: strings.Repeat("b", 64), Bytes: 4096, Inodes: 32}},
		{storageEnvelope: storageEnvelope{Identity: want.Identity, Bytes: 8192, Inodes: 32}},
		{storageEnvelope: storageEnvelope{Identity: want.Identity, Bytes: 4096, Inodes: 64}},
		{storageEnvelope: want, AvailableBytes: 4097},
		{storageEnvelope: want, AvailableInodes: 33},
	} {
		if err := checkStorageHeadroom(want, changed, 0, 0); !errors.Is(err, ErrBackendUnavailable) {
			t.Fatal("changed envelope accepted", changed, err)
		}
	}
	if err := checkStorageHeadroom(storageEnvelope{}, storageObservation{}, 0, 0); !errors.Is(err, ErrBackendUnavailable) {
		t.Fatal("empty envelope accepted", err)
	}
	if n, err := storageBytes(4, 4096); err != nil || n != 16384 {
		t.Fatal(n, err)
	}
	for _, input := range [][2]uint64{{1, 0}, {math.MaxUint64, 2}} {
		if _, err := storageBytes(input[0], input[1]); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid arithmetic accepted", input, err)
		}
	}
}

func TestStorageMountSelection(t *testing.T) {
	const root = "10 1 8:1 / / rw - ext4 /dev/sda1 rw\n"
	const good = "20 10 8:2 / /srv/book\\040jobs rw,nosuid - ext4 /dev/sdb rw\n"
	const path = "/srv/book jobs"
	m, err := selectStorageMount(strings.NewReader(root+good), path, "20")
	if err != nil || m.path != path || m.device != "8:2" {
		t.Fatal(m, err)
	}
	for name, fixture := range map[string]string{
		"missing":       root,
		"subtree bind":  root + strings.Replace(good, "8:2 / ", "8:2 /subdir ", 1),
		"wrong fs":      root + strings.Replace(good, "ext4", "tmpfs", 1),
		"readonly":      root + strings.Replace(good, "rw,nosuid", "ro,nosuid", 1),
		"superblock ro": root + strings.Replace(good, "/dev/sdb rw", "/dev/sdb ro", 1),
		"child mount":   root + good + "21 20 0:3 / /srv/book\\040jobs/child rw - tmpfs tmpfs rw\n",
		"alias":         root + good + "21 10 8:2 / /other rw - ext4 /dev/sdb rw\n",
		"overmount":     root + good + strings.Replace(strings.Replace(good, "20 10", "21 10", 1), "8:2", "8:3", 1),
		"malformed":     root + good + "invalid\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := selectStorageMount(strings.NewReader(fixture), path, "20"); err == nil {
				t.Fatal("unsupported mount accepted")
			}
		})
	}
	if _, err := selectStorageMount(strings.NewReader(root+good), path, "21"); err == nil {
		t.Fatal("mismatched open descriptor accepted")
	}
	if _, err := selectStorageMount(strings.NewReader(root+good), "/", "10"); err == nil {
		t.Fatal("host root accepted")
	}
}

func TestStorageEnvelopeRejectsOrdinaryDirectory(t *testing.T) {
	if _, err := inspectStorageEnvelope(t.TempDir()); err == nil {
		t.Fatal("ordinary directory accepted as dedicated filesystem")
	}
}
