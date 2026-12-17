package cache

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

const lockDirectory = ".bibliomatics-render-locks"

func checkLockPaths(root workspace.Root, req Request) error {
	dir := filepath.Join(string(root), lockDirectory)
	paths := append(append(append([]string{}, req.Inputs...), req.OptionalInputs...), req.Output, req.Output+".cache.json")
	for _, name := range paths {
		p, err := root.Resolve("", name)
		if err != nil {
			return err
		}
		if overlap(dir, p) {
			return fmt.Errorf("render path overlaps reserved lock directory: %s", name)
		}
	}
	return nil
}

func outputLockName(output string) string {
	return fmt.Sprintf("%x.lock", sha256.Sum256([]byte(output)))
}
