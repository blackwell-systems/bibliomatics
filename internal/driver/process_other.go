//go:build !linux && !darwin

package driver

import "os/exec"

func ownProcessGroup(cmd *exec.Cmd) {}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// ProcessGroup reports whether the browser runs in its own process group.
const ProcessGroup = false
