//go:build linux || darwin

package driver

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The fake browser launches through file descriptors 3 and 4
// (exec.Cmd.ExtraFiles), which only unix platforms support.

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

func TestForBrowserPicksTheProvedEntry(t *testing.T) {
	saved := SupportedViewers
	defer func() { SupportedViewers = saved }()
	build := Viewer{Viewer: "9.9.9", Core: "9.9.9", IndexSHA256: "i", BundleSHA256: "b", Reference: "0"}
	a, fake := build, build
	a.Browser, fake.Browser = "Other/1", "Fake/1"
	SupportedViewers = append(append([]Viewer{}, saved...), a, fake)
	inst := Installation{Viewer: a, Lib: "/lib"}
	b := fakeLaunch(t, "ok")
	defer b.Close()
	got, err := inst.ForBrowser(b)
	if err != nil || got.Viewer != fake || got.Lib != "/lib" {
		t.Fatal(got, err)
	}
	if !inst.Supports(fake) || !inst.Supports(a) || inst.Supports(saved[0]) {
		t.Fatal("Supports")
	}
	SupportedViewers = append(append([]Viewer{}, saved...), a)
	if _, err := inst.ForBrowser(b); err == nil || !strings.Contains(err.Error(), "Other/1") {
		t.Fatal(err)
	}
	// Both proved browsers of the pinned viewer are supported.
	if len(saved) < 2 || saved[0].Browser != "Chrome/152.0.7977.75" || saved[1].Browser != "Chrome/159.0.8154.112" ||
		!sameBuild(saved[0], saved[1]) {
		t.Fatal(saved)
	}
}
