package cache

import (
	"context"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRender(t *testing.T) {
	if os.Getenv("BOOKTOOL_RENDER_HELPER") == "1" {
		if e := os.WriteFile(os.Args[len(os.Args)-1], []byte("rendered"), 0600); e != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	t.Setenv("BOOKTOOL_RENDER_HELPER", "1")
	root, e := workspace.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	input := filepath.Join(string(root), "input")
	if e = os.WriteFile(input, []byte("first"), 0600); e != nil {
		t.Fatal(e)
	}
	req := Request{Inputs: []string{"input"}, Output: "build/out", Command: []string{os.Args[0], "-test.run=^TestRender$", "--", "{output}"}, Identity: "test"}
	run := func(want bool) {
		t.Helper()
		got, e := Render(context.Background(), root, req, io.Discard, io.Discard)
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	run(true)
	run(false)
	if e = os.WriteFile(input, []byte("second"), 0600); e != nil {
		t.Fatal(e)
	}
	run(true)
	if e = os.WriteFile(filepath.Join(string(root), req.Output), []byte("tampered"), 0600); e != nil {
		t.Fatal(e)
	}
	run(true)
	req.OptionalInputs = []string{"optional.adoc"}
	run(true)
	run(false)
	optional := filepath.Join(string(root), "optional.adoc")
	if e = os.WriteFile(optional, []byte("present"), 0600); e != nil {
		t.Fatal(e)
	}
	run(true)
	run(false)
	if e = os.Remove(optional); e != nil {
		t.Fatal(e)
	}
	run(true)
	run(false)
	if e = os.Mkdir(optional, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = Render(context.Background(), root, req, io.Discard, io.Discard); e == nil {
		t.Fatal("accepted optional directory")
	}
	req.OptionalInputs = nil
	req.Output = "../outside"
	if _, e = Render(context.Background(), root, req, io.Discard, io.Discard); e == nil {
		t.Fatal("accepted escape")
	}
}
