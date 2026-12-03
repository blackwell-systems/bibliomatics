package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioJobBinding(t *testing.T) {
	p := filepath.Join(t.TempDir(), "binding.json")
	valid := `{"schema_version":1,"store":"/private/jobs","image_id":"sha256:fixture","entry":"book.adoc","inputs":["book.adoc"]}`
	for _, raw := range []string{valid + "{}", strings.Replace(valid, `"schema_version":1`, `"schema_version":1,"root":"/outside"`, 1), strings.Replace(valid, "/private/jobs", "relative", 1), strings.Repeat(" ", maxStudioJobBinding+1)} {
		if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readStudioJobBinding("/book", p); err == nil {
			t.Fatal("invalid binding accepted")
		}
	}
	if err := os.WriteFile(p, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := readStudioJobBinding("/book", p)
	if err != nil || cfg.Root != "/book" || cfg.Store != "/private/jobs" || !cfg.AllowParse || len(cfg.Inputs) != 1 {
		t.Fatal(cfg, err)
	}
	for _, extra := range [][]string{{"--allow-jobs", "supervise"}, {"--job-binding", p}, {"--job-binding", p, "--allow-jobs", "anything"}} {
		args := append([]string{"--root", ".", "--plan", "plan.json", "--run-dir", "run", "--edition", "light", "--allow", "all-read"}, extra...)
		var out, errs bytes.Buffer
		if code := serveStudio(args, &out, &errs); code != 2 || out.Len() != 0 {
			t.Fatal(code, out.String(), errs.String())
		}
	}
}
