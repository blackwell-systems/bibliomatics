//go:build linux

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/persistence"
)

func TestLauncherRefusesUnsafeSelection(t *testing.T) {
	t.Setenv("BIBLIOMATICS_POSTGRES_DSN", "postgres://user:private-fixture@localhost/db?sslmode=disable")
	t.Setenv("BIBLIOMATICS_POSTGRES_SCOPE", "fixture")
	t.Setenv("BIBLIOMATICS_POSTGRES_DEPLOYMENT", strings.Repeat("a", 64))
	root := t.TempDir()
	store := filepath.Join(t.TempDir(), "store")
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	base := []string{"jobs", "init", "--root", root, "--store", store, "--image-id", "sha256:" + strings.Repeat("b", 64), "--entry", "book.adoc", "--input", "book.adoc", "--allow", "parse"}
	for _, tc := range []struct {
		extra []string
		code  int
	}{
		{nil, 2},
		{[]string{"--state-provider", "sqlite"}, 2},
		{[]string{"--state-provider", "postgres", "--backend", "podman"}, 2},
		{[]string{"--state-provider", "postgres"}, 1},
	} {
		var out, errs bytes.Buffer
		if code := run(append(append([]string(nil), base...), tc.extra...), &out, &errs); code != tc.code || out.Len() != 0 || strings.Contains(errs.String(), "private-fixture") {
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
	if got := redact(errors.Join(persistence.ErrAbsent, errors.New("private-fixture"))); got != persistence.ErrAbsent {
		t.Fatal("absence sentinel lost", got)
	}
}
