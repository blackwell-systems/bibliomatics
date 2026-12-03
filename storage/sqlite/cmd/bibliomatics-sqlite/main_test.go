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

func TestMigrationRefusalBeforeMutation(t *testing.T) {
	root := t.TempDir()
	parent := t.TempDir()
	source := filepath.Join(parent, "source")
	stage := filepath.Join(parent, "stage")
	base := []string{"migrate", "filesystem-to-sqlite", "--root", root, "--store", source, "--image-id", "sha256:" + strings.Repeat("a", 64), "--entry", "book.adoc", "--input", "book.adoc", "--allow", "parse", "--stage", stage, "--destination", stage + ".sqlite"}
	for _, extra := range [][]string{nil, {"--confirm", "wrong"}, {"--confirm", "retire-filesystem-source", "--backend", "podman"}} {
		var out, errs bytes.Buffer
		if code := run(append(append([]string(nil), base...), extra...), &out, &errs); code != 2 || out.Len() != 0 {
			t.Fatal(code, out.String(), errs.String())
		}
		for _, path := range []string{source, stage, stage + ".sqlite"} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("refused migration mutated path", err)
			}
		}
	}
}
