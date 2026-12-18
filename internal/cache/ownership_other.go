//go:build !linux && !darwin

package cache

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Conservative portable fallback: one writer in the entire workspace.
// A hard interruption may leave the marker; do not automatically break it.
func lockWorkspace(root workspace.Root, _ bool) (func(), error) {
	dir, err := root.Resolve("", legacyLockDirectory)
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, fmt.Errorf("render ownership unavailable (check for an interrupted writer before removing %s): %w", dir, err)
	}
	return func() { _ = os.Remove(dir) }, nil
}

func lockOutput(_ workspace.Root, _ string) (func(), error) {
	return func() {}, nil
}

func configureRenderProcess(cmd *exec.Cmd) {
	cmd.WaitDelay = 5 * time.Second
}

const groupsSupported = false

// Process groups are unavailable; nothing beyond the command itself is stopped.
func stopGroup(int) bool { return false }
