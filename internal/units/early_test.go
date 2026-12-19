package units

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// earlyFixture is a synthetic book checkout with a units configuration, a
// stand-in viewer and browser (only digested), and a fabricated previous
// passing build of it: no unit is rendered.
type earlyFixture struct {
	t                 *testing.T
	dir, configPath   string
	outputs           []string // primary first
	unitPDF, sheetPDF string
	priorManifest     *Manifest
	appearances       bool
}

const earlyPage = `<!DOCTYPE html><html><head><link rel="stylesheet" href="style.css"></head>
<body><section class="part"><h1 id="p1">Part one</h1><p>Text.</p><img src="%s" alt="figure"></section></body></html>
`

func earlySVG(fill string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 10 10"><rect width="10" height="10" fill="` + fill + `"/></svg>`
}

func newEarlyFixture(t *testing.T, appearances bool) *earlyFixture {
	t.Helper()
	requireQPDF(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &earlyFixture{t: t, dir: dir, appearances: appearances}
	f.write("viewer/js/vivliostyle-viewer.js", "viewer")
	f.write("browser", "browser")
	// The viewer and browser are used as given (not resolved against the
	// configuration's directory).
	render := `"viewer_lib": "` + f.path("viewer") + `", "browser": "` + f.path("browser") + `", "cache": "cache", "port": 14571`
	if appearances {
		f.write("light/book.html", strings.Replace(earlyPage, "%s", "fig-light.svg", 1))
		f.write("light/style.css", "@page { size: A5; }\nhtml { color: #111111; background: #ffffff; }\n")
		f.write("light/fig-light.svg", earlySVG("#222222"))
		f.write("dark/book.html", strings.Replace(earlyPage, "%s", "fig-dark.svg", 1))
		f.write("dark/style.css", "@page { size: A5; }\nhtml { color: #eeeeee; background: #101010; }\n")
		f.write("dark/fig-dark.svg", earlySVG("#dddddd"))
		f.write("units.json", `{"schema_version": 1, "entry": "light/book.html", "split": {"by": "part"},
			"render": {`+render+`}, "appearances": {"derive": "roles", "primary": "light", "appearances": [
			{"name": "light", "entry": "light/book.html", "output": "light.pdf"},
			{"name": "dark", "entry": "dark/book.html", "output": "dark.pdf"}]}}`)
		f.outputs = []string{f.path("light.pdf"), f.path("dark.pdf")}
	} else {
		f.write("book.html", strings.Replace(earlyPage, "%s", "fig.svg", 1))
		f.write("style.css", "@page { size: A5; }\nhtml { color: #111111; }\n")
		f.write("fig.svg", earlySVG("#222222"))
		f.write("units.json", `{"schema_version": 1, "entry": "book.html", "split": {"by": "part"},
			"render": {"output": "units.pdf", `+render+`}}`)
		f.outputs = []string{f.path("units.pdf")}
	}
	f.configPath = f.path("units.json")
	for i, o := range f.outputs {
		f.write(filepath.Base(o), "assembled output "+string(rune('a'+i)))
	}
	f.unitPDF, f.sheetPDF = f.path("cache/unit-0.pdf"), f.path("cache/folios.pdf")
	f.write("cache/unit-0.pdf", "unit render")
	f.write("cache/folios.pdf", "folio sheet")
	// The previous passing build of exactly these inputs.
	c, rc := f.config()
	src, err := loadEditionSource(c)
	if err != nil {
		t.Fatal(err)
	}
	k, err := readKeyInputs(c, rc, src)
	if err != nil {
		t.Fatal(err)
	}
	ek, err := computeEditionKey(c, rc, src, k)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manifest{SchemaVersion: 1, Passed: true, ConfigSHA256: c.digest, Output: rc.Output,
		Toolchain: map[string]string{"viewer_sha256": k.viewerSHA}, Gates: map[string]string{"contract": "passed"},
		Units:      []UnitRecord{{Name: "u0", Status: "rendered", PDF: f.unitPDF, PDFSHA256: sha(t, f.unitPDF), Reasons: []string{"content"}, Seconds: 4}},
		FolioSheet: &UnitRecord{Name: "folios", Status: "rendered", PDF: f.sheetPDF, PDFSHA256: sha(t, f.sheetPDF)},
		Seconds:    map[string]float64{"total": 9}}
	if appearances {
		for i, name := range []string{"light", "dark"} {
			m.Appearances = append(m.Appearances, AppearanceRecord{Name: name, Output: f.outputs[i], OutputSHA256: sha(t, f.outputs[i])})
		}
	}
	f.priorManifest = m
	state := &buildState{SchemaVersion: 1, Identity: k.identity, Inputs: ek.inputs, Units: map[string]unitDigests{},
		Edition: ek.key, Output: sha(t, f.outputs[0]), Manifest: m}
	if err := writeState(f.path("cache"), state); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *earlyFixture) path(rel string) string { return filepath.Join(f.dir, filepath.FromSlash(rel)) }

func (f *earlyFixture) write(rel, text string) {
	f.t.Helper()
	p := f.path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *earlyFixture) config() (*Config, *RenderConfig) {
	f.t.Helper()
	c, err := ReadConfig(f.configPath)
	if err != nil {
		f.t.Fatal(err)
	}
	rc := *c.Render
	if err := rc.defaults(c.Appearances != nil); err != nil {
		f.t.Fatal(err)
	}
	return c, &rc
}

func sha(t *testing.T, p string) string {
	t.Helper()
	s, err := fileSHA(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *earlyFixture) early() *Manifest {
	c, rc := f.config()
	m, _ := earlyReuse(c, rc)
	return m
}

func TestEarlyReuseOfAnUnchangedEdition(t *testing.T) {
	for _, appearances := range []bool{false, true} {
		f := newEarlyFixture(t, appearances)
		if f.early() == nil {
			t.Fatalf("appearances %v: an unchanged edition did not take the early path", appearances)
		}
		// Render takes the early path (no browser runs: the stand-in is not
		// executable) and writes the reused manifest.
		c, _ := f.config()
		out := filepath.Join(f.dir, "manifest.json")
		m, err := Render(context.Background(), c, out, io.Discard)
		if err != nil {
			t.Fatalf("appearances %v: %v", appearances, err)
		}
		if _, ok := m.Seconds["reuse_early"]; !ok || !m.Reused {
			t.Fatalf("appearances %v: not reused early: %+v", appearances, m.Seconds)
		}
		var written Manifest
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &written); err != nil {
			t.Fatal(err)
		}
		// The same manifest as the reuse decided after the contract check
		// and the split, but for the timings.
		state := readState(f.path("cache"))
		late := reuse(state, state.Edition, f.outputs[0])
		if late == nil {
			t.Fatal("the late decision does not reuse")
		}
		written.Seconds, late.Seconds = nil, nil
		if !reflect.DeepEqual(&written, late) {
			t.Fatalf("appearances %v: early manifest differs from the late one:\n%+v\n%+v", appearances, written, *late)
		}
	}
}

func TestEarlyReuseFallsThroughOnAnyChange(t *testing.T) {
	type change struct {
		name string
		do   func(f *earlyFixture)
	}
	edit := func(rel, text string) func(f *earlyFixture) {
		return func(f *earlyFixture) { f.write(rel, text) }
	}
	remove := func(rel string) func(f *earlyFixture) {
		return func(f *earlyFixture) {
			if err := os.Remove(f.path(rel)); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	configEdit := func(old, new string) func(f *earlyFixture) {
		return func(f *earlyFixture) {
			b, err := os.ReadFile(f.configPath)
			if err != nil {
				f.t.Fatal(err)
			}
			if !strings.Contains(string(b), old) {
				f.t.Fatalf("config has no %q", old)
			}
			f.write("units.json", strings.Replace(string(b), old, new, 1))
		}
	}
	plain := []change{
		{"entry HTML", edit("book.html", strings.Replace(earlyPage, "Text.", "Text changed.", 1)+"")},
		{"style sheet", edit("style.css", "@page { size: A5; }\nhtml { color: #121212; }\n")},
		{"HTML source asset", edit("fig.svg", earlySVG("#232323"))},
		{"missing asset", remove("fig.svg")},
		{"config", configEdit(`"port": 14571`, `"port": 14573`)},
		{"output path", configEdit(`"output": "units.pdf"`, `"output": "other.pdf"`)},
		{"viewer", edit("viewer/js/vivliostyle-viewer.js", "viewer 2")},
		{"browser", edit("browser", "browser 2")},
		{"damaged output", edit("units.pdf", "damaged")},
		{"missing output", remove("units.pdf")},
		{"damaged unit render", edit("cache/unit-0.pdf", "damaged")},
		{"missing unit render", remove("cache/unit-0.pdf")},
		{"damaged folio sheet", edit("cache/folios.pdf", "damaged")},
		{"damaged state", edit("cache/"+stateFile, "{")},
		{"missing state", remove("cache/" + stateFile)},
	}
	themed := []change{
		{"primary entry", edit("light/book.html", strings.Replace(strings.Replace(earlyPage, "%s", "fig-light.svg", 1), "Text.", "Text changed.", 1))},
		{"derived entry", edit("dark/book.html", strings.Replace(strings.Replace(earlyPage, "%s", "fig-dark.svg", 1), "Text.", "Text changed.", 1))},
		{"primary sheet", edit("light/style.css", "@page { size: A5; }\nhtml { color: #121212; background: #ffffff; }\n")},
		{"derived sheet", edit("dark/style.css", "@page { size: A5; }\nhtml { color: #ededed; background: #101010; }\n")},
		{"primary theme image", edit("light/fig-light.svg", earlySVG("#232323"))},
		{"derived theme image", edit("dark/fig-dark.svg", earlySVG("#dcdcdc"))},
		{"derived output path", configEdit(`"output": "dark.pdf"`, `"output": "dark2.pdf"`)},
		{"damaged primary output", edit("light.pdf", "damaged")},
		{"damaged derived output", edit("dark.pdf", "damaged")},
		{"damaged unit render", edit("cache/unit-0.pdf", "damaged")},
	}
	for _, set := range []struct {
		appearances bool
		changes     []change
	}{{false, plain}, {true, themed}} {
		for _, ch := range set.changes {
			f := newEarlyFixture(t, set.appearances)
			ch.do(f)
			if m := f.early(); m != nil {
				t.Errorf("appearances %v, %s: took the early path", set.appearances, ch.name)
			}
		}
	}
}
