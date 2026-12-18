package driver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Options select one render of a single HTML entry (the CLI's webbook mode).
type Options struct {
	Entry     string // the entry HTML file
	Port      int    // the CLI's --port; destination names embed it
	ViewerLib string // the installed @vivliostyle/viewer/lib directory
	Timeout   time.Duration
	// SingleDocument renders only the entry, as the CLI's --single-doc
	// (bookMode=false). By default the viewer runs in book mode and also
	// loads every document the entry's table of contents links to.
	SingleDocument bool
	// Inspect, if set, is a JavaScript expression evaluated in the page
	// after layout (before the TOC is shown); its JSON value is returned.
	Inspect string
	// Overlay serves these bytes instead of the files at the given paths
	// (relative to the entry's directory), for example sentinel stylesheets.
	Overlay map[string][]byte
	// Set, if given, prints every listed appearance from the one layout
	// instead of printing the document once.
	Set *Set
	// IsolatedContext renders in a browser context of its own (as an
	// incognito window), created for the render and disposed after it, so
	// concurrent renders never share a renderer process or storage. Its
	// equivalence with the CLI must be proved before it is relied on.
	IsolatedContext bool
	// Server, if given, serves the render instead of a server of its own:
	// the entry must be a file directly in the server's document directory,
	// and Port and ViewerLib must be zero or the server's. Renders may share
	// one server concurrently.
	Server *Server
}

// Result is a render: the post-processed PDF and what was read from the viewer.
type Result struct {
	PDF            []byte          `json:"-"`
	RawPDF         []byte          `json:"-"`
	Metadata       json.RawMessage `json:"metadata"`
	TOC            json.RawMessage `json:"toc"`
	PageSizes      []PageSize      `json:"page_sizes"`
	Progression    string          `json:"page_progression"`
	CoreVersion    string          `json:"viewer_core_version"`
	BrowserVersion string          `json:"browser_version"`
	Inspect        json.RawMessage `json:"inspect,omitempty"`
	Seconds        map[string]float64
	// Appearances holds each derived appearance of a Set render.
	Appearances map[string]*Derived `json:"appearances,omitempty"`
	// Geometry is the layout's fingerprint in a Set render.
	Geometry *Fingerprint `json:"geometry,omitempty"`
}

// PageSize is one laid-out page as the viewer sized it, in PDF points.
// BleedInset and Bleed are nil when the viewer gave the page no bleed box.
type PageSize struct {
	Width      float64  `json:"width"`       // the whole page, crop mark area included
	Height     float64  `json:"height"`      // the whole page, crop mark area included
	BleedInset *float64 `json:"bleed_inset"` // from the page edge to the bleed box
	Bleed      *float64 `json:"bleed"`       // from the bleed box to the trim box
	// Rotation is "rotate-left" or "rotate-right" for a page the viewer
	// prints turned (CSS page-orientation), and empty otherwise.
	Rotation string `json:"rotation,omitempty"`
}

type page struct {
	b       *Browser
	ctx     context.Context // the render's deadline bounds every command
	session string
	mu      sync.Mutex
	errors  []string
}

func (p *page) call(method string, params, result any) error {
	return p.b.conn.callContext(p.ctx, p.session, method, params, result)
}

// evaluate runs an expression in the page's main world and decodes its value.
func (p *page) evaluate(expr string, await bool, result any) error {
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	err := p.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": await}, &r)
	if err != nil {
		return err
	}
	if r.ExceptionDetails != nil {
		d := r.ExceptionDetails.Text
		if r.ExceptionDetails.Exception != nil {
			d = r.ExceptionDetails.Exception.Description
		}
		return fmt.Errorf("page script failed: %s", d)
	}
	if result != nil {
		raw := r.Result.Value
		if len(raw) == 0 {
			raw = json.RawMessage("null")
		}
		return json.Unmarshal(raw, result)
	}
	return nil
}

// ViewerURL is the viewer URL for a single entry served on port, in book
// mode.
func ViewerURL(port int, entry string) string {
	return viewerURL(port, entry, false)
}

// viewerURL builds the viewer URL from the viewer's documented hash
// parameters: src (the document URL, with "&" escaped), bookMode (false for
// a single document, so the viewer does not follow the entry's table of
// contents into other documents) and renderAllPages=true.
func viewerURL(port int, entry string, single bool) string {
	root := fmt.Sprintf("http://localhost:%d", port)
	src := root + DocumentBase + "/" + url.PathEscape(filepath.Base(entry))
	return root + ViewerBase + "/index.html#src=" + strings.ReplaceAll(src, "&", "%26") +
		fmt.Sprintf("&bookMode=%t&renderAllPages=true", !single)
}

// contentsScript reads the viewer's table of contents. coreViewer.getTOC()
// returns the structure only once the table of contents has been shown, so
// the script asks the viewer to show it, waits for the viewer's "done" event
// for its "toc" action, reads the structure, and asks the viewer to hide the
// table of contents again before anything is printed.
const contentsScript = `(() => {
  const viewer = window.coreViewer;
  return new Promise((deliver) => {
    const whenShown = (event) => {
      if (event.a === "toc") {
        viewer.removeListener("done", whenShown);
        const items = viewer.getTOC();
        viewer.showTOC(false);
        deliver(items);
      }
    };
    viewer.addListener("done", whenShown);
    viewer.showTOC(true);
  });
})()`

// pageMeasureScript reports each page container's inline width and height
// and its bleed box's inline left offset and left padding, as numbers of
// CSS px (null when the box or the value is missing), and the container's
// page orientation attribute. Its argument is the page container selector.
const pageMeasureScript = `(function (selector) {
  const px = (text) => {
    const value = parseFloat(text);
    return Number.isNaN(value) ? null : value;
  };
  return Array.from(document.querySelectorAll(selector), (container) => {
    const bleed = container.querySelector("div[data-vivliostyle-bleed-box]");
    return {
      width: px(container.style.width),
      height: px(container.style.height),
      bleedLeft: bleed ? px(bleed.style.left) : null,
      bleedPadding: bleed ? px(bleed.style.paddingLeft) : null,
      orientation: container.getAttribute("data-vivliostyle-page-orientation"),
    };
  });
})`

// pageMeasure is one page container as pageMeasureScript reports it.
type pageMeasure struct {
	Width        *float64 `json:"width"`
	Height       *float64 `json:"height"`
	BleedLeft    *float64 `json:"bleedLeft"`
	BleedPadding *float64 `json:"bleedPadding"`
	Orientation  *string  `json:"orientation"`
}

// pointsPerPx converts CSS px to PDF points: an inch is 96 CSS px (CSS
// Values and Units 4, absolute lengths) and 72 points (ISO 32000-1 8.3.2.3).
const pointsPerPx = 72.0 / 96

// pageSize converts a measurement to points. A missing width or height
// becomes 0, which PostProcess treats as unmeasured.
func (m pageMeasure) pageSize() PageSize {
	pt := func(px *float64) *float64 {
		if px == nil {
			return nil
		}
		v := *px * pointsPerPx
		return &v
	}
	var s PageSize
	if w := pt(m.Width); w != nil {
		s.Width = *w
	}
	if h := pt(m.Height); h != nil {
		s.Height = *h
	}
	s.BleedInset, s.Bleed = pt(m.BleedLeft), pt(m.BleedPadding)
	if m.Orientation != nil && (*m.Orientation == "rotate-left" || *m.Orientation == "rotate-right") {
		s.Rotation = *m.Orientation
	}
	return s
}

var versionText = regexp.MustCompile(`^.*?: (\d[-+.\w]+).*$`)

// Render lays the entry out in a new tab of b and prints it. Any number of
// Render calls may run concurrently on one Browser, each in its own tab.
//
// o.Timeout (30 minutes by default) bounds every browser command of the
// render. When a render fails or times out, Render returns an error and
// closes its tab. When its tab's renderer crashes or the tab detaches
// (Inspector.targetCrashed, Target.targetCrashed, Target.detachedFromTarget)
// or the browser exits or its connection closes, Render returns at once,
// without waiting for the deadline, with a *CrashError naming the stage
// and carrying the browser's last output. The Browser stays usable for
// other in-flight and later renders as long as the browser process itself
// runs; after the browser exits Alive reports false: relaunch it. Render
// does not retry.
func Render(ctx context.Context, b *Browser, o Options) (_ *Result, err error) {
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	// A crash or detach of the render's tab, or the browser's exit,
	// cancels every wait at once with a *CrashError as the cause.
	ctx, crash := context.WithCancelCause(ctx)
	defer crash(nil)
	var stageMu sync.Mutex
	stage := "target"
	setStage := func(name string) {
		stageMu.Lock()
		stage = name
		stageMu.Unlock()
	}
	crashed := func(reason string) {
		stageMu.Lock()
		at := stage
		stageMu.Unlock()
		crash(&CrashError{Stage: at, Reason: reason, Output: b.recentOutput()})
	}
	defer func() {
		var ce *CrashError
		if err != nil && errors.As(context.Cause(ctx), &ce) {
			// The crash output reaches us through a pipe and may trail the
			// CDP event: wait for a crash marker or the end of the output.
			if b.output != nil {
				ce.Output = b.output.settle(crashOutputCap)
			}
			err = ce
		}
	}()
	go func() {
		select {
		case <-b.conn.done:
			crashed("the browser connection closed")
		case <-b.exited:
			crashed("the browser exited")
		case <-ctx.Done():
		}
	}()
	abs, aerr := filepath.Abs(o.Entry)
	if aerr != nil {
		return nil, aerr
	}
	srv := o.Server
	if srv == nil {
		if srv, err = StartServer(o.Port, filepath.Dir(abs), o.ViewerLib); err != nil {
			return nil, err
		}
		defer srv.Close()
	} else if err := srv.accepts(abs, o.Port, o.ViewerLib); err != nil {
		return nil, err
	}
	if len(o.Overlay) > 0 {
		release, err := srv.addOverlay(o.Overlay)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	o.Port = srv.Port()
	res := &Result{Seconds: map[string]float64{}}
	mark := time.Now()
	lap := func(name string) {
		res.Seconds[name] = time.Since(mark).Seconds()
		mark = time.Now()
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	create := map[string]any{"url": "about:blank"}
	if o.IsolatedContext {
		var bc struct {
			ID string `json:"browserContextId"`
		}
		if err := b.conn.callContext(ctx, "", "Target.createBrowserContext", map[string]any{"disposeOnDetach": true}, &bc); err != nil {
			return nil, err
		}
		defer func() {
			closing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = b.conn.callContext(closing, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": bc.ID}, nil)
		}()
		create["browserContextId"] = bc.ID
	}
	if err := b.conn.callContext(ctx, "", "Target.createTarget", create, &target); err != nil {
		return nil, err
	}
	defer func() {
		// Close the tab even after the render's deadline, but never wait
		// long for a browser that does not answer.
		closing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = b.conn.callContext(closing, "", "Target.closeTarget", map[string]any{"targetId": target.TargetID}, nil)
	}()
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := b.conn.callContext(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return nil, err
	}
	p := &page{b: b, ctx: ctx, session: attached.SessionID}
	unwatch := b.conn.subscribe("", func(m message) {
		var e struct {
			TargetID  string `json:"targetId"`
			SessionID string `json:"sessionId"`
		}
		switch m.Method {
		case "Target.targetCrashed":
			if json.Unmarshal(m.Params, &e) == nil && e.TargetID == target.TargetID {
				crashed("the tab's renderer crashed")
			}
		case "Target.detachedFromTarget":
			if json.Unmarshal(m.Params, &e) == nil && e.SessionID == p.session {
				crashed("the tab detached")
			}
		}
	})
	defer unwatch()
	unsubscribe := b.conn.subscribe(p.session, func(m message) {
		switch m.Method {
		case "Inspector.targetCrashed":
			crashed("the tab's renderer crashed")
		case "Inspector.detached":
			var e struct {
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal(m.Params, &e)
			crashed("the inspector detached: " + e.Reason)
		case "Runtime.exceptionThrown":
			var e struct {
				ExceptionDetails struct {
					Text string `json:"text"`
					URL  string `json:"url"`
				} `json:"exceptionDetails"`
			}
			_ = json.Unmarshal(m.Params, &e)
			p.add("exception: " + e.ExceptionDetails.Text + " " + e.ExceptionDetails.URL)
		case "Runtime.consoleAPICalled":
			var e struct {
				Type string `json:"type"`
				Args []struct {
					Value       any    `json:"value"`
					Description string `json:"description"`
				} `json:"args"`
				StackTrace struct {
					CallFrames []struct {
						URL string `json:"url"`
					} `json:"callFrames"`
				} `json:"stackTrace"`
			}
			_ = json.Unmarshal(m.Params, &e)
			if e.Type == "error" && len(e.StackTrace.CallFrames) > 0 &&
				strings.HasSuffix(e.StackTrace.CallFrames[0].URL, "/vivliostyle-viewer.js") {
				text := ""
				for _, a := range e.Args {
					text += fmt.Sprint(a.Value) + a.Description + " "
				}
				p.add("viewer error: " + text)
			}
		case "Network.responseReceived":
			var e struct {
				Response struct {
					URL    string `json:"url"`
					Status int    `json:"status"`
				} `json:"response"`
			}
			_ = json.Unmarshal(m.Params, &e)
			if e.Response.Status >= 400 || e.Response.Status < 200 {
				p.add(fmt.Sprintf("HTTP %d %s", e.Response.Status, e.Response.URL))
			}
		}
	})
	defer unsubscribe()
	for _, step := range []struct {
		method string
		params any
	}{
		// Inspector reports a crash of the tab's renderer at once.
		{"Inspector.enable", nil},
		{"Page.enable", nil},
		{"Runtime.enable", nil},
		{"Network.enable", nil},
		// A persistent browser renders many documents at the same URLs; the
		// CLI starts every render with an empty profile, so no cache.
		{"Network.setCacheDisabled", map[string]any{"cacheDisabled": true}},
		{"Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}},
		// puppeteer's page.setViewport({width: 800, height: 600}).
		{"Emulation.setDeviceMetricsOverride", map[string]any{"mobile": false, "width": 800, "height": 600,
			"deviceScaleFactor": 1, "screenOrientation": map[string]any{"angle": 0, "type": "portraitPrimary"}}},
		{"Emulation.setTouchEmulationEnabled", map[string]any{"enabled": false}},
		{"Page.navigate", map[string]any{"url": viewerURL(o.Port, abs, o.SingleDocument)}},
	} {
		if step.method == "Page.navigate" {
			setStage("navigate")
		}
		if err := p.call(step.method, step.params, nil); err != nil {
			return nil, err
		}
	}
	lap("navigate")
	setStage("layout")
	for {
		var state string
		_ = p.evaluate(`window.coreViewer ? String(window.coreViewer.readyState) : ""`, false, &state)
		if state == "complete" {
			break
		}
		if e := p.firstError(); e != "" {
			return nil, fmt.Errorf("layout: %s", e)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("layout did not complete: %w", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err := p.waitViewerSettled("layout"); err != nil {
		return nil, err
	}
	lap("layout")
	setStage("extract")
	if e := p.firstError(); e != "" {
		return nil, fmt.Errorf("layout: %s", e)
	}
	if o.Inspect != "" {
		if err := p.evaluate(o.Inspect, true, &res.Inspect); err != nil {
			return nil, err
		}
	}
	if err := p.evaluate(`document.querySelector("#vivliostyle-viewer-viewport")?.dataset.vivliostylePageProgression === "rtl" ? "rtl" : "ltr"`, false, &res.Progression); err != nil {
		return nil, err
	}
	var versionLine string
	if err := p.evaluate(`document.querySelector("#vivliostyle-menu_settings .version")?.textContent ?? ""`, false, &versionLine); err != nil {
		return nil, err
	}
	if m := versionText.FindStringSubmatch(versionLine); m != nil {
		res.CoreVersion = m[1]
	}
	if err := p.evaluate(`window.coreViewer.getMetadata()`, false, &res.Metadata); err != nil {
		return nil, err
	}
	if err := p.evaluate(contentsScript, true, &res.TOC); err != nil {
		return nil, err
	}
	var measures []pageMeasure
	if err := p.evaluate(callScript(pageMeasureScript, pageSelector), false, &measures); err != nil {
		return nil, err
	}
	res.PageSizes = make([]PageSize, len(measures))
	for i, m := range measures {
		res.PageSizes[i] = m.pageSize()
	}
	if res.BrowserVersion, err = b.Version(); err != nil {
		return nil, err
	}
	lap("extract")
	setStage("print")
	if o.Set != nil {
		setStage("appearances")
		if err := renderSet(p, o, res, lap); err != nil {
			return nil, err
		}
		return res, nil
	}
	pdf, err := printPDF(p)
	if err != nil {
		return nil, err
	}
	lap("print")
	if e := p.firstError(); e != "" {
		return nil, fmt.Errorf("print: %s", e)
	}
	res.RawPDF = pdf
	res.PDF, err = PostProcess(pdf, res)
	if err != nil {
		return nil, fmt.Errorf("post-process: %w", err)
	}
	lap("postprocess")
	return res, nil
}

func (p *page) add(e string) {
	p.mu.Lock()
	p.errors = append(p.errors, e)
	p.mu.Unlock()
}

func (p *page) firstError() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.errors) == 0 {
		return ""
	}
	return p.errors[0]
}

// WriteFile writes a PDF atomically next to its destination.
func WriteFile(name string, data []byte) error {
	tmp := name + ".partial"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

// printPDF waits for fonts and prints with puppeteer's page.pdf parameters
// as the CLI calls it.
func printPDF(p *page) ([]byte, error) { return printPDFTimed(p, func(string) {}) }

// printPDFTimed is printPDF reporting the end of each step (fonts, print,
// read) to phase.
func printPDFTimed(p *page, phase func(string)) ([]byte, error) {
	if err := p.waitViewerSettled("print"); err != nil {
		return nil, err
	}
	phase("settle")
	if err := p.evaluate(`document.fonts.ready.then(() => true)`, true, nil); err != nil {
		return nil, err
	}
	phase("fonts")
	// puppeteer's page.pdf as the CLI calls it.
	var printed struct {
		Stream string `json:"stream"`
	}
	if err := p.call("Page.printToPDF", map[string]any{
		"transferMode": "ReturnAsStream", "landscape": false, "displayHeaderFooter": false,
		"headerTemplate": "", "footerTemplate": "", "printBackground": true, "scale": 1,
		"paperWidth": 8.5, "paperHeight": 11, "marginTop": 0, "marginBottom": 0, "marginLeft": 0, "marginRight": 0,
		"pageRanges": "", "preferCSSPageSize": true, "generateTaggedPDF": true, "generateDocumentOutline": false,
	}, &printed); err != nil {
		return nil, err
	}
	phase("print")
	var pdf []byte
	for {
		var chunk struct {
			Data          string `json:"data"`
			Base64Encoded bool   `json:"base64Encoded"`
			EOF           bool   `json:"eof"`
		}
		if err := p.call("IO.read", map[string]any{"handle": printed.Stream}, &chunk); err != nil {
			return nil, err
		}
		if chunk.Base64Encoded {
			d, err := base64.StdEncoding.DecodeString(chunk.Data)
			if err != nil {
				return nil, err
			}
			pdf = append(pdf, d...)
		} else {
			pdf = append(pdf, chunk.Data...)
		}
		if chunk.EOF {
			_ = p.call("IO.close", map[string]any{"handle": printed.Stream}, nil)
			break
		}
	}
	phase("read")
	return pdf, nil
}

// viewerStatusScript reads the viewer application's own status from its
// <body>: the pinned viewer (2.47.2, index.html) binds
// data-vivliostyle-viewer-status to its state ("loading", "interactive",
// "complete") and aria-busy to status == "loading" through an observable
// that only notifies once changes stop for 100 ms. coreViewer.readyState
// can reach "complete" before the body does, and a printed body that is
// still aria-busy is tagged as an extra /NonStruct level.
const viewerStatusScript = `(() => ({ status: document.body ? String(document.body.getAttribute("data-vivliostyle-viewer-status")) : "",
  busy: document.body ? String(document.body.getAttribute("aria-busy")) : "" }))()`

// ViewerStatusError reports that the viewer's body never showed a settled
// status (complete, not aria-busy) before the render's deadline.
type ViewerStatusError struct {
	Stage  string
	Status string
	Busy   string
}

func (e *ViewerStatusError) Error() string {
	return fmt.Sprintf("viewer did not settle before %s: body status %q, aria-busy %q", e.Stage, e.Status, e.Busy)
}

// waitViewerSettled waits, on the render's deadline, until the viewer
// body reports status "complete" and is not aria-busy. It is a condition,
// polled every 50 ms, not a delay.
func (p *page) waitViewerSettled(stage string) error {
	var last struct {
		Status string `json:"status"`
		Busy   string `json:"busy"`
	}
	for {
		if err := p.evaluate(viewerStatusScript, false, &last); err == nil && last.Status == "complete" && last.Busy != "true" {
			return nil
		}
		select {
		case <-p.ctx.Done():
			if context.Cause(p.ctx) != nil && !errors.Is(context.Cause(p.ctx), context.DeadlineExceeded) {
				return context.Cause(p.ctx)
			}
			return &ViewerStatusError{Stage: stage, Status: last.Status, Busy: last.Busy}
		case <-time.After(50 * time.Millisecond):
		}
	}
}
