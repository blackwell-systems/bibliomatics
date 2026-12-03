package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/quality"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func TestInspectionFixtureProcess(t *testing.T) {
	args := os.Args
	for i, arg := range args {
		if arg != "--" || i+2 != len(args) {
			continue
		}
		dir := args[i+1]
		if err := os.Mkdir(dir, 0700); err != nil {
			os.Exit(10)
		}
		if err := os.WriteFile(filepath.Join(dir, "marker"), []byte("verified"), 0600); err != nil {
			os.Exit(11)
		}
		const snapshot = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"fixture","version":"1"},"includes":[],"anchors":["first","last"],"inline":[],"nodes":[{"kind":"section","id":"first","title":"First","path":"book.adoc","line":1},{"kind":"paragraph","parent":0},{"kind":"section","title":"Unanchored"},{"kind":"section","id":"last","title":"Last","parent":2}]}`
		if err := os.WriteFile(filepath.Join(dir, "document.json"), []byte(snapshot), 0600); err != nil {
			os.Exit(12)
		}
		os.Exit(0)
	}
}

func fixture(t *testing.T) (workspace.Root, *Inspection) {
	t.Helper()
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := evidence.Plan{
		SchemaVersion: 1,
		Edition:       "light",
		Command:       []string{exe, "-test.run=^TestInspectionFixtureProcess$", "--", "{output}"},
		Inputs:        []string{"book.adoc"},
		Required:      []string{"marker"},
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"book.adoc": []byte("book"), "plan.json": b} {
		if err := os.WriteFile(filepath.Join(string(root), name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := NewInspection(root, "plan.json", "run")
	if err != nil {
		t.Fatal(err)
	}
	return root, s
}

func TestInspectionParity(t *testing.T) {
	root, s := fixture(t)
	ctx := context.Background()
	check := func(want string) {
		t.Helper()
		got, err := s.EvidenceStatus(ctx)
		if err != nil || got.Status != want {
			t.Fatal(got, err)
		}
		direct, err := evidence.Verify(root, "plan.json", "run")
		if err != nil || !reflect.DeepEqual(got, direct) {
			t.Fatal("evidence mismatch", direct, err)
		}
		report, err := s.QualitySummary(ctx)
		if err != nil || report.ReleaseApproved || report.Evidence == nil || report.Evidence.Status != want {
			t.Fatal(report, err)
		}
		directReport, err := quality.SummarizeBound(root, "plan.json", "run")
		if err != nil || !reflect.DeepEqual(report, directReport) {
			t.Fatal("quality mismatch", directReport, err)
		}
		if want != "current" && len(report.Stages) != 1 {
			t.Fatal("non-current stages exposed")
		}
	}
	check("incomplete")
	if _, err := os.Stat(filepath.Join(string(root), "run")); !os.IsNotExist(err) {
		t.Fatal("inspection created a run", err)
	}
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	check("current")
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	check("stale")
}

func TestInspectionBoundaries(t *testing.T) {
	root, s := fixture(t)
	for _, name := range []string{"../escape", "/absolute", "nested/../run", ".", "", "a\\b"} {
		if _, err := NewInspection(root, "plan.json", name); err == nil {
			t.Fatal("accepted path", name)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := s.EvidenceStatus(ctx); !errors.Is(err, context.Canceled) || got.Status != "" {
		t.Fatal(got, err)
	}
	if got, err := s.QualitySummary(ctx); !errors.Is(err, context.Canceled) || got.Evidence != nil {
		t.Fatal(got, err)
	}
}
