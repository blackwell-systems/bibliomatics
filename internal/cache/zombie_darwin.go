//go:build darwin

package cache

import (
	"os/exec"
	"strconv"
	"strings"
)

// zombie reports an exited process that has not been reaped.
func zombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}
