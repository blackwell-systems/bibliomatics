package driver

import (
	"context"
	"os"
	"testing"
	"time"
)

// With a real browser (BIBLIOMATICS_TEST_CHROME, set by the driver spike
// workflow), TargetTopsScript returns every target's top in layout px
// relative to its page container, also on hidden pages and while the
// spread is scaled for the screen as the viewer scales it, and leaves the
// document exactly as it was.
func TestTargetTopsScriptLayoutPx(t *testing.T) {
	chrome := os.Getenv("BIBLIOMATICS_TEST_CHROME")
	if chrome == "" {
		t.Skip("BIBLIOMATICS_TEST_CHROME not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	b, err := Launch(ctx, chrome)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := b.conn.callContext(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		t.Fatal(err)
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := b.conn.callContext(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		t.Fatal(err)
	}
	p := &page{b: b, ctx: ctx, session: attached.SessionID}
	// The viewer on screen: output pixel ratio 8, the spread zoomed by 8 and
	// scaled to 1.3304788 overall; one page shown, the others hidden; page
	// containers with and without a style attribute.
	setup := `(() => {
  document.body.innerHTML = '<div id="vivliostyle-viewer-viewport" style="--viv-outputPixelRatio: 8; --viv-outputScale: 1.3304788200032482;">' +
    '<div data-vivliostyle-outer-zoom-box=""><div data-vivliostyle-spread-container="" style="zoom: 8; transform: scale(0.16630985250040603); transform-origin: 0 0;"></div></div></div>';
  const spread = document.querySelector("[data-vivliostyle-spread-container]");
  const styles = [null, "width: 100px; height: 50px; display: block;", "display:none;  WIDTH:100px ;height: 40px", "visibility: visible; display: none; page: p;"];
  styles.forEach((s, i) => {
    const c = document.createElement("div");
    c.setAttribute("data-vivliostyle-page-container", "");
    if (s !== null) c.setAttribute("style", s);
    c.innerHTML = '<div style="height: ' + (10 + i) + '.0078125px"></div><p style="margin: 0" id="viv-id-t' + i + '">x</p>';
    spread.append(c);
  });
  return true;
})()`
	if err := p.evaluate(setup, false, nil); err != nil {
		t.Fatal(err)
	}
	var before, after string
	html := `document.documentElement.outerHTML`
	if err := p.evaluate(html, false, &before); err != nil {
		t.Fatal(err)
	}
	// On screen the spread is scaled: a plain measurement is not in layout px.
	var plain float64
	if err := p.evaluate(`(() => { const c = document.querySelectorAll("[data-vivliostyle-page-container]")[1];
  return document.getElementById("viv-id-t1").getBoundingClientRect().top - c.getBoundingClientRect().top; })()`, false, &plain); err != nil {
		t.Fatal(err)
	}
	if plain == 11.0078125 {
		t.Fatal("the screen scaling is not in effect; the test proves nothing")
	}
	var measured [][]any
	if err := p.evaluate(TargetTopsScript, false, &measured); err != nil {
		t.Fatal(err)
	}
	if err := p.evaluate(html, false, &after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("the document changed:\n%s\n%s", before, after)
	}
	if len(measured) != 4 {
		t.Fatalf("measured %v", measured)
	}
	for i, m := range measured {
		if m[1].(float64) != float64(i) || m[2].(float64) != float64(10+i)+0.0078125 {
			t.Errorf("target %d: %v, want top %v", i, m, float64(10+i)+0.0078125)
		}
	}
}
