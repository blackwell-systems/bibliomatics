package driver

import (
	"strings"
	"sync"
	"time"
)

// crashOutputCap bounds how long a crashed render waits for the browser's
// crash output: it waits until the output holds a crash marker or every
// output stream has closed, and at most this long. The output is
// diagnostic detail; the crash is reported either way.
const crashOutputCap = 2 * time.Second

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

func crashMarker(line string) bool {
	return strings.Contains(line, "Received signal") || strings.Contains(line, "Check failed") || strings.Contains(line, "FATAL")
}

// crashLine picks the most telling line of the browser output: a fatal
// signal or check failure, else the last line.
func crashLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if crashMarker(lines[i]) {
			return strings.TrimSpace(lines[i])
		}
	}
	if len(lines) > 0 {
		return strings.TrimSpace(lines[len(lines)-1])
	}
	return ""
}

// tail keeps the last bytes written to it and lets a reader wait for a
// crash marker or for every output stream to close.
type tail struct {
	mu      sync.Mutex
	max     int
	buf     []byte
	open    int           // output streams not yet at end of file
	changed chan struct{} // closed and replaced on every write or close
}

func (t *tail) notify() {
	if t.changed != nil {
		close(t.changed)
	}
	t.changed = make(chan struct{})
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte{}, t.buf[len(t.buf)-t.max:]...)
	}
	t.notify()
	return len(p), nil
}

// closeStream records that one output stream reached end of file.
func (t *tail) closeStream() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.open--
	t.notify()
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// settle waits until the output holds a crash marker, every stream has
// closed, or limit passes, and returns the output.
func (t *tail) settle(limit time.Duration) string {
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	for {
		t.mu.Lock()
		out, done := string(t.buf), t.open <= 0
		if t.changed == nil {
			t.changed = make(chan struct{})
		}
		changed := t.changed
		t.mu.Unlock()
		if done || crashLineHasMarker(out) {
			return out
		}
		select {
		case <-changed:
		case <-deadline.C:
			return t.String()
		}
	}
}

func crashLineHasMarker(out string) bool { return crashMarker(crashLine(out)) }
