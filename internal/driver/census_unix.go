//go:build linux || darwin

package driver

import (
	"os/exec"
	"strconv"
	"strings"
)

// ProcessTypes counts the processes in the browser's process group by
// Chrome process type ("browser" for the browser itself, otherwise the
// value of its --type= argument, for example "renderer", "gpu-process" or
// "utility"). It reads the process table with ps.
func (b *Browser) ProcessTypes() (map[string]int, error) {
	out, err := exec.Command("ps", "-A", "-o", "pgid=", "-o", "args=").Output()
	if err != nil {
		return nil, err
	}
	return processTypes(string(out), b.PID()), nil
}

func processTypes(table string, pgid int) map[string]int {
	counts := map[string]int{}
	for _, line := range strings.Split(table, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if g, err := strconv.Atoi(fields[0]); err != nil || g != pgid {
			continue
		}
		kind := "browser"
		for _, a := range fields[2:] {
			if t, ok := strings.CutPrefix(a, "--type="); ok {
				kind = t
				break
			}
		}
		counts[kind]++
	}
	return counts
}
