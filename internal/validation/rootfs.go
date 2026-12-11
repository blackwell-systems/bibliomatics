package validation

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// RootFS reads regular files inside one workspace root. Symlinks that leave
// the root and non-regular files are treated as absent.
type RootFS struct{ Root workspace.Root }

func (r RootFS) Digest(p string) (string, bool) {
	full, err := r.Root.Resolve("", p)
	if err != nil || !workspace.Regular(full) {
		return "", false
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), true
}

func (r RootFS) Read(p string) ([]byte, bool) {
	full, err := r.Root.Resolve("", p)
	if err != nil || !workspace.Regular(full) {
		return nil, false
	}
	b, err := os.ReadFile(full)
	return b, err == nil
}

func (r RootFS) Glob(pattern string) []string {
	if !strings.Contains(pattern, "*") {
		if _, ok := r.Digest(pattern); ok {
			return []string{pattern}
		}
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(string(r.Root), filepath.FromSlash(pattern)))
	if err != nil {
		return nil
	}
	out := []string{}
	for _, m := range matches {
		rel, err := r.Root.Relative(m)
		if err != nil || !workspace.Regular(m) {
			continue
		}
		out = append(out, filepath.ToSlash(rel))
	}
	sort.Strings(out)
	return out
}

func (r RootFS) List(dir string) []string {
	full, err := r.Root.Resolve("", dir)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, e := range entries {
		if e.Type().IsRegular() {
			out = append(out, path.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out
}

// Walk lists regular files under dir recursively, without following
// symbolic links.
func (r RootFS) Walk(dir string) []string {
	full, err := r.Root.Resolve("", dir)
	if err != nil {
		return nil
	}
	out := []string{}
	_ = filepath.WalkDir(full, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if rel, err := r.Root.Relative(p); err == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}
