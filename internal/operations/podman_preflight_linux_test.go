//go:build linux

package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPodmanInfoContract(t *testing.T) {
	scope := podmanScope{Home: "/private/home", GraphRoot: "/private/graph", RunRoot: "/private/run"}
	valid := `{"host":{"os":"linux","cgroupManager":"systemd","cgroupVersion":"v2","serviceIsRemote":false,"security":{"rootless":true,"seccompEnabled":true}},"store":{"graphRoot":"/private/graph","runRoot":"/private/run","graphDriverName":"vfs","transientStore":false},"version":{"Version":"5.0.0"}}`
	if _, err := validatePodmanInfo([]byte(valid), scope); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{
		{`"serviceIsRemote":false,`, ""},
		{`"serviceIsRemote":false`, `"serviceIsRemote":true`},
		{`"rootless":true`, `"rootless":false`},
		{`"seccompEnabled":true`, `"seccompEnabled":false`},
		{`"v2"`, `"v1"`},
		{`"systemd"`, `"cgroupfs"`},
		{`"/private/graph"`, `"/other/graph"`},
		{`"/private/run"`, `"/other/run"`},
		{`"vfs"`, `"overlay"`},
		{`"transientStore":false`, `"transientStore":true`},
	} {
		raw := strings.Replace(valid, pair[0], pair[1], 1)
		if _, err := validatePodmanInfo([]byte(raw), scope); !errors.Is(err, ErrBackendUnavailable) {
			t.Fatal("accepted mismatched runtime observation", pair, err)
		}
	}
	args := podmanInfoArgs(scope)
	if !slices.Contains(args, "--remote=false") || !slices.Contains(args, "--storage-driver=vfs") ||
		!slices.Equal(args[len(args)-3:], []string{"info", "--format", "json"}) {
		t.Fatal("unexpected inspection invocation", args)
	}
}

func podmanTestScope(t *testing.T) podmanScope {
	t.Helper()
	parent := t.TempDir()
	scope := podmanScope{Home: filepath.Join(parent, "home"), GraphRoot: filepath.Join(parent, "graph"), RunRoot: filepath.Join(parent, "run")}
	for _, dir := range []string{scope.Home, scope.GraphRoot, scope.RunRoot} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	return scope
}

func TestPodmanPrivateScope(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires nonroot owner")
	}
	scope := podmanTestScope(t)
	if !scope.valid(os.Geteuid()) {
		t.Fatal("private scope rejected")
	}
	if err := os.Chmod(scope.GraphRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if scope.valid(os.Geteuid()) {
		t.Fatal("nonprivate storage accepted")
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(scope.RunRoot, link); err != nil {
		t.Fatal(err)
	}
	if privatePodmanDirectory(link, os.Geteuid()) {
		t.Fatal("alias accepted")
	}
}

func TestLocalPodmanPreflight(t *testing.T) {
	if os.Getenv("BOOKTOOL_TEST_PODMAN_PREFLIGHT") != "1" {
		t.Skip("requires disposable Linux rootless Podman installation")
	}
	scope := podmanTestScope(t)
	digest, err := runtimeExecutableDigest(podmanExecutable)
	if err != nil {
		t.Fatal(err)
	}
	info, err := inspectLocalPodman(context.Background(), scope, digest)
	if err != nil {
		t.Fatal("actual rootless local Podman observation rejected", err)
	}
	t.Log("observed local rootless Podman version", info.Version.Version)
	if _, err := inspectLocalPodman(context.Background(), scope, strings.Repeat("0", 64)); !errors.Is(err, ErrBackendUnavailable) {
		t.Fatal("wrong executable accepted", err)
	}
}

func TestPodmanNestedScopeDenied(t *testing.T) {
	valid := podmanScope{Home: "/private/home", GraphRoot: "/private/graph", RunRoot: "/private/run"}
	if !valid.disjoint() {
		t.Fatal("distinct sibling roots rejected")
	}
	for _, scope := range []podmanScope{
		{Home: "/private", GraphRoot: "/private/graph", RunRoot: "/other/run"},
		{Home: "/private/home", GraphRoot: "/private/graph", RunRoot: "/private/graph/run"},
		{Home: "/private/home", GraphRoot: "/private/home", RunRoot: "/private/run"},
	} {
		p := parserProfile{imageID: "sha256:" + digest("a"), entry: "book.adoc", podman: scope,
			backend: backendIdentity{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: digest("b"), RuntimeScopeSHA256: digest("c")}}
		if scope.disjoint() || p.valid() || scope.valid(os.Geteuid()) {
			t.Fatal("overlapping runtime scope accepted", scope)
		}
	}
}
