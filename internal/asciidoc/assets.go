// Package asciidoc isolates the native Asciidoctor integration.
package asciidoc

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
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

// ExtractorSHA256 identifies the embedded semantic extractor script. Stored
// parse snapshots are bound to it, so a changed extractor never reuses them.
func ExtractorSHA256() string {
	b, err := fs.ReadFile(resources, "assets/asciidoc_ast.rb")
	if err != nil {
		panic("embedded extractor missing: " + err.Error())
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
