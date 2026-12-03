package quality

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuality(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "coverage.json"), []byte(`{"total":10,"states":{"complete":1},"unplanned":9}`), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := Summarize(dir)
	if e != nil || r.ReleaseApproved || len(r.Stages) != 6 || r.Stages[2].Status != "incomplete" {
		t.Fatal(r, e)
	}
	if e = os.WriteFile(filepath.Join(dir, "diagnostics.json"), []byte(`{"blocking":1,"diagnostics":[{"disposition":"blocking"}]}`), 0600); e != nil {
		t.Fatal(e)
	}
	r, e = Summarize(dir)
	if e != nil || r.Stages[0].Status != "fail" {
		t.Fatal(r, e)
	}
	var b bytes.Buffer
	if e = RenderHTML(&b, r); e != nil || !strings.Contains(b.String(), "1 blocking") {
		t.Fatal(b.String(), e)
	}
	if e = os.WriteFile(filepath.Join(dir, "diagnostics.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Summarize(dir); e == nil {
		t.Fatal("accepted missing report fields")
	}
}
