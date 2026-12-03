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

const documentJSON = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"includes":[],"anchors":["first","second"],"inline":[],"nodes":[{"kind":"section","id":"first","title":"First","path":"book.adoc","line":2},{"kind":"paragraph","parent":0},{"kind":"section","id":"second","title":"Second","path":"book.adoc","line":5}]}`

func TestServiceFixtureProcess(t *testing.T) {
	args := os.Args
	for i, arg := range args {
		if arg != "--" || i+2 != len(args) {
			continue
		}
		dir := args[i+1]
		if err := os.Mkdir(dir, 0700); err != nil {
			os.Exit(10)
		}
		if err := os.WriteFile(filepath.Join(dir, "document.json"), []byte(documentJSON), 0600); err != nil {
			os.Exit(11)
		}
		os.Exit(0)
	}
}

func fixture(t *testing.T) Binding {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := evidence.Plan{
		SchemaVersion: 1,
		Edition:       "light",
		Command:       []string{exe, "-test.run=^TestServiceFixtureProcess$", "--", "{output}"},
		Inputs:        []string{"book.adoc"},
		Required:      []string{"document.json"},
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"plan.json": b, "book.adoc": []byte("original")} {
		if err = os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = evidence.Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	return Binding{Root: dir, Plan: "plan.json", Run: "run", Capabilities: []Capability{ReadEvidence, ReadQuality, ReadSections}}
}

func TestReadOnlyService(t *testing.T) {
	b := fixture(t)
	s, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ev, err := s.Evidence(ctx)
	if err != nil || ev.Status != "current" || ev.Edition != "light" {
		t.Fatal(ev, err)
	}
	r, err := s.Quality(ctx)
	root, openErr := workspace.Open(b.Root)
	want, wantErr := quality.SummarizeBound(root, b.Plan, b.Run)
	if err != nil || openErr != nil || wantErr != nil || !reflect.DeepEqual(r, want) || r.ReleaseApproved {
		t.Fatal(r, err, openErr, wantErr)
	}
	first, err := s.Sections(ctx, SectionRequest{Limit: 1})
	if err != nil || first.Total != 2 || len(first.Sections) != 1 || first.Sections[0].Anchor != "first" || first.Sections[0].Precision != "block" || first.NextOffset == nil || *first.NextOffset != 1 {
		t.Fatal(first, err)
	}
	second, err := s.Sections(ctx, SectionRequest{Snapshot: first.Evidence.ReceiptSHA256, Offset: *first.NextOffset, Limit: 1})
	if err != nil || len(second.Sections) != 1 || second.Sections[0].Anchor != "second" || second.Sections[0].NodeIndex != 2 || second.NextOffset != nil {
		t.Fatal(second, err)
	}
	for _, req := range []SectionRequest{{Limit: 0}, {Limit: 101}, {Limit: 1, Offset: -1}, {Limit: 1, Offset: 1}, {Limit: 1, Offset: 3, Snapshot: ev.ReceiptSHA256}} {
		if _, err := s.Sections(ctx, req); err == nil || ErrorCode(err) != InvalidInput {
			t.Fatal(req, err)
		}
	}
	if _, err := s.Sections(ctx, SectionRequest{Snapshot: "different", Limit: 1}); err == nil || ErrorCode(err) != Stale {
		t.Fatal(err)
	}
	for _, name := range []string{"book.adoc", "run/artifacts/document.json"} {
		p := filepath.Join(b.Root, name)
		old, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, append(append([]byte{}, old...), ' '), 0600); err != nil {
			t.Fatal(err)
		}
		page, err := s.Sections(ctx, SectionRequest{Limit: 10})
		if err != nil || page.Evidence.Status != "stale" || len(page.Sections) != 0 {
			t.Fatal(page, err)
		}
		if err := os.WriteFile(p, old, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ev, err = s.Evidence(ctx)
	if err != nil || ev.Status != "current" {
		t.Fatal("read-only queries changed evidence", ev, err)
	}
	if err := os.Remove(filepath.Join(b.Root, b.Run, "receipt.json")); err != nil {
		t.Fatal(err)
	}
	page, err := s.Sections(ctx, SectionRequest{Limit: 1})
	if err != nil || page.Evidence.Status != "incomplete" || len(page.Sections) != 0 {
		t.Fatal(page, err)
	}
}

func TestCapabilitiesAndCancellation(t *testing.T) {
	b := fixture(t)
	b.Capabilities = nil
	s, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Quality(context.Background()); err == nil || ErrorCode(err) != Denied {
		t.Fatal(err)
	}
	if _, err := s.Evidence(context.Background()); err == nil || ErrorCode(err) != Denied {
		t.Fatal(err)
	}
	if _, err := s.Sections(context.Background(), SectionRequest{Limit: 1}); err == nil || ErrorCode(err) != Denied {
		t.Fatal(err)
	}
	b.Capabilities = []Capability{ReadEvidence}
	s, err = Open(b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Evidence(ctx); !errors.Is(err, context.Canceled) || ErrorCode(err) != Canceled {
		t.Fatal(err)
	}
	b.Plan = "../escape"
	if _, err := Open(b); err == nil || ErrorCode(err) != InvalidInput {
		t.Fatal(err)
	}
}
