package driver

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// The browser command line equals the one the reference renderer (the
// Vivliostyle CLI 11.6.1 on puppeteer-core 25.10.0) was observed to launch
// headless Chrome with: captured by the driver spike from
// /proc/<pid>/cmdline on Linux (run 50413672958) and with ps on macOS (run
// 50268629611), in the same order, with --remote-debugging-pipe in place of
// --remote-debugging-port=0. The spike compares the two on every run
// (browser_args in its report).
//
// puppeteerSwitches and puppeteerDisabledFeatures are puppeteer-core
// 25.10.0's defaults for a headless Chrome launch (ChromeLauncher;
// Apache-2.0, Copyright 2017 Google Inc.; see NOTICE).
var puppeteerSwitches = []string{
	"--allow-pre-commit-input", "--disable-background-networking", "--disable-background-timer-throttling",
	"--disable-backgrounding-occluded-windows", "--disable-breakpad", "--disable-client-side-phishing-detection",
	"--disable-component-extensions-with-background-pages", "--disable-crash-reporter", "--disable-default-apps",
	"--disable-dev-shm-usage", "--disable-hang-monitor", "--disable-infobars", "--disable-ipc-flooding-protection",
	"--disable-popup-blocking", "--disable-prompt-on-repost", "--disable-renderer-backgrounding",
	"--disable-search-engine-choice-screen", "--disable-sync", "--enable-automation", "--export-tagged-pdf",
	"--force-color-profile=srgb", "--generate-pdf-document-outline", "--metrics-recording-only", "--no-first-run",
	"--password-store=basic", "--use-mock-keychain",
}

var puppeteerDisabledFeatures = []string{"Translate", "AcceptCHFrame", "MediaRouter", "OptimizationHints",
	"WebUIReloadButton", "WebUIOmniboxPopup", "WebUIOmniboxAimPopup", "ProcessPerSiteUpToMainFrameThreshold",
	"IsolateSandboxedIframes"}

// referenceDisabledFeatures are the features the observed command line
// disables after puppeteer's, in its single --disable-features switch.
var referenceDisabledFeatures = []string{"AcceptCHFrame", "AvoidUnnecessaryBeforeUnloadCheckSync", "DestroyProfileOnBrowserClose",
	"DialMediaRouteProvider", "GlobalMediaControls", "HttpsUpgrades", "LensOverlay", "MediaRouter", "PaintHolding",
	"ThirdPartyStoragePartitioning", "Translate", "AutoDeElevate", "RenderDocument"}

// Arguments returns the browser arguments for a headless launch:
// puppeteer's defaults, then the reference renderer's own switches. Like
// puppeteer-core's launcher, it puts about:blank between them only when
// every one of those switches starts with "-". On darwin the observed
// switches include "-AppleLanguages" "(en)", so there is no about:blank;
// adding one there gives the headless browser two initial targets, which it
// refuses.
func Arguments(userDataDir string) []string { return argumentsFor(runtime.GOOS, userDataDir) }

func argumentsFor(goos, userDataDir string) []string {
	args := append([]string{}, puppeteerSwitches...)
	args = append(args, "--disable-features="+strings.Join(append(append([]string{}, puppeteerDisabledFeatures...), referenceDisabledFeatures...), ","),
		"--enable-features=PdfOopif,CDPScreenshotNewSurface",
		"--headless=new", "--hide-scrollbars", "--mute-audio", "--disable-extensions")
	own := referenceSwitches(goos)
	every := true
	for _, a := range own {
		if !strings.HasPrefix(a, "-") {
			every = false
		}
	}
	if every {
		args = append(args, "about:blank")
	}
	args = append(args, own...)
	return append(args, "--remote-debugging-pipe", "--user-data-dir="+userDataDir)
}

// referenceSwitches are the switches the observed command line has after
// puppeteer's defaults on goos (Linux, and macOS with two more).
func referenceSwitches(goos string) []string {
	args := []string{"--disable-field-trial-config", "--disable-back-forward-cache", "--disable-component-update",
		"--no-default-browser-check", "--no-service-autorun", "--unsafely-disable-devtools-self-xss-warnings",
		"--edge-skip-compat-layer-relaunch"}
	if goos == "darwin" {
		args = append(args, "--enable-unsafe-swiftshader")
	}
	args = append(args, "--no-sandbox", "--hide-scrollbars", "--mute-audio",
		"--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4",
		"--disable-web-security", "--force-device-scale-factor=1", "--lang=en")
	if goos == "darwin" {
		args = append(args, "-AppleLanguages", "(en)")
	}
	return append(args, "--no-startup-window")
}

// closeTimeout is how long Close waits for the browser to exit.
var closeTimeout = 10 * time.Second

// Browser is one running browser and its CDP connection.
type Browser struct {
	cmd     *exec.Cmd
	conn    *conn
	profile string
	Args    []string
	exited  chan struct{} // closed once the browser process has been reaped
	output  *tail         // the browser's last output, for crash reports
}

// recentOutput is the browser's last output (stdout and stderr).
func (b *Browser) recentOutput() string {
	if b.output == nil {
		return ""
	}
	return b.output.String()
}

// Launch starts the browser executable with Arguments and a fresh profile.
func Launch(ctx context.Context, executable string) (*Browser, error) {
	profile, err := os.MkdirTemp("", "bibliomatics-browser-")
	if err != nil {
		return nil, err
	}
	toBrowser, commands, err := os.Pipe()
	if err != nil {
		os.RemoveAll(profile)
		return nil, err
	}
	responses, fromBrowser, err := os.Pipe()
	if err != nil {
		os.RemoveAll(profile)
		return nil, err
	}
	args := Arguments(profile)
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.ExtraFiles = []*os.File{toBrowser, fromBrowser} // File descriptors 3 and 4.
	cmd.Env = append(os.Environ(), "LANG=en.UTF-8")
	// The browser's stdout and stderr are copied to ours and kept in a tail
	// for crash reports. The pipes are ours, so helper processes that
	// inherit them never hold Wait open; the tail notes when both close.
	output := &tail{max: 16 << 10, open: 2}
	outR, outW, err := os.Pipe()
	if err != nil {
		os.RemoveAll(profile)
		return nil, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		os.RemoveAll(profile)
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = outW, errW
	ownProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		for _, f := range []*os.File{outR, outW, errR, errW} {
			f.Close()
		}
		os.RemoveAll(profile)
		return nil, err
	}
	outW.Close()
	errW.Close()
	for _, r := range []*os.File{outR, errR} {
		go func(r *os.File) {
			_, _ = io.Copy(io.MultiWriter(os.Stderr, output), r)
			r.Close()
			output.closeStream()
		}(r)
	}
	toBrowser.Close()
	fromBrowser.Close()
	b := &Browser{cmd: cmd, conn: newConn(responses, commands), profile: profile, Args: args, exited: make(chan struct{}), output: output}
	go func() { _ = cmd.Wait(); close(b.exited) }()
	var v struct{}
	deadline := time.Now().Add(60 * time.Second)
	for {
		if err = b.conn.call("", "Browser.getVersion", nil, &v); err == nil {
			return b, nil
		}
		if time.Now().After(deadline) {
			b.Close()
			return nil, fmt.Errorf("browser did not answer: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Version is the browser's product string (Browser.getVersion product).
func (b *Browser) Version() (string, error) {
	var v struct {
		Product string `json:"product"`
	}
	err := b.conn.call("", "Browser.getVersion", nil, &v)
	return v.Product, err
}

// Alive reports whether the browser process runs and its connection is open.
func (b *Browser) Alive() bool {
	select {
	case <-b.exited:
		return false
	default:
		return !b.conn.closed()
	}
}

// PID is the browser's process ID. On linux and darwin (ProcessGroup) it is
// also the ID of the browser's own process group, which holds its helper
// processes.
func (b *Browser) PID() int { return b.cmd.Process.Pid }

// Close asks the browser to close and waits up to 10 seconds for it to
// exit; if it has not exited by then, or does not answer, it kills the
// browser's process group (the browser alone on other platforms). It
// removes the profile.
func (b *Browser) Close() {
	answered := make(chan struct{})
	go func() { _ = b.conn.call("", "Browser.close", nil, nil); close(answered) }()
	deadline := time.NewTimer(closeTimeout)
	defer deadline.Stop()
	exited := false
	select {
	case <-answered:
		select {
		case <-b.exited:
			exited = true
		case <-deadline.C:
		}
	case <-b.exited:
		exited = true
	case <-deadline.C:
	}
	if !exited {
		// The leader had not exited a moment ago, so its group ID is still
		// its own.
		_ = killGroup(b.cmd)
		<-b.exited
	}
	os.RemoveAll(b.profile)
}
