package cache

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// legacyLockDirectory held persistent output lock files at the workspace
// root before output locks moved beside each output's cache metadata. It is
// still reserved: on Linux and macOS an existing one is also locked, so a
// writer from an older build stays excluded, and other platforms use it as
// their transient workspace marker. Nothing creates it on Linux or macOS.
const legacyLockDirectory = ".bibliomatics-render-locks"

// lockSuffix names an output's persistent lock file, kept beside its
// ".cache.json" metadata so that a render adds nothing at the workspace root.
const lockSuffix = ".cache.lock"

func checkLockPaths(root workspace.Root, req Request) error {
	dir := filepath.Join(string(root), legacyLockDirectory)
	lock, err := root.Resolve("", req.Output+lockSuffix)
	if err != nil {
		return err
	}
	paths := append(append(append([]string{}, req.Inputs...), req.OptionalInputs...), req.Output, req.Output+".cache.json")
	for i, name := range paths {
		p, err := root.Resolve("", name)
		if err != nil {
			return err
		}
		if overlap(dir, p) {
			return fmt.Errorf("render path overlaps reserved lock directory: %s", name)
		}
		if i < len(req.Inputs)+len(req.OptionalInputs) && overlap(lock, p) {
			return fmt.Errorf("render input overlaps the output lock file: %s", name)
		}
	}
	return nil
}

func outputLockName(output string) string {
	return fmt.Sprintf("%x.lock", sha256.Sum256([]byte(output)))
}
