package asciidoc

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestDockerHelperConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	config := `{"auths":{"private.invalid":{"auth":"secret-value"}},"credsStore":"desktop","credHelpers":{"private.invalid":"desktop","other.invalid":"pass"}}`
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	missing, err := dockerHelpers(path, func(name string) (string, error) {
		if name == "docker-credential-pass" {
			return name, nil
		}
		return "", errors.New("missing")
	})
	if err != nil || !slices.Equal(missing, []string{"docker-credential-desktop"}) {
		t.Fatal(missing, err)
	}
	if err := os.WriteFile(path, []byte(`{"credsStore":"../secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := dockerHelpers(path, func(string) (string, error) {
		t.Fatal("invalid helper must not be looked up")
		return "", nil
	}); err == nil {
		t.Fatal("invalid helper accepted")
	}
}

func TestDoctorSyntheticProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}
	base, config, bin := t.TempDir(), t.TempDir(), t.TempDir()
	script := `#!/bin/sh
case "$1" in
  context) printf '%s\n' fixture ;;
  info) printf '%s\n' 1.0 ;;
  image) printf '%s\n' sha256:fixture ;;
  run)
    if [ "$FIXTURE_FAIL" = yes ]; then
      echo 'bind source path does not exist' >&2
      exit 125
    fi
    root= extractor=
    for arg do
      case "$arg" in
        type=bind,source=*,target=/book,readonly)
          root=${arg#type=bind,source=}
          root=${root%,target=/book,readonly} ;;
        type=bind,source=*,target=/extractor.rb,readonly)
          extractor=${arg#type=bind,source=}
          extractor=${extractor%,target=/extractor.rb,readonly} ;;
      esac
    done
    [ -f "$root/probe.adoc" ] && [ -f "$extractor" ] || exit 125
    printf '%s\n' '{"schema_version":1,"format":"asciidoc","entry":"probe.adoc","nodes":[{"kind":"listing","attributes":{"source":"synthetic"}}]}'
    ;;
  *) exit 125 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_CONFIG", config)
	t.Setenv(ParserScratchEnv, base)
	t.Setenv("FIXTURE_FAIL", "")
	r := Doctor(context.Background(), "fixture:local")
	if !r.Passed || r.Context != "fixture" {
		t.Fatal(r)
	}
	entries, err := os.ReadDir(base)
	if err != nil || len(entries) != 0 {
		t.Fatalf("probe scratch not cleaned: %v %v", entries, err)
	}
	t.Setenv("FIXTURE_FAIL", "yes")
	r = Doctor(context.Background(), "fixture:local")
	if r.Passed || r.Checks[len(r.Checks)-1].Name != "parser-scratch" ||
		!strings.Contains(r.Checks[len(r.Checks)-1].Detail, "bind source") {
		t.Fatal(r)
	}
	if err := os.WriteFile(filepath.Join(config, "config.json"), []byte(`{"auths":{"private.invalid":{"auth":"secret-value"}},"credsStore":"fixture-nonexistent-helper"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r = Doctor(context.Background(), "")
	data, err := json.Marshal(r)
	if err != nil || r.Passed || strings.Contains(string(data), "secret-value") ||
		strings.Contains(string(data), "private.invalid") {
		t.Fatal(string(data), err)
	}
}
