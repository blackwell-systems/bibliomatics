package evidence

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

// A cross-platform subprocess fixture. The parent invokes only this test.
func TestEvidenceProcess(t *testing.T) {
	args := os.Args
	for i, arg := range args {
		if arg != "--" || i+3 != len(args) {
			continue
		}
		dir, mode := args[i+1], args[i+2]
		if err := os.Mkdir(dir, 0700); err != nil {
			os.Exit(10)
		}
		if mode == "fail" {
			os.Exit(7)
		}
		if mode == "missing" {
			os.Exit(0)
		}
		if err := os.WriteFile(filepath.Join(dir, "report.json"), []byte("{}\n"), 0600); err != nil {
			os.Exit(11)
		}
		if mode == "mutate" {
			if err := os.WriteFile("inputs/book.adoc", []byte("changed"), 0600); err != nil {
				os.Exit(12)
			}
		}
		os.Exit(0)
	}
}

func setup(t *testing.T, mode string) (workspace.Root, Plan) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "inputs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inputs", "book.adoc"), []byte("book"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "toolchain.txt"), []byte("toolchain 1"), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := Plan{SchemaVersion: 1, Edition: "light", Command: []string{exe, "-test.run=^TestEvidenceProcess$", "--", "{output}", mode}, Inputs: []string{"inputs", "toolchain.txt"}, Optional: []string{"optional.adoc"}, Required: []string{"report.json"}}
	root, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	putPlan(t, root, p)
	return root, p
}

func putPlan(t *testing.T, root workspace.Root, p Plan) {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(string(root), "plan.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
}

func checkStatus(t *testing.T, root workspace.Root, name, want string) {
	t.Helper()
	r, err := Verify(root, "plan.json", name)
	if err != nil || r.Status != want || (want == "current" && len(r.Findings) != 0) {
		t.Fatal(r, err)
	}
}

func TestReceiptFreshness(t *testing.T) {
	root, p := setup(t, "pass")
	checkStatus(t, root, "missing-run", "incomplete")
	if err := Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, root, "run", "current")
	if err := Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err == nil {
		t.Fatal("reused run")
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(string(root), name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(name string) {
		t.Helper()
		if err := os.Remove(filepath.Join(string(root), name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, original, changed string }{
		{"inputs/book.adoc", "book", "changed"},
		{"toolchain.txt", "toolchain 1", "toolchain 2"},
		{"run/artifacts/report.json", "{}\n", "{\"tampered\":true}"},
	} {
		write(tc.name, tc.changed)
		checkStatus(t, root, "run", "stale")
		write(tc.name, tc.original)
		checkStatus(t, root, "run", "current")
	}
	for _, name := range []string{"optional.adoc", "inputs/new.adoc", "run/artifacts/extra.json"} {
		write(name, "new")
		checkStatus(t, root, "run", "stale")
		remove(name)
		checkStatus(t, root, "run", "current")
	}
	p.Edition = "dark"
	putPlan(t, root, p)
	checkStatus(t, root, "run", "stale")
	p.Edition = "light"
	putPlan(t, root, p)
	remove("run/artifacts/report.json")
	checkStatus(t, root, "run", "stale")
	write("run/artifacts/report.json", "{}\n")
	remove("run/receipt.json")
	checkStatus(t, root, "run", "incomplete")
}

func TestFailedRuns(t *testing.T) {
	for _, mode := range []string{"fail", "missing", "mutate"} {
		t.Run(mode, func(t *testing.T) {
			root, _ := setup(t, mode)
			if err := Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err == nil {
				t.Fatal("accepted failed run")
			}
			checkStatus(t, root, "run", "failed")
		})
	}
	root, _ := setup(t, "pass")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, root, "plan.json", "canceled", io.Discard, io.Discard); err == nil {
		t.Fatal("accepted canceled run")
	}
	checkStatus(t, root, "canceled", "failed")
}

func TestPlanBoundaries(t *testing.T) {
	root, p := setup(t, "pass")
	for _, dir := range []string{"inputs/run", "inputs", "../escape", "plan.json"} {
		if err := Run(context.Background(), root, "plan.json", dir, io.Discard, io.Discard); err == nil {
			t.Fatal("accepted invalid run directory", dir)
		}
	}
	p.Inputs = append(p.Inputs, "inputs/book.adoc")
	putPlan(t, root, p)
	if err := Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "overlapping") {
		t.Fatal(err)
	}
	p.Inputs = []string{"inputs", "toolchain.txt"}
	p.Command = []string{"unexpected"}
	putPlan(t, root, p)
	if err := Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err == nil {
		t.Fatal("accepted invalid command")
	}
}

func TestBoundOutputPaths(t *testing.T) {
	root, _ := setup(t, "pass")
	path := func(name string) string { return filepath.Join(string(root), name) }
	if err := ValidateReportOutputs(root, "plan.json", "run", path("dashboard.json"), path("dashboard.html")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"run/report.json", "inputs/report.json", "toolchain.txt", "optional.adoc", "plan.json", "../outside.json"} {
		if err := ValidateReportOutputs(root, "plan.json", "run", path(name)); err == nil {
			t.Fatal("accepted protected output", name)
		}
	}
	if err := ValidateReportOutputs(root, "plan.json", "run", path("report.json"), path("report.json")); err == nil {
		t.Fatal("accepted duplicate output")
	}
}
