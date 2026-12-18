package appearance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
)

// fakeRenderer installs a test-only renderer whose chunk digest is listed.
func fakeRenderer(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	chunk := "// test build chunk\n"
	for name, text := range map[string]string{
		"@vivliostyle/cli/package.json":       `{"version": "` + version + `"}`,
		"@vivliostyle/core/package.json":      `{"version": "0.0.0-test"}`,
		"@vivliostyle/cli/dist/build-test.js": chunk,
		"@vivliostyle/cli/dist/cli.js":        "// cli\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256([]byte(chunk))
	saved := Supported
	Supported = append(append([]Renderer{}, saved...), Renderer{CLI: "0.0.0-test", Core: "0.0.0-test",
		Chunk: "build-test.js", SHA256: hex.EncodeToString(sum[:])})
	t.Cleanup(func() { Supported = saved })
	return dir
}

// project writes light and dark appearances and a configuration.
func project(t *testing.T, renderer string, mutate func(*Config)) *Config {
	t.Helper()
	root := t.TempDir()
	for _, theme := range []string{"light", "dark"} {
		d := appearanceDir(t, theme, nil)
		if err := os.CopyFS(filepath.Join(root, theme), os.DirFS(d.Dir)); err != nil {
			t.Fatal(err)
		}
	}
	c := Config{SchemaVersion: 1, Renderer: RendererSpec{Dir: renderer, Browser: "/bin/chrome"}, Port: 14571,
		Primary: "light", Appearances: []Spec{
			{Name: "light", Entry: "light/book.html", Output: "out/book-light.pdf"},
			{Name: "dark", Entry: "dark/book.html", Output: "out/book-dark.pdf"}}}
	if mutate != nil {
		mutate(&c)
	}
	b, _ := json.Marshal(c)
	name := filepath.Join(root, "appearances.json")
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := ReadConfig(name)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// fakeRunner plays the CLI and the hook: a layout run writes the primary
// PDF, every derived PDF (unless refused) and the hook report.
type fakeRunner struct {
	refuse    map[string]string
	failRun   bool
	layouts   int
	separates []string
}

func (f *fakeRunner) Run(_ context.Context, dir string, env, argv []string, _ io.Writer) error {
	output := argv[len(argv)-1]
	if f.failRun {
		return os.ErrInvalid
	}
	if err := os.WriteFile(output, []byte("%PDF-fake "+dir), 0o644); err != nil {
		return err
	}
	if argv[1] != "--import" {
		f.separates = append(f.separates, filepath.Base(dir))
		return nil
	}
	f.layouts++
	var specPath string
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "BIBLIOMATICS_APPEARANCES_SPEC="); ok {
			specPath = v
		}
	}
	var spec struct {
		Report  string `json:"report"`
		Derived []struct {
			Theme     string    `json:"theme"`
			Output    string    `json:"output"`
			Transform Transform `json:"transform"`
		} `json:"derived"`
	}
	b, err := os.ReadFile(specPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		return err
	}
	type rec struct {
		Theme   string   `json:"theme"`
		Printed bool     `json:"printed"`
		Written bool     `json:"written"`
		Refused []string `json:"refused,omitempty"`
		Lane    string   `json:"lane"`
	}
	report := map[string]any{"primary": map[string]any{"geometry": map[string]any{"pages": 3}}}
	var derived []rec
	for _, d := range spec.Derived {
		for _, v := range d.Transform.Images {
			if !strings.HasPrefix(v, "data:image/svg+xml;base64,") {
				return os.ErrInvalid
			}
		}
		if why, ok := f.refuse[d.Theme]; ok {
			derived = append(derived, rec{Theme: d.Theme, Refused: []string{why}, Lane: "primary"})
			continue
		}
		if err := os.WriteFile(d.Output, []byte("%PDF-derived "+d.Theme), 0o644); err != nil {
			return err
		}
		derived = append(derived, rec{Theme: d.Theme, Printed: true, Written: true, Lane: "primary"})
	}
	report["derived"] = derived
	out, _ := json.Marshal(report)
	return os.WriteFile(spec.Report, out, 0o600)
}

func passingGates(o *Options) {
	o.Compare = func(context.Context, string, string) (pdfverify.Comparison, error) {
		return pdfverify.Comparison{Passed: true}, nil
	}
	o.Preflight = func(context.Context, string, pdfverify.Manifest) (pdfverify.Report, error) {
		return pdfverify.Report{Passed: true}, nil
	}
}

func method(m *Manifest, name string) Result {
	for _, r := range m.Appearances {
		if r.Name == name {
			return r
		}
	}
	return Result{}
}

func TestRenderDerivesEveryAppearance(t *testing.T) {
	c := project(t, fakeRenderer(t, "0.0.0-test"), nil)
	f := &fakeRunner{}
	o := Options{Runner: f}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Passed || f.layouts != 1 || len(f.separates) != 0 {
		t.Fatalf("%+v %+v", m, f)
	}
	if method(m, "light").Method != "primary" || method(m, "dark").Method != "derived" {
		t.Fatalf("%+v", m.Appearances)
	}
	if g := method(m, "dark").Gates["edition"]; g.Status != "passed" {
		t.Fatal(g)
	}
	for _, r := range m.Appearances {
		if _, err := os.Stat(r.Output); err != nil || r.SHA256 == "" {
			t.Fatalf("%s not published: %v", r.Name, err)
		}
		if _, err := os.Stat(partialPath(r.Output)); err == nil {
			t.Fatal("partial output left behind")
		}
	}
	if m.Assets["hook.mjs"] == "" || m.Renderer == nil {
		t.Fatal("identity missing")
	}
}

func TestRenderFallsBackForRefusals(t *testing.T) {
	c := project(t, fakeRenderer(t, "0.0.0-test"), nil)
	f := &fakeRunner{refuse: map[string]string{"dark": "geometry changed"}}
	o := Options{Runner: f}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	dark := method(m, "dark")
	if !m.Passed || dark.Method != "separate" || dark.Refused != "geometry changed" || len(f.separates) != 1 {
		t.Fatalf("%+v %+v", m, f)
	}
	// Without fallback the refusal fails the build and produces nothing for dark.
	c = project(t, fakeRenderer(t, "0.0.0-test"), nil)
	o.Runner = &fakeRunner{refuse: map[string]string{"dark": "geometry changed"}}
	o.NoFallback = true
	m, err = Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	if m.Passed || method(m, "dark").Method != "none" {
		t.Fatalf("%+v", m)
	}
	if _, err := os.Stat(method(m, "dark").Output); err == nil {
		t.Fatal("refused appearance was published")
	}
}

func TestRenderUnknownRenderer(t *testing.T) {
	c := project(t, fakeRenderer(t, "11.3.3"), nil)
	f := &fakeRunner{}
	o := Options{Runner: f}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Passed || f.layouts != 0 || len(f.separates) != 2 || !strings.Contains(m.RendererRefused, "11.3.3") {
		t.Fatalf("%+v %+v", m, f)
	}
	o.NoFallback = true
	o.Runner = &fakeRunner{}
	m, err = Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	if m.Passed || len(o.Runner.(*fakeRunner).separates) != 0 {
		t.Fatalf("%+v", m)
	}
}

func TestRenderLayoutFailureAndGates(t *testing.T) {
	c := project(t, fakeRenderer(t, "0.0.0-test"), nil)
	o := Options{Runner: &fakeRunner{failRun: true}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	if m.Passed || m.Layout == nil || m.Layout.Error == "" {
		t.Fatalf("%+v", m)
	}
	// A failed edition comparison fails the render but keeps the outputs.
	c = project(t, fakeRenderer(t, "0.0.0-test"), nil)
	o = Options{Runner: &fakeRunner{}}
	passingGates(&o)
	o.Compare = func(context.Context, string, string) (pdfverify.Comparison, error) {
		return pdfverify.Comparison{Findings: []pdfverify.Finding{{Rule: "page-text"}}}, nil
	}
	m, err = Render(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	if m.Passed || method(m, "dark").Gates["edition"].Status != "failed" {
		t.Fatalf("%+v", m)
	}
	if _, err := os.Stat(method(m, "dark").Output); err != nil {
		t.Fatal("output not kept after a failed gate")
	}
}

func TestDraftMode(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	c := project(t, r, func(c *Config) {
		c.Mode = ModeDraftUntagged
		c.Appearances[0].Output = "out/book-light-draft.pdf"
		c.Appearances[1].Output = "out/book-dark-draft.pdf"
	})
	if _, err := Render(context.Background(), c, Options{Release: true, Runner: &fakeRunner{}}); err == nil {
		t.Fatal("release profile accepted draft output")
	}
	o := Options{Runner: &fakeRunner{}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed || !method(m, "dark").Draft {
		t.Fatalf("%+v %v", m, err)
	}
}

func TestConfigValidation(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	for name, mutate := range map[string]func(*Config){
		"draft suffix": func(c *Config) { c.Mode = ModeDraftUntagged },
		"primary":      func(c *Config) { c.Primary = "sepia" },
		"lanes":        func(c *Config) { c.Lanes = 9 },
		"names":        func(c *Config) { c.Appearances[1].Name = "Dark" },
		"duplicate":    func(c *Config) { c.Appearances[1].Output = c.Appearances[0].Output },
		"cli args":     func(c *Config) { c.CLIArgs = []string{"-o", "x.pdf"} },
		"port":         func(c *Config) { c.Port = 80 },
	} {
		root := t.TempDir()
		c := Config{SchemaVersion: 1, Renderer: RendererSpec{Dir: r, Browser: "/bin/chrome"}, Port: 14571,
			Primary: "light", Appearances: []Spec{
				{Name: "light", Entry: "light/book.html", Output: "out/book-light.pdf"},
				{Name: "dark", Entry: "dark/book.html", Output: "out/book-dark.pdf"}}}
		mutate(&c)
		b, _ := json.Marshal(c)
		file := filepath.Join(root, "c.json")
		if err := os.WriteFile(file, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(file); err == nil {
			t.Errorf("%s: invalid config accepted", name)
		}
	}
	file := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(file, []byte(`{"schema_version": 1, "unknown": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(file); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestCommandResolution(t *testing.T) {
	c := &Config{base: "/configs"}
	if got := c.Command("sh"); !filepath.IsAbs(got) {
		t.Fatalf("bare name not looked up on PATH: %s", got)
	}
	if got := c.Command("tools/node"); got != filepath.Join("/configs", "tools", "node") {
		t.Fatal(got)
	}
	if got := c.Command("/usr/bin/node"); got != "/usr/bin/node" {
		t.Fatal(got)
	}
}

func TestSupportedRendererTable(t *testing.T) {
	if len(Supported) != 1 || Supported[0].CLI != "11.6.1" || Supported[0].Chunk != "build-DWlNHY1h.js" {
		t.Fatalf("%+v", Supported)
	}
	dir := extractTestAssets(t)
	for _, name := range []string{"hook.mjs", "loader.mjs"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s: %v %v", name, info, err)
		}
	}
	loader, _ := os.ReadFile(filepath.Join(dir, "loader.mjs"))
	for _, anchor := range []string{"pdf: await page.pdf({", "await postProcessPDF({", "await page.waitForNetworkIdle({ signal });"} {
		if !strings.Contains(string(loader), anchor) {
			t.Fatalf("loader lost anchor %q", anchor)
		}
	}
}

func extractTestAssets(t *testing.T) string {
	t.Helper()
	dir, err := extractAssets()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestVerifyManifest(t *testing.T) {
	c := project(t, fakeRenderer(t, "0.0.0-test"), nil)
	o := Options{Runner: &fakeRunner{}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed {
		t.Fatalf("%+v %v", m, err)
	}
	dir := t.TempDir()
	write := func(m *Manifest) string {
		b, _ := json.Marshal(m)
		name := filepath.Join(dir, "manifest.json")
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return name
	}
	check := func(m *Manifest, release bool, want string) {
		t.Helper()
		r, err := Verify(c, write(m), release)
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if !r.Passed {
				t.Fatalf("verification failed: %v", r.Findings)
			}
			return
		}
		if r.Passed || !strings.Contains(strings.Join(r.Findings, "\n"), want) {
			t.Fatalf("want a finding containing %q, got %v", want, r.Findings)
		}
	}
	check(m, false, "")
	check(m, true, "")
	clone := func() *Manifest {
		var copy Manifest
		b, _ := json.Marshal(m)
		_ = json.Unmarshal(b, &copy)
		return &copy
	}
	x := clone()
	x.Appearances[1].Gates["edition"] = Gate{Status: "failed", Detail: "page-text"}
	check(x, false, "edition gate failed")
	x = clone()
	delete(x.Appearances[1].Gates, "edition")
	check(x, false, "without a passed edition comparison")
	x = clone()
	x.Passed = false
	check(x, false, "did not pass")
	x = clone()
	x.Appearances = x.Appearances[:1]
	check(x, false, "not in the manifest")
	x = clone()
	x.Assets["hook.mjs"] = strings.Repeat("0", 64)
	check(x, false, "another hook.mjs")
	x = clone()
	x.ConfigSHA256 = strings.Repeat("1", 64)
	check(x, false, "another configuration")
	x = clone()
	x.Renderer.SHA256 = strings.Repeat("2", 64)
	check(x, false, "another renderer")
	x = clone()
	x.Appearances[0].Method = "none"
	check(x, false, "no output was produced")
	// A changed or missing output fails.
	if err := os.WriteFile(m.Appearances[1].Output, []byte("%PDF-changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	check(m, false, "changed since the render")
	if err := os.Remove(m.Appearances[1].Output); err != nil {
		t.Fatal(err)
	}
	check(m, false, "no such file")
	// A manifest that is not a manifest fails closed.
	name := filepath.Join(dir, "other.json")
	if err := os.WriteFile(name, []byte(`{"schema_version": 1, "surprise": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Verify(c, name, false)
	if err != nil || r.Passed {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestVerifyDraftManifest(t *testing.T) {
	c := project(t, fakeRenderer(t, "0.0.0-test"), func(c *Config) {
		c.Mode = ModeDraftUntagged
		c.Appearances[0].Output = "out/book-light-draft.pdf"
		c.Appearances[1].Output = "out/book-dark-draft.pdf"
	})
	o := Options{Runner: &fakeRunner{}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed {
		t.Fatalf("%+v %v", m, err)
	}
	name := filepath.Join(t.TempDir(), "manifest.json")
	b, _ := json.Marshal(m)
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if r, err := Verify(c, name, false); err != nil || !r.Passed {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := Verify(c, name, true); err != nil || r.Passed {
		t.Fatalf("release accepted a draft manifest: %+v %v", r, err)
	}
}

// fakeViewer adds viewer files to a fake renderer installation and lists
// them as supported for the test.
func fakeViewer(t *testing.T, nodeModules string, supported bool) {
	t.Helper()
	files := map[string]string{
		"@vivliostyle/viewer/package.json":                 `{"version": "0.0.0-view"}`,
		"@vivliostyle/viewer/lib/index.html":               "<html></html>",
		"@vivliostyle/viewer/lib/js/vivliostyle-viewer.js": "// viewer\n",
	}
	for name, text := range files {
		p := filepath.Join(nodeModules, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !supported {
		return
	}
	digest := func(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
	saved := driver.SupportedViewers
	driver.SupportedViewers = append(append([]driver.Viewer{}, saved...), driver.Viewer{Viewer: "0.0.0-view",
		Core: "0.0.0-test", IndexSHA256: digest("<html></html>"), BundleSHA256: digest("// viewer\n"),
		Browser: "Test/1", Reference: "0.0.0-test"})
	t.Cleanup(func() { driver.SupportedViewers = saved })
}

type fakeSession struct {
	rendered []string
	sets     []*driver.Set
	overlays []map[string][]byte
	refuse   map[string]string
	leak     map[string]bool // print the first sentinel color in these appearances
}

// minimalPDF is a one-page classic cross-reference PDF painting content.
func minimalPDF(content string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	bodies := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)}
	var offsets []int
	for i, body := range bodies {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(bodies)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(bodies)+1, xref)
	return b.Bytes()
}

// sentinelPaint is a content stream painting a sentinel "rgb(r, g, b)".
func sentinelPaint(sentinel string) string {
	var r, g, b int
	fmt.Sscanf(sentinel, "rgb(%d, %d, %d)", &r, &g, &b)
	return fmt.Sprintf("%.6f %.6f %.6f rg 0 0 5 5 re f", float64(r)/255, float64(g)/255, float64(b)/255)
}

func (f *fakeSession) Render(_ context.Context, entry string) ([]byte, error) {
	f.rendered = append(f.rendered, entry)
	return []byte("%PDF-driver " + entry), nil
}
func (f *fakeSession) RenderSet(_ context.Context, entry string, overlay map[string][]byte, set *driver.Set) (*driver.Result, error) {
	f.sets = append(f.sets, set)
	f.overlays = append(f.overlays, overlay)
	r := &driver.Result{Appearances: map[string]*driver.Derived{}, Geometry: &driver.Fingerprint{Pages: 1}}
	for _, a := range set.Appearances {
		d := &driver.Derived{Checks: &driver.Checks{}}
		if why, ok := f.refuse[a.Name]; ok {
			d.Refused = []string{why}
		} else if f.leak[a.Name] {
			var sentinel string
			for _, rep := range a.Replace {
				if strings.HasPrefix(rep[0], "rgb(") {
					sentinel = rep[0]
				}
			}
			d.PDF = minimalPDF(sentinelPaint(sentinel))
		} else {
			d.PDF = minimalPDF("0 0 1 rg 0 0 5 5 re f % " + a.Name)
		}
		r.Appearances[a.Name] = d
	}
	return r, nil
}

func (f *fakeSession) Close() {}

func TestDriverRendersEveryAppearanceSeparately(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	fakeViewer(t, r, true)
	c := project(t, r, func(c *Config) { c.Renderer.Driver = EngineDriver })
	runner, session := &fakeRunner{}, &fakeSession{}
	o := Options{Runner: runner, NewDriver: func(context.Context, *Config, driver.Installation) (DriverSession, error) {
		return session, nil
	}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed || m.Engine != EngineDriver || m.Driver == nil {
		t.Fatalf("%+v %v", m, err)
	}
	if runner.layouts != 0 || len(runner.separates) != 0 || len(session.rendered) != 2 {
		t.Fatalf("the CLI ran or the driver did not: %+v %+v", runner, session)
	}
	for _, a := range m.Appearances {
		if a.Method != "separate" || a.SHA256 == "" {
			t.Fatalf("%+v", a)
		}
	}
	name := filepath.Join(t.TempDir(), "manifest.json")
	b, _ := json.Marshal(m)
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if v, err := Verify(c, name, true); err != nil || !v.Passed {
		t.Fatalf("%+v %v", v, err)
	}
	c.Renderer.Driver = EngineCLI
	if v, err := Verify(c, name, false); err != nil || v.Passed {
		t.Fatalf("a driver manifest verified for a CLI configuration: %+v %v", v, err)
	}
}

func TestDriverRefusalFallsBackToTheCLI(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	fakeViewer(t, r, false) // Unknown viewer.
	c := project(t, r, func(c *Config) { c.Renderer.Driver = EngineDriver })
	runner := &fakeRunner{}
	o := Options{Runner: runner, NewDriver: func(context.Context, *Config, driver.Installation) (DriverSession, error) {
		t.Fatal("the driver started for an unsupported viewer")
		return nil, nil
	}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed || m.Engine != EngineCLI || !strings.Contains(m.DriverRefused, "not supported") || runner.layouts != 1 {
		t.Fatalf("%+v %v", m, err)
	}
	o.NoFallback = true
	o.Runner = &fakeRunner{}
	c = project(t, r, func(c *Config) { c.Renderer.Driver = EngineDriver })
	m, err = Render(context.Background(), c, o)
	if err != nil || m.Passed {
		t.Fatalf("no-fallback accepted a refused driver: %+v %v", m, err)
	}
	// Draft output and CLI arguments are refused by the driver for now.
	c = project(t, r, func(c *Config) { c.Renderer.Driver = EngineDriver; c.CLIArgs = []string{"--size", "A5"} })
	m, _ = Render(context.Background(), c, Options{Runner: &fakeRunner{}, Compare: o.Compare, Preflight: o.Preflight})
	if !strings.Contains(m.DriverRefused, "cli_args") {
		t.Fatalf("%+v", m)
	}
}

func rolesProject(t *testing.T, r string, themes []string, mutate func(*Config)) *Config {
	t.Helper()
	root := t.TempDir()
	c := Config{SchemaVersion: 1, Renderer: RendererSpec{Dir: r, Browser: "/bin/chrome", Driver: EngineDriver}, Port: 14571,
		Primary: themes[0], Derive: DeriveRoles}
	for _, th := range themes {
		d := roleDir(t, th, nil)
		if err := os.CopyFS(filepath.Join(root, th), os.DirFS(d.Dir)); err != nil {
			t.Fatal(err)
		}
		c.Appearances = append(c.Appearances, Spec{Name: th, Entry: th + "/book.html", Output: "out/" + th + ".pdf"})
	}
	if mutate != nil {
		mutate(&c)
	}
	if err := os.MkdirAll(filepath.Join(root, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(c)
	name := filepath.Join(root, "c.json")
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := ReadConfig(name)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestDeriveRoles(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	fakeViewer(t, r, true)
	themes := []string{"roles-light", "roles-dark", "roles-collide"}
	c := rolesProject(t, r, themes, nil)
	session := &fakeSession{refuse: map[string]string{"roles-collide": "geometry changed"}}
	o := Options{Runner: &fakeRunner{}, NewDriver: func(context.Context, *Config, driver.Installation) (DriverSession, error) {
		return session, nil
	}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed || m.Derive != DeriveRoles || m.Roles == nil {
		t.Fatalf("%+v %v", m, err)
	}
	if len(session.sets) != 1 || len(session.sets[0].Appearances) != 3 || session.sets[0].Appearances[0].Name != "roles-light" {
		t.Fatalf("%+v", session.sets)
	}
	if !strings.Contains(string(session.overlays[0]["theme.css"]), m.Roles.Roles[0].Sentinel) {
		t.Fatal("the sentinel stylesheet was not served")
	}
	got := map[string]string{}
	for _, a := range m.Appearances {
		got[a.Name] = a.Method
	}
	// The refused appearance is rendered separately by the driver.
	if got["roles-light"] != "primary" || got["roles-dark"] != "derived" || got["roles-collide"] != "separate" ||
		len(session.rendered) != 1 {
		t.Fatalf("%v %v", got, session.rendered)
	}
	if g := method(m, "roles-dark").Gates["edition"]; g.Status != "passed" {
		t.Fatal(g)
	}
	if g := method(m, "roles-dark").Gates[sentinelGate]; g.Status != "passed" {
		t.Fatal(g)
	}
	// Without fallback the refusal fails and nothing is rendered separately.
	c = rolesProject(t, r, themes, nil)
	session = &fakeSession{refuse: map[string]string{"roles-collide": "geometry changed"}}
	o.NoFallback = true
	m, err = Render(context.Background(), c, o)
	if err != nil || m.Passed || len(session.rendered) != 0 {
		t.Fatalf("%+v %v", m, err)
	}
}

// A sentinel color printed into a derived PDF (one the in-page residue
// check missed) refuses that appearance, and verify finds it in an output.
func TestPrintedSentinelFailsClosed(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	fakeViewer(t, r, true)
	themes := []string{"roles-light", "roles-dark"}
	c := rolesProject(t, r, themes, nil)
	session := &fakeSession{leak: map[string]bool{"roles-dark": true}}
	o := Options{Runner: &fakeRunner{}, NewDriver: func(context.Context, *Config, driver.Installation) (DriverSession, error) {
		return session, nil
	}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed || method(m, "roles-dark").Method != "separate" ||
		!strings.Contains(method(m, "roles-dark").Refused, "sentinel colors printed") {
		t.Fatalf("%+v %v", m, err)
	}
	o.NoFallback = true
	session.leak = map[string]bool{"roles-dark": true}
	if m, err = Render(context.Background(), rolesProject(t, r, themes, nil), o); err != nil || m.Passed {
		t.Fatalf("a printed sentinel passed without fallback: %+v %v", m, err)
	}
	// Verify: a clean render passes; the same manifest with a leaking output
	// (digest updated, so only the scan can tell) fails.
	o.NoFallback = false
	c = rolesProject(t, r, themes, nil)
	session = &fakeSession{}
	if m, err = Render(context.Background(), c, o); err != nil || !m.Passed || method(m, "roles-dark").Method != "derived" {
		t.Fatalf("%+v %v", m, err)
	}
	write := func() string {
		name := filepath.Join(t.TempDir(), "manifest.json")
		b, _ := json.Marshal(m)
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return name
	}
	if v, err := Verify(c, write(), true); err != nil || !v.Passed {
		t.Fatalf("%+v %v", v, err)
	}
	var sentinel string
	for _, role := range m.Roles.Roles {
		if role.Kind == RoleColor {
			sentinel = role.Sentinel
		}
	}
	for i, a := range m.Appearances {
		if a.Name == "roles-dark" {
			if err := os.WriteFile(a.Output, minimalPDF(sentinelPaint(sentinel)), 0o644); err != nil {
				t.Fatal(err)
			}
			m.Appearances[i].SHA256, m.Appearances[i].Bytes, _ = digestFile(a.Output)
		}
	}
	v, err := Verify(c, write(), true)
	if err != nil || v.Passed || !strings.Contains(strings.Join(v.Findings, "\n"), "sentinel colors printed") {
		t.Fatalf("a printed sentinel verified: %+v %v", v, err)
	}
}

func TestDeriveRolesRefusalFallsBack(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	fakeViewer(t, r, true)
	// The fixture's light and dark themes differ in structure (dark adds @page paint).
	c := project(t, r, func(c *Config) { c.Renderer.Driver = EngineDriver; c.Derive = DeriveRoles })
	session := &fakeSession{}
	o := Options{Runner: &fakeRunner{}, NewDriver: func(context.Context, *Config, driver.Installation) (DriverSession, error) {
		return session, nil
	}}
	passingGates(&o)
	m, err := Render(context.Background(), c, o)
	if err != nil || !m.Passed || m.RolesRefused == "" || len(session.sets) != 0 || len(session.rendered) != 2 {
		t.Fatalf("%+v %v", m, err)
	}
	if _, err := ReadConfig(writeConfig(t, Config{SchemaVersion: 1, Renderer: RendererSpec{Dir: r, Browser: "/bin/chrome"},
		Port: 14571, Primary: "a", Derive: DeriveRoles, Appearances: []Spec{
			{Name: "a", Entry: "a.html", Output: "a.pdf"}, {Name: "b", Entry: "b.html", Output: "b.pdf"}}})); err == nil {
		t.Fatal("derive roles accepted without the driver")
	}
}

func writeConfig(t *testing.T, c Config) string {
	t.Helper()
	b, _ := json.Marshal(c)
	name := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestResidueModeAndCompareWorkers(t *testing.T) {
	r := fakeRenderer(t, "0.0.0-test")
	fakeViewer(t, r, true)
	themes := []string{"roles-light", "roles-dark", "roles-collide"}
	for _, mode := range []string{"", ResidueFull} {
		c := rolesProject(t, r, themes, func(c *Config) { c.Residue = mode })
		session := &fakeSession{}
		var mu sync.Mutex
		inFlight, most, calls := 0, 0, 0
		o := Options{Runner: &fakeRunner{}, CompareWorkers: 2, Pressure: normalPressure(),
			NewDriver: func(context.Context, *Config, driver.Installation) (DriverSession, error) { return session, nil },
			Compare: func(context.Context, string, string) (pdfverify.Comparison, error) {
				mu.Lock()
				inFlight++
				calls++
				most = max(most, inFlight)
				mu.Unlock()
				time.Sleep(20 * time.Millisecond)
				mu.Lock()
				inFlight--
				mu.Unlock()
				return pdfverify.Comparison{Passed: true}, nil
			},
			Preflight: func(context.Context, string, pdfverify.Manifest) (pdfverify.Report, error) {
				return pdfverify.Report{Passed: true}, nil
			}}
		m, err := Render(context.Background(), c, o)
		if err != nil || !m.Passed {
			t.Fatalf("%+v %v", m, err)
		}
		if got := session.sets[0].FullResidue; got != (mode == ResidueFull) {
			t.Fatalf("residue %q: FullResidue %v", mode, got)
		}
		if calls != 2 || most != 2 {
			t.Fatalf("comparisons: %d calls, %d at once", calls, most)
		}
		for _, name := range themes[1:] {
			if method(m, name).Gates["edition"].Status != "passed" {
				t.Fatalf("%s: %+v", name, method(m, name).Gates)
			}
		}
	}
	// residue is only for derive roles, and only narrow or full.
	for _, bad := range []Config{
		{SchemaVersion: 1, Renderer: RendererSpec{Dir: r, Browser: "/bin/chrome", Driver: EngineDriver}, Port: 14571, Primary: "a",
			Derive: DeriveRoles, Residue: "some", Appearances: []Spec{{Name: "a", Entry: "a.html", Output: "a.pdf"}, {Name: "b", Entry: "b.html", Output: "b.pdf"}}},
		{SchemaVersion: 1, Renderer: RendererSpec{Dir: r, Browser: "/bin/chrome"}, Port: 14571, Primary: "a",
			Residue: ResidueFull, Appearances: []Spec{{Name: "a", Entry: "a.html", Output: "a.pdf"}, {Name: "b", Entry: "b.html", Output: "b.pdf"}}},
	} {
		if _, err := ReadConfig(writeConfig(t, bad)); err == nil || !strings.Contains(err.Error(), "residue") {
			t.Fatalf("accepted residue %q: %v", bad.Residue, err)
		}
	}
}
