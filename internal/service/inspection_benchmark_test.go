package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/document"
	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func TestBenchmarkSnapshotProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--" || i+2 != len(os.Args) {
			continue
		}
		dir := os.Args[i+1]
		raw, err := os.ReadFile("snapshot.json")
		if err != nil {
			os.Exit(10)
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			os.Exit(11)
		}
		if err := os.WriteFile(filepath.Join(dir, "document.json"), raw, 0600); err != nil {
			os.Exit(12)
		}
		os.Exit(0)
	}
}

// BenchmarkLargeInspection measures end-to-end service work, including
// repeated receipt verification, decoding and envelope encoding. It does not
// measure renderer or browser heap usage or claim worst-case limits.
func BenchmarkLargeInspection(b *testing.B) {
	root, err := workspace.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	d := document.Document{
		SchemaVersion: 1,
		Format:        "asciidoc",
		Entry:         "book.adoc",
		Parser:        &document.Parser{Name: "synthetic", Version: "1"},
		Includes:      []string{},
		Catalog:       []string{},
		Inline:        []document.Inline{},
	}
	for i := range 5000 {
		id := fmt.Sprintf("section-%05d", i)
		parent := len(d.Nodes)
		d.Catalog = append(d.Catalog, id)
		d.Nodes = append(d.Nodes, document.Node{Kind: "section", ID: id, Title: id, Path: "book.adoc"})
		for j := range 3 {
			d.Nodes = append(d.Nodes, document.Node{Kind: "paragraph", Parent: &parent, Path: "book.adoc", Attributes: map[string]any{"prose_source": fmt.Sprintf("Section %d paragraph %d; ordinary recorded text.", i, j)}})
		}
	}
	raw, err := json.Marshal(d)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := document.Decode(raw); err != nil {
		b.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		b.Fatal(err)
	}
	plan := evidence.Plan{SchemaVersion: 1, Edition: "large", Command: []string{exe, "-test.run=^TestBenchmarkSnapshotProcess$", "--", "{output}"}, Inputs: []string{"book.adoc", "snapshot.json"}, Required: []string{"document.json"}}
	planBytes, err := json.Marshal(plan)
	if err != nil {
		b.Fatal(err)
	}
	for name, data := range map[string][]byte{"book.adoc": []byte("synthetic"), "snapshot.json": raw, "plan.json": planBytes} {
		if err := os.WriteFile(filepath.Join(string(root), name), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	ctx := context.Background()
	if err := evidence.Run(ctx, root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		b.Fatal(err)
	}
	s, err := NewInspection(root, "plan.json", "run")
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		req  QueryRequest
	}{
		{"sections", QueryRequest{Operation: "sections", Limit: 50}},
		{"search-rare", QueryRequest{Operation: "search", Query: "Section 4999 paragraph 2", Limit: 50}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				r, err := s.Query(ctx, tc.req)
				if err != nil || r.Status != "current" {
					b.Fatal(r.Status, err)
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(len(d.Nodes)), "nodes")
			b.ReportMetric(float64(len(raw)), "snapshot-B")
		})
	}
}
