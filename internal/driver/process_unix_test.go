//go:build linux || darwin

package driver

import (
	"context"
	"errors"
	"net"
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

// A tab that crashes, detaches or loses its browser mid-layout ends the
// render at once with a *CrashError naming the stage and the browser's
// crash output, not at the render's deadline.
func TestRenderFailsFastOnCrash(t *testing.T) {
	for _, mode := range []string{"crash-inspector", "crash-detach", "crash-exit"} {
		t.Run(mode, func(t *testing.T) {
			doc, viewer := t.TempDir(), t.TempDir()
			entry := filepath.Join(doc, "book.html")
			if err := os.WriteFile(entry, []byte("<p>x</p>"), 0o644); err != nil {
				t.Fatal(err)
			}
			b := fakeLaunch(t, mode)
			defer b.Close()
			began := time.Now()
			_, err := Render(context.Background(), b, Options{Entry: entry, Port: freePort(t), ViewerLib: viewer, Timeout: time.Minute})
			var ce *CrashError
			if !errors.As(err, &ce) {
				t.Fatalf("want a *CrashError, got %v", err)
			}
			// Far below the one-minute deadline: the crash was not waited out.
			if time.Since(began) > 30*time.Second {
				t.Fatalf("the crash took %s to report", time.Since(began))
			}
			if ce.Stage != "layout" || !strings.Contains(err.Error(), "Received signal 11 SEGV_MAPERR") {
				t.Fatalf("%v (stage %q)", err, ce.Stage)
			}
		})
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// The layout wait ends only once the viewer's body reports status complete
// and is not aria-busy, and reports a body that never settles by name.
func TestRenderWaitsForViewerStatus(t *testing.T) {
	doc, viewer := t.TempDir(), t.TempDir()
	entry := filepath.Join(doc, "book.html")
	if err := os.WriteFile(entry, []byte("<p>x</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := fakeLaunch(t, "viewer-settles")
	_, err := Render(context.Background(), b, Options{Entry: entry, Port: freePort(t), ViewerLib: viewer, Timeout: time.Minute})
	b.Close()
	var ce *CrashError
	if !errors.As(err, &ce) || ce.Stage != "extract" || !strings.Contains(ce.Output, "after 4 body polls") {
		t.Fatalf("the layout wait did not end exactly when the body settled: %v", err)
	}
	b = fakeLaunch(t, "viewer-stuck")
	defer b.Close()
	_, err = Render(context.Background(), b, Options{Entry: entry, Port: freePort(t), ViewerLib: viewer, Timeout: 2 * time.Second})
	var se *ViewerStatusError
	if !errors.As(err, &se) || se.Stage != "layout" || se.Status != "loading" || se.Busy != "true" {
		t.Fatalf("want a ViewerStatusError naming the stuck status, got %v", err)
	}
}
