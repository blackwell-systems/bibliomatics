//go:build linux || darwin

package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A browser that never answers Browser.close is stopped with its whole
// process group, helpers included, once the close timeout passes.
func TestCloseKillsTheProcessGroup(t *testing.T) {
	closeTimeout = 500 * time.Millisecond
	defer func() { closeTimeout = 10 * time.Second }()
	pidFile := filepath.Join(t.TempDir(), "helper.pid")
	b := fakeLaunch(t, "hang", "BIBLIOMATICS_FAKE_HELPER_PID="+pidFile)
	if pgid, err := syscall.Getpgid(b.PID()); err != nil || pgid != b.PID() {
		t.Fatalf("browser group %d, %v; want its own (%d)", pgid, err, b.PID())
	}
	var helper int
	for i := 0; i < 100 && helper == 0; i++ {
		if data, err := os.ReadFile(pidFile); err == nil {
			helper, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if helper == 0 {
		t.Fatal("helper did not start")
	}
	if pgid, _ := syscall.Getpgid(helper); pgid != b.PID() {
		t.Fatalf("helper group %d, want %d", pgid, b.PID())
	}
	b.Close()
	// The killed helper is orphaned; it is gone once reaped, or a zombie
	// where nothing reaps orphans (some containers).
	for i := 0; i < 100; i++ {
		if err := syscall.Kill(helper, 0); err == syscall.ESRCH {
			return
		}
		if out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(helper)).Output(); err == nil &&
			strings.HasPrefix(strings.TrimSpace(string(out)), "Z") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("helper survived Close")
}
