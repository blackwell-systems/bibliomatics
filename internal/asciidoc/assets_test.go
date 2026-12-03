package asciidoc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtract(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "assets")
	if err := ExtractAssets(dir); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"asciidoc_ast.rb", "print_index.rb", "print_index.css"} {
		b, e := os.ReadFile(filepath.Join(dir, n))
		if e != nil || len(b) == 0 {
			t.Fatalf("%s: %v", n, e)
		}
	}
	if err := ExtractAssets(dir); err == nil {
		t.Fatal("overwrote existing directory")
	}
}
