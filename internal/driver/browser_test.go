package driver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for a browser: with
// BIBLIOMATICS_FAKE_BROWSER set it answers CDP on file descriptors 3 and 4.
func TestMain(m *testing.M) {
	if mode := os.Getenv("BIBLIOMATICS_FAKE_BROWSER"); mode != "" {
		fakeBrowser(mode)
		return
	}
	os.Exit(m.Run())
}

// fakeBrowser answers Browser.getVersion; in "hang" mode it starts a helper
// process in its own group and never answers Browser.close.
func fakeBrowser(mode string) {
	in, out := os.NewFile(3, "commands"), os.NewFile(4, "responses")
	if mode == "hang" {
		helper := exec.Command("sleep", "60")
		if err := helper.Start(); err != nil {
			os.Exit(3)
		}
		if f := os.Getenv("BIBLIOMATICS_FAKE_HELPER_PID"); f != "" {
			_ = os.WriteFile(f, []byte(strconv.Itoa(helper.Process.Pid)), 0o644)
		}
	}
	r := bufio.NewReader(in)
	for {
		raw, err := r.ReadBytes(0)
		if err != nil {
			os.Exit(0)
		}
		var m struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(raw[:len(raw)-1], &m)
		switch m.Method {
		case "Browser.getVersion":
			b, _ := json.Marshal(map[string]any{"id": m.ID, "result": map[string]any{"product": "Fake/1"}})
			_, _ = out.Write(append(b, 0))
		case "Browser.close":
			if mode == "hang" {
				continue
			}
			b, _ := json.Marshal(map[string]any{"id": m.ID, "result": map[string]any{}})
			_, _ = out.Write(append(b, 0))
			os.Exit(0)
		}
	}
}

func fakeLaunch(t *testing.T, mode string, env ...string) *Browser {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIBLIOMATICS_FAKE_BROWSER", mode)
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	b, err := Launch(context.Background(), exe)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBrowserCloses(t *testing.T) {
	b := fakeLaunch(t, "ok")
	if v, err := b.Version(); err != nil || v != "Fake/1" {
		t.Fatal(v, err)
	}
	if b.PID() <= 0 {
		t.Fatal("no PID")
	}
	began := time.Now()
	b.Close()
	if time.Since(began) > 5*time.Second {
		t.Fatal("close waited for the timeout")
	}
}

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
