//go:build linux || darwin

package driver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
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
		if strings.HasPrefix(mode, "crash") || strings.HasPrefix(mode, "viewer") {
			fakeTab(out, mode, raw)
			continue
		}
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

var evaluations int

// fakeTab answers a render's commands for one tab (target T1, session S1)
// and, at the second layout poll, makes the tab fail as mode says:
// crash-inspector (Inspector.targetCrashed), crash-detach
// (Target.detachedFromTarget) or crash-exit (the browser exits).
func fakeTab(out *os.File, mode string, raw []byte) {
	var m struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
	}
	_ = json.Unmarshal(raw[:len(raw)-1], &m)
	send := func(v any) {
		b, _ := json.Marshal(v)
		_, _ = out.Write(append(b, 0))
	}
	result := map[string]any{}
	switch m.Method {
	case "Browser.getVersion":
		result = map[string]any{"product": "Fake/1"}
	case "Target.createTarget":
		result = map[string]any{"targetId": "T1"}
	case "Target.attachToTarget":
		result = map[string]any{"sessionId": "S1"}
	case "Runtime.evaluate":
		result = map[string]any{"result": map[string]any{"value": ""}}
		evaluations++
		if strings.HasPrefix(mode, "viewer") {
			fakeViewerStatus(out, mode, raw, m.ID, send)
			return
		}
	}
	send(map[string]any{"id": m.ID, "result": result})
	if m.Method == "Browser.close" {
		os.Exit(0)
	}
	if m.Method == "Runtime.evaluate" && evaluations == 2 {
		os.Stderr.WriteString("[1:1:fake:FATAL] Received signal 11 SEGV_MAPERR 000000000000\n")
		// Close the output, so the driver sees all of it without a clock.
		os.Stdout.Close()
		os.Stderr.Close()
		switch mode {
		case "crash-inspector":
			send(map[string]any{"method": "Inspector.targetCrashed", "sessionId": "S1", "params": map[string]any{}})
		case "crash-detach":
			send(map[string]any{"method": "Target.detachedFromTarget", "params": map[string]any{"sessionId": "S1", "targetId": "T1"}})
		case "crash-exit":
			os.Exit(1)
		}
	}
}

var bodyPolls int

// fakeViewerStatus answers the layout wait for the viewer modes: readyState
// is "complete" at once; the body reports status loading and aria-busy for
// three polls and then complete ("viewer-settles", after which the next
// script crashes the tab so the render ends) or never ("viewer-stuck").
func fakeViewerStatus(out *os.File, mode string, raw []byte, id int64, send func(any)) {
	text := string(raw)
	value := any("")
	switch {
	case strings.Contains(text, "data-vivliostyle-viewer-status"):
		bodyPolls++
		value = map[string]any{"status": "loading", "busy": "true"}
		if mode == "viewer-settles" && bodyPolls > 3 {
			value = map[string]any{"status": "complete", "busy": "null"}
		}
	case strings.Contains(text, "coreViewer.readyState"):
		value = "complete"
	default:
		if mode == "viewer-settles" {
			os.Stderr.WriteString(fmt.Sprintf("[fake:FATAL] Received signal 11 after %d body polls\n", bodyPolls))
			os.Stdout.Close()
			os.Stderr.Close()
			send(map[string]any{"id": id, "result": map[string]any{"result": map[string]any{"value": ""}}})
			send(map[string]any{"method": "Inspector.targetCrashed", "sessionId": "S1", "params": map[string]any{}})
			return
		}
	}
	send(map[string]any{"id": id, "result": map[string]any{"result": map[string]any{"value": value}}})
}
