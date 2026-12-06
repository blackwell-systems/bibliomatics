package asciidoc

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectParserUsesAndCleansExplicitScratch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Docker uses a POSIX shell")
	}
	root, base, bin := t.TempDir(), t.TempDir(), t.TempDir()
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "book.adoc"), []byte("= Fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(bin, "mount")
	script := `#!/bin/sh
for arg do
  case "$arg" in
    type=bind,source=*,target=/extractor.rb,readonly)
      p=${arg#type=bind,source=}
      p=${p%,target=/extractor.rb,readonly}
      [ -f "$p" ] || exit 125
      printf '%s' "$p" > "$FIXTURE_MOUNT"
      ;;
  esac
done
printf '%s\n' 'synthetic parser failure' >&2
exit 125
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_MOUNT", log)
	t.Setenv(ParserScratchEnv, base)
	if _, err := Parse(context.Background(), root, "book.adoc", "fixture:local", nil); err == nil || !strings.Contains(err.Error(), "synthetic parser failure") {
		t.Fatalf("unexpected result: %v", err)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), resolved+string(os.PathSeparator)) {
		t.Fatalf("extractor mount %q not in %q", raw, resolved)
	}
	entries, err := os.ReadDir(base)
	if err != nil || len(entries) != 0 {
		t.Fatalf("scratch not cleaned: %v %v", entries, err)
	}
	t.Setenv(ParserScratchEnv, "relative")
	if _, err := parserScratch(); err == nil {
		t.Fatal("accepted relative scratch base")
	}
}
