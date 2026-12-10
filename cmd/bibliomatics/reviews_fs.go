package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/config"
	"github.com/blackwell-systems/bibliomatics/internal/execution"
	"github.com/blackwell-systems/bibliomatics/internal/validation"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// rootFS reads regular files inside one workspace root. Symlinks that leave
// the root and non-regular files are treated as absent.
type rootFS struct{ root workspace.Root }

func (r rootFS) Digest(p string) (string, bool) {
	full, err := r.root.Resolve("", p)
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

func (r rootFS) Glob(pattern string) []string {
	if !strings.Contains(pattern, "*") {
		if _, ok := r.Digest(pattern); ok {
			return []string{pattern}
		}
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(string(r.root), filepath.FromSlash(pattern)))
	if err != nil {
		return nil
	}
	out := []string{}
	for _, m := range matches {
		rel, err := r.root.Relative(m)
		if err != nil || !workspace.Regular(m) {
			continue
		}
		out = append(out, filepath.ToSlash(rel))
	}
	sort.Strings(out)
	return out
}

func (r rootFS) List(dir string) []string {
	full, err := r.root.Resolve("", dir)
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

// dependencyInputs reads the derived-asset rules, example scope and example
// registry from a book configuration, when one is given.
func dependencyInputs(root workspace.Root, configPath string) (validation.DependencyInputs, error) {
	var in validation.DependencyInputs
	if configPath == "" {
		return in, nil
	}
	full, err := root.Resolve("", configPath)
	if err != nil {
		return in, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return in, err
	}
	c, _, err := config.Decode(data)
	if err != nil {
		return in, err
	}
	in.DerivedAssets, in.ExampleScope = c.DerivedAssets, c.ExampleScope
	if c.Examples != "" {
		p, err := root.Resolve("", c.Examples)
		if err != nil {
			return in, err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return in, err
		}
		if err = jsonUnmarshalStrict(b, &in.Examples); err != nil {
			return in, err
		}
	}
	return in, nil
}

func jsonUnmarshalStrict(b []byte, v *[]execution.Example) error {
	if err := json.Unmarshal(b, v); err != nil {
		return err
	}
	if *v == nil {
		return fmt.Errorf("example registry must contain a row array")
	}
	return nil
}
