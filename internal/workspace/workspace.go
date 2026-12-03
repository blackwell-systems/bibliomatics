// Package workspace confines paths to trusted book checkouts.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Root string

func Open(path string) (Root, error) {
	p, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	p, e = filepath.EvalSymlinks(p)
	if e != nil {
		return "", e
	}
	i, e := os.Stat(p)
	if e != nil {
		return "", e
	}
	if !i.IsDir() {
		return "", fmt.Errorf("root is not a directory")
	}
	return Root(p), nil
}
func (r Root) Relative(p string) (string, error) {
	rel, e := filepath.Rel(string(r), p)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes book root: %s", p)
	}
	return filepath.ToSlash(rel), nil
}

// Resolve rejects symbolic links and escapes, including nonexistent leaf paths.
// It is not a sandbox against concurrent untrusted writers.
func (r Root) Resolve(base, name string) (string, error) {
	if base == "" {
		base = string(r)
	}
	if name == "" || strings.ContainsAny(name, "\\\x00:") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return "", fmt.Errorf("invalid relative book path: %s", name)
	}
	if _, e := r.Relative(base); e != nil {
		return "", e
	}
	p := filepath.Join(base, filepath.FromSlash(name))
	rel, e := r.Relative(p)
	if e != nil {
		return "", e
	}
	cur := string(r)
	for _, part := range strings.Split(rel, "/") {
		if part == "." || part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		i, e := os.Lstat(cur)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symlink book path unsupported: %s", cur)
		}
	}
	return p, nil
}
func Regular(path string) bool { i, e := os.Stat(path); return e == nil && i.Mode().IsRegular() }
