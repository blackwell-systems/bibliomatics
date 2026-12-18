//go:build linux || darwin

package units

import (
	"os/exec"
	"strconv"
	"strings"
)

// groupRSS is the resident memory of every process in group pgid, in MiB,
// from ps (zero if ps fails).
func groupRSS(pgid int) float64 {
	out, err := exec.Command("ps", "-A", "-o", "pgid=,rss=").Output()
	if err != nil {
		return 0
	}
	var kib int64
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		if g, err := strconv.Atoi(f[0]); err != nil || g != pgid {
			continue
		}
		if n, err := strconv.ParseInt(f[1], 10, 64); err == nil {
			kib += n
		}
	}
	return float64(kib) / 1024
}
