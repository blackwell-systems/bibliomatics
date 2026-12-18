//go:build linux || darwin

package cache

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// startSleeper starts a bounded sleep, in a new session when detach is set
// (as a browser launcher does), and records its PID.
func startSleeper(file string, detach bool) error {
	cmd := exec.Command("sleep", "60")
	if detach {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(strconv.Itoa(cmd.Process.Pid)), 0600)
}

// startIntermediate starts this test binary in a new session as the
// intermediate of a double fork.
func startIntermediate(file string) error {
	cmd := exec.Command(os.Args[0], "-test.run=^TestScheduleHelper$", "--", "intermediate:"+file, "x", "y")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

// processAlive reports a running (not zombie) process.
func processAlive(pid int) bool {
	if pid <= 0 || syscall.Kill(pid, 0) != nil {
		return false
	}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		text := string(b)
		fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
		return len(fields) == 0 || fields[0] != "Z"
	}
	return true
}

func killProcess(pid int) {
	if pid > 0 {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
