//go:build linux

package cache

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const prSetChildSubreaper = 36

// enableSubreaper makes this process the reaper of its orphaned descendants,
// so that a browser a renderer detached into its own session (setsid) is
// reparented here, rather than to init, when its launcher exits.
func enableSubreaper() bool {
	_, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0)
	return errno == 0
}

// orphans lists live children of this process that no render command owns:
// descendants reparented here after their parent exited. Zombies among them
// are reaped. Callers hold spawnMu, so a command being started is never seen
// before it is registered.
func orphans() []int {
	self := os.Getpid()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || liveChildren[pid] {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		text := string(b)
		fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
		if len(fields) < 2 {
			continue
		}
		ppid, _ := strconv.Atoi(fields[1])
		if ppid != self {
			continue
		}
		if fields[0] == "Z" {
			var ws syscall.WaitStatus
			_, _ = syscall.Wait4(pid, &ws, syscall.WNOHANG, nil)
			continue
		}
		out = append(out, pid)
	}
	return out
}

// sweepOrphans stops every orphaned descendant and its process group:
// SIGTERM, a grace period, then SIGKILL, and reaps them. It returns how many
// distinct orphans it found.
func sweepOrphans() int {
	spawnMu.Lock()
	defer spawnMu.Unlock()
	seen := map[int]bool{}
	signal := func(sig syscall.Signal) {
		for _, pid := range orphans() {
			seen[pid] = true
			_ = syscall.Kill(-pid, sig) // A detached child leads its own group.
			_ = syscall.Kill(pid, sig)
		}
	}
	wait := func(d time.Duration) {
		for deadline := time.Now().Add(d); time.Now().Before(deadline) && len(orphans()) > 0; {
			time.Sleep(50 * time.Millisecond)
		}
	}
	signal(syscall.SIGTERM)
	if len(seen) == 0 {
		return 0
	}
	wait(stopGrace)
	signal(syscall.SIGKILL)
	wait(2 * time.Second)
	return len(seen)
}

// zombie reports an exited process that has not been reaped.
func zombie(pid int) bool {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	text := string(b)
	fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
	return len(fields) > 0 && fields[0] == "Z"
}
