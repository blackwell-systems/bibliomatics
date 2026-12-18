package driver

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// With a real browser (BIBLIOMATICS_TEST_CHROME, set by the driver spike
// workflow), ShownTargetsScript measures every page's targets and leaves
// every page container's style attribute byte-identical: absent, without a
// display, with an important display and with unusual spacing and case.
func TestShownTargetsScriptRestoresStyles(t *testing.T) {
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
	styles := []*string{nil, ptr("width: 100px; height: 50px;"), ptr("display: block !important; width: 100px;"),
		ptr("display:none;  WIDTH:100px ;height: 40px"), ptr("visibility: visible; width: 100px; display: none; page: p;")}
	b2, _ := json.Marshal(styles)
	setup := `(() => {
  const styles = ` + string(b2) + `;
  document.body.innerHTML = '<div id="vivliostyle-viewer-viewport"><div><div></div></div></div>';
  const spread = document.querySelector("#vivliostyle-viewer-viewport > div > div");
  styles.forEach((s, i) => {
    const c = document.createElement("div");
    c.setAttribute("data-vivliostyle-page-container", "");
    if (s !== null) c.setAttribute("style", s);
    c.innerHTML = '<div style="height: ' + (10 + i) + '.5px"></div><p style="margin: 0" id="viv-id-t' + i + '">x</p>';
    spread.append(c);
  });
  return true;
})()`
	if err := p.evaluate(setup, false, nil); err != nil {
		t.Fatal(err)
	}
	attrs := `[...document.querySelectorAll("[data-vivliostyle-page-container]")].map((c) => c.getAttribute("style"))`
	var before, after []*string
	if err := p.evaluate(attrs, false, &before); err != nil {
		t.Fatal(err)
	}
	var measured [][]any
	if err := p.evaluate(ShownTargetsScript, false, &measured); err != nil {
		t.Fatal(err)
	}
	if err := p.evaluate(attrs, false, &after); err != nil {
		t.Fatal(err)
	}
	if len(before) != len(styles) || len(after) != len(before) {
		t.Fatalf("containers: %d before, %d after", len(before), len(after))
	}
	for i := range before {
		if (before[i] == nil) != (after[i] == nil) || (before[i] != nil && *before[i] != *after[i]) {
			t.Errorf("container %d: style %v became %v", i, deref(before[i]), deref(after[i]))
		}
	}
	if len(measured) != len(styles) {
		t.Fatalf("measured %v", measured)
	}
	for i, m := range measured {
		// Each target sits below its page's spacer, on every page, hidden or not.
		if m[1].(float64) != float64(i) || m[2].(float64) != float64(10+i)+0.5 {
			t.Errorf("target %d: %v", i, m)
		}
	}
}

func ptr(s string) *string { return &s }

func deref(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
