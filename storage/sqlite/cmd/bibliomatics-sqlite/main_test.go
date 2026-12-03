//go:build linux && cgo

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitSQLitePreviewSelection(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(t.TempDir(), "jobs")
	base := []string{"jobs", "init", "--root", root, "--store", store, "--image-id", "sha256:" + strings.Repeat("a", 64), "--entry", "book.adoc", "--input", "book.adoc", "--allow", "parse"}
	for _, tc := range []struct {
		extra []string
		code  int
	}{
		{nil, 2},
		{[]string{"--state-provider", "filesystem"}, 2},
		{[]string{"--state-provider", "sqlite", "--backend", "podman"}, 2},
		{[]string{"--state-provider", "sqlite"}, 1}, // ordinary directory is not a dedicated ext4 mount
	} {
		var out, errs bytes.Buffer
		if code := run(append(append([]string(nil), base...), tc.extra...), &out, &errs); code != tc.code || out.Len() != 0 {
			t.Fatal(tc, code, out.String(), errs.String())
		}
		if _, err := os.Lstat(store); !os.IsNotExist(err) {
			t.Fatal("refused invocation created store", err)
		}
	}
	var out, errs bytes.Buffer
	if code := run([]string{"jobs", "run", "--help"}, &out, &errs); code != 0 || !strings.Contains(errs.String(), "state-provider") {
		t.Fatal(code, out.String(), errs.String())
	}
}
