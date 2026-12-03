// Package asciidoc isolates the native Asciidoctor integration.
package asciidoc

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed assets/*
var resources embed.FS

// ExtractAssets writes exclusively into a new directory. Existing assets are
// never overwritten; the caller owns cleanup and the destination.
func ExtractAssets(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	for _, name := range []string{"asciidoc_ast.rb", "print_index.rb", "print_index.css"} {
		b, err := fs.ReadFile(resources, "assets/"+name)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			return fmt.Errorf("extract %s: %w", name, err)
		}
	}
	return nil
}
