package driver

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// cliDisabledFeatures and the argument lists below reproduce the browser
// command line the Vivliostyle CLI 11.6.1 (launchBrowser) produces through
// puppeteer-core 25.10.0 (ChromeLauncher.defaultArgs) for a headless build,
// in the same order, with --remote-debugging-pipe in place of
// --remote-debugging-port=0.
var puppeteerDefaults = []string{
	"--allow-pre-commit-input", "--disable-background-networking", "--disable-background-timer-throttling",
	"--disable-backgrounding-occluded-windows", "--disable-breakpad", "--disable-client-side-phishing-detection",
	"--disable-component-extensions-with-background-pages", "--disable-crash-reporter", "--disable-default-apps",
	"--disable-dev-shm-usage", "--disable-hang-monitor", "--disable-infobars", "--disable-ipc-flooding-protection",
	"--disable-popup-blocking", "--disable-prompt-on-repost", "--disable-renderer-backgrounding",
	"--disable-search-engine-choice-screen", "--disable-sync", "--enable-automation", "--export-tagged-pdf",
	"--force-color-profile=srgb", "--generate-pdf-document-outline", "--metrics-recording-only", "--no-first-run",
	"--password-store=basic", "--use-mock-keychain",
}

var puppeteerDisabled = []string{"Translate", "AcceptCHFrame", "MediaRouter", "OptimizationHints",
	"WebUIReloadButton", "WebUIOmniboxPopup", "WebUIOmniboxAimPopup", "ProcessPerSiteUpToMainFrameThreshold",
	"IsolateSandboxedIframes"}

var cliDisabled = []string{"AcceptCHFrame", "AvoidUnnecessaryBeforeUnloadCheckSync", "DestroyProfileOnBrowserClose",
	"DialMediaRouteProvider", "GlobalMediaControls", "HttpsUpgrades", "LensOverlay", "MediaRouter", "PaintHolding",
	"ThirdPartyStoragePartitioning", "Translate", "AutoDeElevate", "RenderDocument"}

// Arguments returns the browser arguments for a headless build.
func Arguments(userDataDir string) []string {
	args := append([]string{}, puppeteerDefaults...)
	args = append(args, "--disable-features="+strings.Join(append(append([]string{}, puppeteerDisabled...), cliDisabled...), ","),
		"--enable-features=PdfOopif,CDPScreenshotNewSurface",
		"--headless=new", "--hide-scrollbars", "--mute-audio", "--disable-extensions", "about:blank",
		"--disable-field-trial-config", "--disable-back-forward-cache", "--disable-component-update",
		"--no-default-browser-check", "--no-service-autorun", "--unsafely-disable-devtools-self-xss-warnings",
		"--edge-skip-compat-layer-relaunch")
	if runtime.GOOS == "darwin" {
		args = append(args, "--enable-unsafe-swiftshader")
	}
	args = append(args, "--no-sandbox", "--hide-scrollbars", "--mute-audio",
		"--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4",
		"--disable-web-security", "--force-device-scale-factor=1", "--lang=en")
	if runtime.GOOS == "darwin" {
		args = append(args, "-AppleLanguages", "(en)")
	}
	return append(args, "--no-startup-window", "--remote-debugging-pipe", "--user-data-dir="+userDataDir)
}

// Browser is one running browser and its CDP connection.
type Browser struct {
	cmd     *exec.Cmd
	conn    *conn
	profile string
	Args    []string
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
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		os.RemoveAll(profile)
		return nil, err
	}
	toBrowser.Close()
	fromBrowser.Close()
	b := &Browser{cmd: cmd, conn: newConn(responses, commands), profile: profile, Args: args}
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

// Version is the browser's product string, as the CLI records it.
func (b *Browser) Version() (string, error) {
	var v struct {
		Product string `json:"product"`
	}
	err := b.conn.call("", "Browser.getVersion", nil, &v)
	return v.Product, err
}

// Close stops the browser and removes its profile.
func (b *Browser) Close() {
	_ = b.conn.call("", "Browser.close", nil, nil)
	done := make(chan struct{})
	go func() { _ = b.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		_ = b.cmd.Process.Kill()
		<-done
	}
	os.RemoveAll(b.profile)
}
