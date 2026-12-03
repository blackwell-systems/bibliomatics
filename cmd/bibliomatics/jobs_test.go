//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func TestJobsOperatorCLI(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(t.TempDir(), "jobs")
	base := []string{"--root", root, "--store", store, "--image-id", "sha256:" + strings.Repeat("a", 64), "--entry", "book.adoc", "--input", "book.adoc"}
	invoke := func(action string, flags ...string) (int, []byte) {
		t.Helper()
		var out, errOut bytes.Buffer
		args := append([]string{"jobs", action}, base...)
		args = append(args, flags...)
		code := run(args, &out, &errOut)
		if code != 0 {
			t.Log(errOut.String())
		}
		return code, out.Bytes()
	}
	if code, _ := invoke("init"); code != 2 {
		t.Fatal("missing authority", code)
	}
	if code, _ := invoke("list", "--allow", "parse"); code == 0 {
		t.Fatal("implicit initialization")
	}
	if _, err := os.Stat(store); !os.IsNotExist(err) {
		t.Fatal("unexpected store creation", err)
	}
	code, raw := invoke("init", "--allow", "parse")
	var info operations.StoreInfo
	if code != 0 || json.Unmarshal(raw, &info) != nil || len(info.InputSHA256) != 64 {
		t.Fatal(code, string(raw))
	}
	if code, _ := invoke("init", "--allow", "parse"); code == 0 {
		t.Fatal("reinitialized existing store")
	}
	code, raw = invoke("list", "--allow", "parse")
	var jobs operations.JobList
	if code != 0 || json.Unmarshal(raw, &jobs) != nil || len(jobs.Jobs) != 0 || jobs.Quarantined {
		t.Fatal(code, string(raw))
	}
	if code, _ := invoke("run", "--allow", "parse", "--input-sha256", strings.Repeat("f", 64), "--key", "0123456789abcdef"); code == 0 {
		t.Fatal("accepted stale input")
	}
	code, raw = invoke("list", "--allow", "parse")
	if code != 0 || json.Unmarshal(raw, &jobs) != nil || len(jobs.Jobs) != 0 {
		t.Fatal("stale request admitted", code, string(raw))
	}
	if code, _ := invoke("status", "--allow", "parse", "--id", "../escape"); code == 0 {
		t.Fatal("accepted invalid job identity")
	}
}

func TestJobsPodmanPreflightCLI(t *testing.T) {
	for _, args := range [][]string{
		{"jobs", "preflight"},
		{"jobs", "preflight", "--backend", "docker", "--runtime-mount", "/private", "--image-id", "sha256:" + strings.Repeat("a", 64)},
		{"jobs", "preflight", "--backend", "podman", "--runtime-mount", "/private"},
		{"jobs", "preflight", "--backend", "podman", "--runtime-mount", "/private", "--image-id", "sha256:" + strings.Repeat("a", 64), "--allow", "parse"},
	} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 || out.Len() != 0 {
			t.Fatal("invalid preflight accepted", args, code, out.String())
		}
	}
}
