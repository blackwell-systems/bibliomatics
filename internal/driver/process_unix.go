//go:build linux || darwin

package driver

import (
	"os/exec"
	"syscall"
)

// ownProcessGroup starts the browser as the leader of its own process group
// and makes context cancellation stop the whole group, helpers included.
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	dieWithParent(cmd.SysProcAttr)
	cmd.Cancel = func() error { return killGroup(cmd) }
}

// killGroup sends SIGKILL to the browser's process group. Call it only
// while the leader has not been reaped, so the group ID cannot have been
// reused.
func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if err == syscall.ESRCH {
		return nil
	}
	return err
}

// ProcessGroup reports whether the browser runs in its own process group.
const ProcessGroup = true
