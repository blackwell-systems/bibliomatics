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

func TestBatchHelper(t *testing.T) {
	if os.Getenv("BIBLIOMATICS_BATCH_HELPER") != "1" {
		return
	}
	args := os.Args[len(os.Args)-3:]
	if args[0] == "fail" {
		os.Exit(1)
	}
	b, err := os.ReadFile(args[1])
	if err != nil || os.WriteFile(args[2], append(b, '!'), 0600) != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func batchFixture(t *testing.T) (workspace.Root, BatchPlan) {
	t.Helper()
	t.Setenv("BIBLIOMATICS_BATCH_HELPER", "1")
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"source", "other"} {
		if err := os.WriteFile(filepath.Join(string(root), name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := func(mode, input string) []string {
		return []string{os.Args[0], "-test.run=^TestBatchHelper$", "--", mode, input, "{output}"}
	}
	return root, BatchPlan{SchemaVersion: 1, Stages: []BatchStage{
		{ID: "prepare", Inputs: []string{"source"}, Output: "build/shared", Command: cmd("copy", "source"), Identity: "test"},
		{ID: "light", DependsOn: []string{"prepare"}, Output: "build/light", Command: cmd("copy", "build/shared"), Identity: "light"},
		{ID: "dark", DependsOn: []string{"prepare"}, Output: "build/dark", Command: cmd("copy", "build/shared"), Identity: "dark"},
		{ID: "independent", Inputs: []string{"other"}, Output: "build/independent", Command: cmd("copy", "other"), Identity: "test"},
	}}
}

func TestBatchReuseAndInvalidation(t *testing.T) {
	root, plan := batchFixture(t)
	run := func(force bool, want ...string) {
		t.Helper()
		report, err := RunBatch(context.Background(), root, plan, 2, force, io.Discard)
		if err != nil {
			t.Fatal(err, report)
		}
		for i, status := range want {
			if report.Stages[i].Status != status {
				t.Fatalf("stage %d: got %s want %s", i, report.Stages[i].Status, status)
			}
		}
	}
	run(false, "rendered", "rendered", "rendered", "rendered")
	run(false, "cache-hit", "cache-hit", "cache-hit", "cache-hit")
	if err := os.WriteFile(filepath.Join(string(root), "source"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	run(false, "rendered", "rendered", "rendered", "cache-hit")
	if err := os.WriteFile(filepath.Join(string(root), "build/light"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	run(false, "cache-hit", "rendered", "cache-hit", "cache-hit")
	run(true, "rendered", "rendered", "rendered", "rendered")
}

func TestBatchFailureAndResume(t *testing.T) {
	root, plan := batchFixture(t)
	original := append([]string(nil), plan.Stages[0].Command...)
	plan.Stages[0].Command[3] = "fail"
	report, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard)
	if err == nil || report.Stages[0].Status != "failed" || report.Stages[1].Status != "blocked" || report.Stages[2].Status != "blocked" || report.Stages[3].Status != "rendered" {
		t.Fatal(report, err)
	}
	plan.Stages[0].Command = original
	report, err = RunBatch(context.Background(), root, plan, 2, false, io.Discard)
	if err != nil || report.Stages[3].Status != "cache-hit" {
		t.Fatal(report, err)
	}
}

func TestBatchRejectsUnsafePlanBeforeExecution(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*BatchPlan)
	}{
		{"duplicate ID", func(p *BatchPlan) { p.Stages[1].ID = p.Stages[0].ID }},
		{"forward dependency", func(p *BatchPlan) { p.Stages[0].DependsOn = []string{"light"} }},
		{"output alias", func(p *BatchPlan) { p.Stages[1].Output = "build/../build/shared" }},
		{"sidecar collision", func(p *BatchPlan) { p.Stages[1].Output = "build/shared.cache.json" }},
		{"implicit dependency", func(p *BatchPlan) { p.Stages[1].DependsOn = nil; p.Stages[1].Inputs = []string{"build/shared"} }},
		{"broad directory", func(p *BatchPlan) { p.Stages[1].Inputs = []string{"build"} }},
		{"escape", func(p *BatchPlan) { p.Stages[1].Output = "../escape" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, plan := batchFixture(t)
			tt.edit(&plan)
			r, err := RunBatch(context.Background(), root, plan, 2, false, io.Discard)
			if err == nil || len(r.Stages) != 0 {
				t.Fatal(r, err)
			}
			if _, err := os.Stat(filepath.Join(string(root), "build")); !os.IsNotExist(err) {
				t.Fatal("plan executed before validation", err)
			}
		})
	}
}

func TestBatchCancelledBeforeExecution(t *testing.T) {
	root, plan := batchFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := RunBatch(ctx, root, plan, 2, false, io.Discard)
	if err == nil {
		t.Fatal("cancelled batch passed")
	}
	for _, s := range r.Stages {
		if s.Status != "cancelled" || !strings.Contains(s.Error, "canceled") {
			t.Fatal(s)
		}
	}
}
