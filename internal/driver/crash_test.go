package driver

import (
	"strings"
	"testing"
	"time"
)

func TestTailSettles(t *testing.T) {
	// A crash marker ends the wait.
	marked := &tail{max: 1 << 10, open: 2}
	go func() {
		marked.Write([]byte("noise\n"))
		marked.Write([]byte("[x:FATAL] Received signal 11 SEGV_MAPERR\n"))
	}()
	if out := marked.settle(time.Hour); !strings.Contains(out, "Received signal 11") {
		t.Fatalf("%q", out)
	}
	// End of every stream ends it too, with whatever was written.
	closed := &tail{max: 1 << 10, open: 2}
	go func() {
		closed.Write([]byte("last words\n"))
		closed.closeStream()
		closed.closeStream()
	}()
	if out := closed.settle(time.Hour); out != "last words\n" {
		t.Fatalf("%q", out)
	}
	if line := crashLine("a\n[x:FATAL] Received signal 11\nb\n"); !strings.Contains(line, "Received signal 11") {
		t.Fatal(line)
	}
	// Otherwise the cap ends it; the output is diagnostic only.
	quiet := &tail{max: 1 << 10, open: 1}
	quiet.Write([]byte("nothing telling\n"))
	if out := quiet.settle(time.Millisecond); out != "nothing telling\n" {
		t.Fatalf("%q", out)
	}
	// The tail keeps only the last bytes.
	small := &tail{max: 4, open: 1}
	small.Write([]byte("abcdef"))
	if small.String() != "cdef" {
		t.Fatal(small.String())
	}
}
