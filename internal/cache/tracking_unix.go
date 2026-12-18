//go:build linux || darwin

package cache

import (
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// sampleInterval is how often a running command's descendants are recorded.
var sampleInterval = time.Second

type psEntry struct {
	ppid  int
	start string
}

// psTable lists every process with its parent and start time (ps lstart).
func psTable() (map[int]psEntry, error) {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,lstart=").Output()
	if err != nil {
		return nil, err
	}
	table := map[int]psEntry{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		table[pid] = psEntry{ppid: ppid, start: strings.Join(fields[2:], " ")}
	}
	return table, nil
}

// descendantTracker records every descendant of a running command with its
// start time, sampling periodically, so that a process that later leaves the
// command's process group or is reparented (for example a browser a launcher
// detached with setsid) is still known when the command ends.
type descendantTracker struct {
	root int
	mu   sync.Mutex
	seen map[int]string
	stop chan struct{}
	done chan struct{}
}

func trackDescendants(root int) *descendantTracker {
	t := &descendantTracker{root: root, seen: map[int]string{}, stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(t.done)
		ticker := time.NewTicker(sampleInterval)
		defer ticker.Stop()
		for {
			t.sample()
			select {
			case <-t.stop:
				return
			case <-ticker.C:
			}
		}
	}()
	return t
}

func (t *descendantTracker) sample() {
	table, err := psTable()
	if err != nil {
		return
	}
	children := map[int][]int{}
	for pid, e := range table {
		children[e.ppid] = append(children[e.ppid], pid)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	// Descendants by ancestry, and descendants of anything already recorded
	// (still found after its own parent exited and it was reparented).
	todo := []int{t.root}
	for pid, start := range t.seen {
		if e, ok := table[pid]; ok && e.start == start {
			todo = append(todo, pid)
		}
	}
	for len(todo) > 0 {
		pid := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, child := range children[pid] {
			if _, known := t.seen[child]; !known {
				t.seen[child] = table[child].start
				todo = append(todo, child)
			}
		}
	}
}

// finish stops sampling and returns the recorded descendants.
func (t *descendantTracker) finish() map[int]string {
	close(t.stop)
	<-t.done
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[int]string, len(t.seen))
	for pid, start := range t.seen {
		out[pid] = start
	}
	return out
}

// stopRecorded signals recorded descendants that are still alive with the
// same start time (so a reused PID is never signalled): SIGTERM, a grace
// period, then SIGKILL. It returns how many it signalled and which survived.
func stopRecorded(recorded map[int]string) (stopped int, survivors []int) {
	alive := func() []int {
		table, err := psTable()
		if err != nil {
			return nil
		}
		var out []int
		for pid, start := range recorded {
			if e, ok := table[pid]; ok && e.start == start && !zombie(pid) {
				out = append(out, pid)
			}
		}
		return out
	}
	live := alive()
	if len(live) == 0 {
		return 0, nil
	}
	for _, pid := range live {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	deadline := time.Now().Add(stopGrace)
	for time.Now().Before(deadline) && len(alive()) > 0 {
		time.Sleep(100 * time.Millisecond)
	}
	for _, pid := range alive() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	time.Sleep(200 * time.Millisecond)
	return len(live), alive()
}
