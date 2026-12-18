package units

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

func TestAppearancesConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) error {
		p := filepath.Join(dir, "units.json")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ReadConfig(p)
		return err
	}
	base := `{"schema_version": 1, "entry": "light/book.html", "split": {"by": "part"}, "appearances": `
	good := base + `{"derive": "roles", "primary": "light", "appearances": [
		{"name": "light", "entry": "light/book.html", "output": "light.pdf"},
		{"name": "dark", "entry": "dark/book.html", "output": "dark.pdf"}]}}`
	if err := write(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(good, `"roles"`, `"paint"`, 1),
		strings.Replace(good, `"primary": "light"`, `"primary": "sepia"`, 1),
		strings.Replace(good, `"entry": "light/book.html", "output"`, `"entry": "other/book.html", "output"`, 1),
		strings.Replace(good, `"output": "dark.pdf"`, `"output": "light.pdf"`, 1),
		strings.Replace(good, `"split": {"by": "part"},`, `"split": {"by": "part"}, "render": {"viewer_lib": "v", "browser": "b", "output": "o.pdf", "cache": "c", "port": 14571},`, 1),
	} {
		if err := write(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestSetRecord(t *testing.T) {
	dir := t.TempDir()
	a := &appearanceSet{names: []string{"light", "dark"}, digest: "d1"}
	final := filepath.Join(dir, "unit-1-0123.set.json")
	staged := filepath.Join(dir, "staged.json")
	res := &driver.Result{Appearances: map[string]*driver.Derived{"light": {PDF: []byte("L")}, "dark": {PDF: []byte("D")}}}
	if err := a.writeSet(staged, final, res); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staged, final); err != nil {
		t.Fatal(err)
	}
	pdfs, err := a.readSet(final)
	if err != nil || filepath.Base(pdfs["dark"]) != "unit-1-0123.dark.pdf" {
		t.Fatal(pdfs, err)
	}
	if _, err := (&appearanceSet{names: a.names, digest: "d2"}).readSet(final); err == nil {
		t.Fatal("reused a print of another appearance set")
	}
	if err := os.WriteFile(pdfs["dark"], []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.readSet(final); err == nil {
		t.Fatal("accepted a changed print")
	}
	res.Appearances["dark"].Refused = []string{"geometry differs"}
	if err := a.writeSet(staged, final, res); err == nil || !strings.Contains(err.Error(), "dark refused") {
		t.Fatal("accepted a refused print", err)
	}
}

func TestRenderDefaultsWithAppearances(t *testing.T) {
	r := RenderConfig{ViewerLib: "v", Browser: "b", Cache: "c", Port: 14571}
	if err := r.defaults(true); err != nil {
		t.Fatal(err)
	}
	if err := r.defaults(false); err == nil {
		t.Fatal("accepted no output without appearances")
	}
	r.Output = "o.pdf"
	if err := r.defaults(true); err == nil {
		t.Fatal("accepted render.output with appearances")
	}
}

func TestBBoxWordGeometry(t *testing.T) {
	folio := bboxWord{text: "7", xMin: 200, yMin: 560, xMax: 205, yMax: 570}
	if !folio.near(bboxWord{xMin: 200.3, yMin: 559.8, xMax: 205.2, yMax: 570.4}, 0.5) || folio.near(bboxWord{xMin: 201, yMin: 560, xMax: 206, yMax: 570}, 0.5) {
		t.Fatal("near")
	}
	if !folio.overlaps(bboxWord{xMin: 204, yMin: 565, xMax: 230, yMax: 575}) || folio.overlaps(bboxWord{xMin: 300, yMin: 560, xMax: 320, yMax: 570}) {
		t.Fatal("overlaps")
	}
}

func TestSentinelLeakFindsAPrintedSentinel(t *testing.T) {
	requireQPDF(t)
	dir := t.TempDir()
	pdf := func(name, ops string) string {
		p := filepath.Join(dir, name)
		writePDF(t, p, []string{
			"<< /Type /Catalog /Pages 2 0 R >>",
			"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 4 0 R >>",
			"<< /Length " + strconv.Itoa(len(ops)) + " >>\nstream\n" + ops + "\nendstream",
		}, 1)
		return p
	}
	sentinel := [][3]float64{{0.5, 0.25, 0.75}}
	if leak, err := sentinelLeak(pdf("clean.pdf", "0 0 0 rg 0 0 10 10 re f"), sentinel); err != nil || leak != "" {
		t.Fatal(leak, err)
	}
	if leak, err := sentinelLeak(pdf("leak.pdf", "0.5 0.25 0.75 rg 0 0 10 10 re f"), sentinel); err != nil || leak == "" {
		t.Fatal("missed a printed sentinel", err)
	}
}
