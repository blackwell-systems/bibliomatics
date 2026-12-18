//go:build linux || darwin

package cache

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestOutputLockExcludesStandaloneWriters(t *testing.T) {
	root, req := renderFixture(t)
	release, err := lockOutput(root, req.Output)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err == nil {
		release()
		t.Fatal("accepted a competing writer of the same output")
	}
	release()
	if _, err := os.Stat(filepath.Join(string(root), legacyLockDirectory)); !os.IsNotExist(err) {
		t.Fatal("created the legacy root lock directory:", err)
	}
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestOutputLockHonorsLegacyRootLock(t *testing.T) {
	// An older build locks <root>/.bibliomatics-render-locks/<sha256(absolute output)>.lock.
	root, req := renderFixture(t)
	dir := filepath.Join(string(root), legacyLockDirectory)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	output, err := root.Resolve("", req.Output)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, outputLockName(output)), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err == nil {
		f.Close()
		t.Fatal("ignored a writer holding the legacy lock")
	}
	f.Close()
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	// The sidecar lock was released: a second writer may now take it.
	release, err := lockOutput(root, req.Output)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestOutputLockBesideCacheMetadata(t *testing.T) {
	root, req := renderFixture(t)
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(entries(t, filepath.Join(string(root), "build")), ","); got != "out,out.cache.json,out.cache.lock" {
		t.Fatalf("output directory holds %s", got)
	}
}
