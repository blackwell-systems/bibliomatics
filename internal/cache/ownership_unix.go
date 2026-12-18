//go:build linux || darwin

package cache

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

func flock(f *os.File, mode int) (func(), error) {
	if err := syscall.Flock(int(f.Fd()), mode|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("render ownership unavailable: %w", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func lockWorkspace(root workspace.Root, exclusive bool) (func(), error) {
	f, err := os.Open(string(root))
	if err != nil {
		return nil, err
	}
	mode := syscall.LOCK_SH
	if exclusive {
		mode = syscall.LOCK_EX
	}
	return flock(f, mode)
}

func lockOutput(root workspace.Root, output string) (func(), error) {
	dir, err := root.Resolve("", lockDirectory)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	name, err := root.Resolve("", filepath.ToSlash(filepath.Join(lockDirectory, outputLockName(output))))
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	return flock(f, syscall.LOCK_EX)
}

// groupsSupported: commands lead their own process group.
const groupsSupported = true

func configureRenderProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// SIGTERM first, so a renderer can close the browser it launched.
		pgid := cmd.Process.Pid
		err := syscall.Kill(-pgid, syscall.SIGTERM)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		grace := stopGrace
		go func() {
			time.Sleep(grace)
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
		}()
		return err
	}
	// Bound inherited stdout/stderr pipes if an exited renderer left a child,
	// and the wait after cancellation (longer than the SIGTERM grace).
	cmd.WaitDelay = stopGrace + 5*time.Second
}

// stopGroup ends any member of an entry's process group still running after
// its leader exited. It reports whether any member remained.
func stopGroup(pgid int) bool {
	if pgid <= 0 || syscall.Kill(-pgid, 0) != nil {
		return false
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	deadline := time.Now().Add(stopGrace)
	for time.Now().Before(deadline) {
		if syscall.Kill(-pgid, 0) != nil {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	return true
}
