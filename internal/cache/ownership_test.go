package cache

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func TestBatchExclusiveOwnership(t *testing.T) {
	root, plan := batchFixture(t)
	unlock, err := lockWorkspace(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard); err == nil {
		unlock()
		t.Fatal("accepted competing batch")
	}
	s := plan.Stages[0]
	req := Request{Inputs: s.Inputs, Output: s.Output, Identity: s.Identity, Command: s.Command}
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err == nil {
		unlock()
		t.Fatal("accepted standalone render during batch")
	}
	unlock()
	if _, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard); err != nil {
		t.Fatal(err)
	}
}

// renderFixture returns a workspace with one input and a request whose
// command re-executes TestRender as the renderer helper.
func renderFixture(t *testing.T) (workspace.Root, Request) {
	t.Helper()
	t.Setenv("BOOKTOOL_RENDER_HELPER", "1")
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(root), "input"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	return root, Request{Inputs: []string{"input"}, Output: "build/out", Command: []string{os.Args[0], "-test.run=^TestRender$", "--", "{output}"}, Identity: "test"}
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func TestRenderAddsNothingAtWorkspaceRoot(t *testing.T) {
	root, req := renderFixture(t)
	for _, want := range []bool{true, false} {
		if got, err := Render(context.Background(), root, req, io.Discard, io.Discard); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if got := strings.Join(entries(t, string(root)), ","); got != "build,input" {
		t.Fatalf("workspace root holds %s; a render may add only its output directory", got)
	}
	if got := strings.Join(entries(t, filepath.Join(string(root), "build")), ","); got != "out,out.cache.json,out.cache.lock" {
		t.Fatalf("output directory holds %s", got)
	}
}

func TestRenderRefusesInputAtOutputLock(t *testing.T) {
	root, req := renderFixture(t)
	req.OptionalInputs = []string{req.Output + lockSuffix}
	if _, err := Render(context.Background(), root, req, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "lock file") {
		t.Fatal("accepted an input at the output lock file:", err)
	}
}
