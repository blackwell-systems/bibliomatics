package driver

import (
	"io"
	"strings"
	"sync"
	"testing"
)

// pipeConn is a conn whose browser side the test writes.
func pipeConn(t *testing.T) (*conn, io.Writer) {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { w.Close() })
	return newConn(r, io.Discard), w
}

func TestEventsReachOnlyTheirSession(t *testing.T) {
	c, browser := pipeConn(t)
	var mu sync.Mutex
	got := map[string][]string{}
	var wg sync.WaitGroup
	wg.Add(2)
	for _, s := range []string{"A", "B"} {
		c.subscribe(s, func(m message) {
			mu.Lock()
			got[s] = append(got[s], m.Method)
			mu.Unlock()
			if m.Method == "Done" {
				wg.Done()
			}
		})
	}
	unsubscribe := c.subscribe("C", func(m message) { t.Errorf("unsubscribed session received %s", m.Method) })
	unsubscribe()
	for _, e := range []string{`{"method":"Runtime.exceptionThrown","sessionId":"A"}`, `{"method":"Network.responseReceived","sessionId":"B"}`,
		`{"method":"Runtime.consoleAPICalled","sessionId":"C"}`, `{"method":"Target.targetCreated"}`,
		`{"method":"Done","sessionId":"B"}`, `{"method":"Done","sessionId":"A"}`} {
		if _, err := browser.Write(append([]byte(e), 0)); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(got["A"], ",") != "Runtime.exceptionThrown,Done" || strings.Join(got["B"], ",") != "Network.responseReceived,Done" {
		t.Fatal(got)
	}
}
