//go:build linux

package operations

import (
	"context"
	"os"
	"testing"
)

func TestPodmanIDMap(t *testing.T) {
	valid := "         0       1000          1\n         1     100000      65536\n"
	if got, err := parsePodmanIDMap([]byte(valid), 1000); err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	for _, bad := range []string{
		"", "0 1000 1", "0 0 1\n1 100000 65536",
		"0 1001 1\n1 100000 65536", "0 1000 1\n1 1000 2",
		"0 1000 1\n0 100000 2", "0 1000 1\n1 4294967294 2",
		"0 1000 1\n1 100000 0", "0 1000 1\n1 100000 1 extra",
	} {
		if _, err := parsePodmanIDMap([]byte(bad), 1000); err == nil {
			t.Fatal("accepted unsafe map", bad)
		}
	}
}

func TestPodmanScopeObservation(t *testing.T) {
	if os.Getenv("BOOKTOOL_TEST_PODMAN_PREFLIGHT") != "1" {
		t.Skip("requires disposable rootless runtime")
	}
	ctx := context.Background()
	scope := podmanTestScope(t)
	executable, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	first, err := observePodmanScope(ctx, scope, executable)
	if err != nil || !digestPattern.MatchString(first) {
		t.Fatal("rootless scope observation failed", err)
	}
	second, err := observePodmanScope(ctx, scope, executable)
	if err != nil || second != first {
		t.Fatal("scope identity changed without a scope change", err)
	}
	other := podmanTestScope(t)
	changed, err := observePodmanScope(ctx, other, executable)
	if err != nil || changed == first {
		t.Fatal("distinct storage scope inherited identity", err)
	}
	t.Log("actual rootless UID/GID maps and scope stability verified")
}
