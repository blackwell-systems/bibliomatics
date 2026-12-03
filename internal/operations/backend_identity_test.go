package operations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeExecutableIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime")
	raw := []byte("reviewed runtime fixture")
	if err := os.WriteFile(path, raw, 0700); err != nil {
		t.Fatal(err)
	}
	want := bytesDigest(raw)
	if err := verifyRuntimeExecutable(path, want); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", digest("a")} {
		if err := verifyRuntimeExecutable(path, bad); !errors.Is(err, ErrBackendUnavailable) {
			t.Fatal("accepted invalid runtime identity", err)
		}
	}
	if err := os.WriteFile(path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := verifyRuntimeExecutable(path, want); !errors.Is(err, ErrBackendUnavailable) {
		t.Fatal("accepted replaced runtime", err)
	}
}

func TestBackendSelectionFailsClosed(t *testing.T) {
	for _, b := range []backendIdentity{
		{Kind: "unknown", PolicyVersion: 1, ExecutableSHA256: digest("a"), RuntimeScopeSHA256: digest("b")},
		{Kind: "podman", PolicyVersion: 1, ExecutableSHA256: digest("a"), RuntimeScopeSHA256: digest("b")},
		{Kind: "docker", PolicyVersion: 2, ExecutableSHA256: digest("a"), RuntimeScopeSHA256: digest("b")},
		{Kind: "docker", PolicyVersion: 1, ExecutableSHA256: digest("a")},
		{ExecutableSHA256: digest("a")},
	} {
		p := parserProfile{imageID: "sha256:" + digest("c"), entry: "book.adoc", backend: b}
		if p.valid() || selectedParserBackend(p) != nil {
			t.Fatal("unsupported backend silently selected", b)
		}
	}
}
