package driver

import (
	"strings"
	"sync"
	"time"
)

// crashOutputGrace is how long a crashed render waits for the browser's
// crash output to arrive before reporting it.
const crashOutputGrace = 300 * time.Millisecond

// CrashError reports that a render's tab crashed or detached, or that the
// browser exited, during a stage of the render (target, navigate, layout,
// extract, print or appearances). Render returns it at once instead of
// waiting for its deadline. Output holds the browser's last output lines.
type CrashError struct {
	Stage  string
	Reason string
	Output string
}

func (e *CrashError) Error() string {
	msg := "renderer crashed during " + e.Stage + ": " + e.Reason
	if line := crashLine(e.Output); line != "" {
		msg += " (" + line + ")"
	}
	return msg
}

// crashLine picks the most telling line of the browser output: a fatal
// signal or check failure, else the last line.
func crashLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		if strings.Contains(l, "Received signal") || strings.Contains(l, "Check failed") || strings.Contains(l, "FATAL") {
			return strings.TrimSpace(l)
		}
	}
	if len(lines) > 0 {
		return strings.TrimSpace(lines[len(lines)-1])
	}
	return ""
}

// tail keeps the last bytes written to it.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte{}, t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
