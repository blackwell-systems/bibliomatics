package appearance

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
)

// Runner runs one renderer command. The default runs it as a child process.
type Runner interface {
	Run(ctx context.Context, dir string, env, argv []string, log io.Writer) error
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, dir string, env, argv []string, log io.Writer) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, log, log
	return cmd.Run()
}

// Options control one render. Zero values select the defaults.
type Options struct {
	// NoFallback turns every refusal into a failure instead of a separate render.
	NoFallback bool
	// Release refuses draft modes.
	Release bool
	Runner  Runner
	Log     io.Writer
	// Compare and Preflight default to the native pdf-compare and pdf-verify.
	Compare   func(ctx context.Context, reference, candidate string) (pdfverify.Comparison, error)
	Preflight func(ctx context.Context, file string, m pdfverify.Manifest) (pdfverify.Report, error)
	// NewDriver starts the renderer driver's browser (renderer.driver).
	NewDriver func(ctx context.Context, c *Config, inst driver.Installation) (DriverSession, error)
	// CompareWorkers runs up to this many edition comparisons of derived
	// outputs at once (text extraction processes, not browsers); 0 or 1
	// compares one at a time.
	CompareWorkers int
}

// editionComparer is the native edition comparison, reading each
// reference's text once however many candidates are compared with it.
func editionComparer() func(ctx context.Context, reference, candidate string) (pdfverify.Comparison, error) {
	var mu sync.Mutex
	refs := map[string]pdfverify.PDFEvidence{}
	return func(ctx context.Context, reference, candidate string) (pdfverify.Comparison, error) {
		mu.Lock()
		ref, ok := refs[reference]
		if !ok {
			var err error
			if ref, err = pdfverify.Snapshot(ctx, reference); err != nil {
				mu.Unlock()
				return pdfverify.Comparison{}, err
			}
			refs[reference] = ref
		}
		mu.Unlock()
		return pdfverify.CompareWithSnapshot(ctx, reference, ref, candidate, "edition")
	}
}

// Gate is the outcome of one verification gate: passed, failed or not-run.
type Gate struct {
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Result describes one appearance's output.
type Result struct {
	Name   string `json:"name"`
	Output string `json:"output"`
	SHA256 string `json:"sha256,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
	// Method is primary (laid out), derived (printed from the primary
	// layout), separate (rendered on its own) or none (not produced).
	Method  string          `json:"method"`
	Refused string          `json:"refused,omitempty"`
	Draft   bool            `json:"draft,omitempty"`
	Gates   map[string]Gate `json:"gates"`
	Lane    string          `json:"lane,omitempty"`
}

// Manifest is the evidence record of one render.
type Manifest struct {
	SchemaVersion   int           `json:"schema_version"`
	ConfigSHA256    string        `json:"config_sha256"`
	Mode            string        `json:"mode"`
	Lanes           int           `json:"lanes"`
	Port            int           `json:"port"`
	Renderer        *Installation `json:"renderer,omitempty"`
	RendererRefused string        `json:"renderer_refused,omitempty"`
	// Engine is what laid the pages out: "cli" or "driver".
	Engine        string               `json:"engine"`
	Driver        *driver.Installation `json:"driver,omitempty"`
	DriverRefused string               `json:"driver_refused,omitempty"`
	// Derive is "roles" when appearances were derived by paint role.
	Derive       string              `json:"derive,omitempty"`
	RolesRefused string              `json:"roles_refused,omitempty"`
	Roles        *RoleSet            `json:"roles,omitempty"`
	Geometry     *driver.Fingerprint `json:"geometry,omitempty"`
	Assets       map[string]string   `json:"assets"`
	Layout       *Layout             `json:"layout,omitempty"`
	Appearances  []Result            `json:"appearances"`
	Seconds      float64             `json:"seconds"`
	// Timings breaks Seconds down by step (driver renders): check,
	// browser, load, roles, driver_set, driver.<step> (navigate, layout,
	// extract, fingerprint, appearances), <appearance>.<step> per print
	// (transform, fingerprint, fonts, print, read, postprocess, restore,
	// restore_fingerprint, scan, write, preflight, edition), with the
	// in-page parts of the transform as <appearance>.page.<step>, and
	// publish.
	Timings  map[string]float64 `json:"timings,omitempty"`
	Failures []string           `json:"failures"`
	Passed   bool               `json:"passed"`
}

// time adds the seconds since *mark to the named timing and resets mark.
func (m *Manifest) time(name string, mark *time.Time) {
	if m.Timings == nil {
		m.Timings = map[string]float64{}
	}
	m.Timings[name] += time.Since(*mark).Seconds()
	*mark = time.Now()
}

// Layout records the one shared layout render.
type Layout struct {
	Seconds     float64         `json:"seconds"`
	Error       string          `json:"error,omitempty"`
	Fingerprint json.RawMessage `json:"fingerprint,omitempty"`
	Lanes       json.RawMessage `json:"lanes,omitempty"`
	Events      json.RawMessage `json:"events,omitempty"`
}

// CheckResult is the static contract outcome for one appearance.
type CheckResult struct {
	Name      string     `json:"name"`
	Primary   bool       `json:"primary,omitempty"`
	Derivable bool       `json:"derivable"`
	Reason    string     `json:"reason,omitempty"`
	Transform *Transform `json:"transform,omitempty"`
}

// CheckReport is the output of appearances check.
type CheckReport struct {
	SchemaVersion   int           `json:"schema_version"`
	ConfigSHA256    string        `json:"config_sha256"`
	Renderer        *Installation `json:"renderer,omitempty"`
	RendererRefused string        `json:"renderer_refused,omitempty"`
	Appearances     []CheckResult `json:"appearances"`
	// With renderer.driver "driver": whether the driver can be used and,
	// with derive "roles", the role contract.
	Engine        string               `json:"engine"`
	Driver        *driver.Installation `json:"driver,omitempty"`
	DriverRefused string               `json:"driver_refused,omitempty"`
	Roles         *RoleSet             `json:"roles,omitempty"`
	RolesRefused  string               `json:"roles_refused,omitempty"`
	Passed        bool                 `json:"passed"`
}

// Check runs the static contract (and the renderer table) for every
// appearance; no browser is started. Passed means every appearance can be
// derived from the primary layout.
func Check(c *Config) (*CheckReport, error) {
	r := &CheckReport{SchemaVersion: 1, ConfigSHA256: c.digest, Passed: true}
	inst, err := Resolve(c.Path(c.Renderer.Dir))
	var refusal *Refusal
	switch {
	case errors.As(err, &refusal):
		r.RendererRefused = refusal.Reason
		r.Passed = false
	case err != nil:
		return nil, err
	default:
		r.Renderer = &inst
	}
	primary, err := Load(c.Path(c.Appearance(c.Primary).Entry))
	if err != nil {
		return nil, err
	}
	for _, a := range c.Appearances {
		if a.Name == c.Primary {
			r.Appearances = append(r.Appearances, CheckResult{Name: a.Name, Primary: true, Derivable: true})
			continue
		}
		res := CheckResult{Name: a.Name}
		derived, err := Load(c.Path(a.Entry))
		if err == nil {
			var t Transform
			t, err = CheckDocuments(primary, derived)
			if err == nil {
				res.Derivable, res.Transform = true, &t
			}
		}
		if err != nil {
			if !errors.As(err, &refusal) {
				return nil, fmt.Errorf("%s: %w", a.Name, err)
			}
			res.Reason = refusal.Reason
			r.Passed = false
		}
		r.Appearances = append(r.Appearances, res)
	}
	r.Engine = c.Renderer.Driver
	if c.Renderer.Driver != EngineDriver {
		return r, nil
	}
	// The driver renders without the CLI hook, so its own checks decide.
	r.Passed = true
	viewer, err := driver.ResolveViewer(c.Path(c.Renderer.Dir))
	var dr *driver.Refusal
	switch {
	case errors.As(err, &dr):
		r.DriverRefused, r.Passed = dr.Reason, false
	case err != nil:
		return nil, err
	default:
		r.Driver = &viewer
	}
	if c.Derive == DeriveRoles {
		docs := []*Document{primary}
		names := []string{c.Primary}
		for _, a := range c.Appearances {
			if a.Name == c.Primary {
				continue
			}
			d, err := Load(c.Path(a.Entry))
			if err != nil {
				return nil, err
			}
			docs, names = append(docs, d), append(names, a.Name)
		}
		set, err := CheckRoles(docs, names)
		switch {
		case errors.As(err, &refusal):
			r.RolesRefused, r.Passed = refusal.Reason, false
		case err != nil:
			return nil, err
		default:
			r.Roles = set
		}
	} else {
		// Without derive "roles" the driver renders every appearance separately.
		r.Passed = false
	}
	return r, nil
}

func partialPath(output string) string {
	return strings.TrimSuffix(output, ".pdf") + ".partial.pdf"
}

func digestFile(name string) (string, int64, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", 0, err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), int64(len(b)), nil
}

// dataURL inlines a derived theme image, so the primary publication
// directory needs no extra files.
func dataURL(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	var mime string
	switch strings.ToLower(filepath.Ext(name)) {
	case ".svg":
		mime = "image/svg+xml"
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	default:
		return "", refuse("unsupported theme image format: %s", name)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

type hookReport struct {
	Primary struct {
		Geometry json.RawMessage `json:"geometry"`
		Vacuous  bool            `json:"vacuous"`
	} `json:"primary"`
	Derived []struct {
		Theme   string   `json:"theme"`
		Output  string   `json:"output"`
		Printed bool     `json:"printed"`
		Written bool     `json:"written"`
		Refused []string `json:"refused"`
		Lane    string   `json:"lane"`
	} `json:"derived"`
	Lanes  json.RawMessage `json:"lanes"`
	Events json.RawMessage `json:"events"`
}

// Render lays the primary appearance out once, prints every derivable
// appearance from that layout, renders refused appearances separately
// (unless NoFallback), runs the gates and publishes every output. The
// returned error is for usage and I/O problems; refusals and failed gates
// are recorded in the manifest, which is then not Passed.
func Render(ctx context.Context, c *Config, o Options) (*Manifest, error) {
	if c.Mode == ModeDraftUntagged && o.Release {
		return nil, fmt.Errorf("draft-untagged output is refused by the release profile")
	}
	if o.Runner == nil {
		o.Runner = execRunner{}
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
	if o.Compare == nil {
		o.Compare = editionComparer()
	}
	if o.Preflight == nil {
		o.Preflight = pdfverify.Verify
	}
	if o.NewDriver == nil {
		o.NewDriver = newBrowserSession
	}
	began := time.Now()
	check, err := Check(c)
	if err != nil {
		return nil, err
	}
	m := &Manifest{SchemaVersion: 1, ConfigSHA256: c.digest, Mode: c.Mode, Lanes: c.Lanes, Port: c.Port,
		Renderer: check.Renderer, RendererRefused: check.RendererRefused, Assets: AssetDigests(), Failures: []string{}}
	mark := began
	m.time("check", &mark)
	results := map[string]*Result{}
	for _, a := range c.Appearances {
		results[a.Name] = &Result{Name: a.Name, Output: c.Path(a.Output), Method: "none",
			Draft: c.Mode == ModeDraftUntagged, Gates: map[string]Gate{}}
		_ = os.Remove(partialPath(c.Path(a.Output)))
	}
	m.Engine = EngineCLI
	if c.Renderer.Driver == EngineDriver {
		used, err := renderWithDriver(ctx, c, o, m, results)
		if err != nil {
			return nil, err
		}
		if used {
			gates(ctx, c, o, m, results)
			mark := time.Now()
			out := finish(c, m, results, began)
			m.time("publish", &mark)
			return out, nil
		}
		if o.NoFallback {
			m.Failures = append(m.Failures, "driver: refused: "+m.DriverRefused)
			return finish(c, m, results, began), nil
		}
	}
	transforms := map[string]Transform{}
	for _, r := range check.Appearances {
		if r.Primary {
			continue
		}
		if r.Derivable && check.Renderer != nil {
			transforms[r.Name] = *r.Transform
		} else if r.Reason != "" {
			results[r.Name].Refused = r.Reason
		} else {
			results[r.Name].Refused = "renderer: " + check.RendererRefused
		}
	}
	refusedEarly := check.Renderer == nil || len(transforms) < len(c.Appearances)-1
	if o.NoFallback && refusedEarly {
		for _, r := range results {
			if r.Refused != "" {
				m.Failures = append(m.Failures, fmt.Sprintf("%s: refused: %s", r.Name, r.Refused))
			}
		}
		if check.Renderer == nil {
			m.Failures = append(m.Failures, "renderer: "+check.RendererRefused)
		}
		return finish(c, m, results, began), nil
	}
	cliEntry := filepath.Join(c.Path(c.Renderer.Dir), "@vivliostyle", "cli", "dist", "cli.js")
	if check.Renderer != nil {
		cliEntry = check.Renderer.Entry
	}
	build := func(spec Spec, output string) []string {
		args := []string{"build", filepath.Base(c.Path(spec.Entry)), "--port", strconv.Itoa(c.Port),
			"--executable-browser", c.Command(c.Renderer.Browser), "--timeout", strconv.Itoa(c.Renderer.TimeoutSeconds)}
		args = append(args, c.CLIArgs...)
		return append(args, "-o", output)
	}
	primary := c.Appearance(c.Primary)
	if check.Renderer != nil {
		m.Layout, err = layout(ctx, c, o, check.Renderer, primary, transforms, results, build)
		if err != nil {
			return nil, err
		}
		if m.Layout.Error != "" {
			if o.NoFallback {
				m.Failures = append(m.Failures, "layout: "+m.Layout.Error)
				return finish(c, m, results, began), nil
			}
			for name, r := range results {
				if name != c.Primary && r.Refused == "" {
					r.Refused = "layout render failed: " + m.Layout.Error
				}
			}
		}
	}
	// Separate renders: refused appearances, and everything if no layout ran.
	for _, a := range c.Appearances {
		r := results[a.Name]
		if r.Method != "none" {
			continue
		}
		if o.NoFallback {
			m.Failures = append(m.Failures, fmt.Sprintf("%s: refused: %s", a.Name, r.Refused))
			continue
		}
		argv := append([]string{c.Command(c.Renderer.Node), cliEntry}, build(a, partialPath(r.Output))...)
		if c.Mode == ModeDraftUntagged {
			// A separate render cannot be untagged through the CLI; keep it tagged and say so.
			r.Gates["draft"] = Gate{Status: "not-run", Detail: "separate render is tagged"}
		}
		if err := o.Runner.Run(ctx, filepath.Dir(c.Path(a.Entry)), os.Environ(), argv, o.Log); err != nil {
			m.Failures = append(m.Failures, fmt.Sprintf("%s: separate render failed: %v", a.Name, err))
			continue
		}
		if _, err := os.Stat(partialPath(r.Output)); err != nil {
			m.Failures = append(m.Failures, fmt.Sprintf("%s: separate render wrote no PDF", a.Name))
			continue
		}
		r.Method = "separate"
	}
	gates(ctx, c, o, m, results)
	return finish(c, m, results, began), nil
}

// layout runs the one shared layout with every derived print.
func layout(ctx context.Context, c *Config, o Options, inst *Installation, primary Spec,
	transforms map[string]Transform, results map[string]*Result, build func(Spec, string) []string) (*Layout, error) {
	scratch, err := extractAssets()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	type derived struct {
		Theme     string    `json:"theme"`
		Output    string    `json:"output"`
		Transform Transform `json:"transform"`
	}
	spec := map[string]any{
		"chunk": inst.Chunk, "sha256": inst.SHA256, "paint": PaintPattern, "fingerprint": true,
		"production": true, "lanes": c.Lanes, "untagged": c.Mode == ModeDraftUntagged,
		"report": filepath.Join(scratch, "report.json"),
	}
	var list []derived
	for _, a := range c.Appearances {
		t, ok := transforms[a.Name]
		if !ok {
			continue
		}
		inline := map[string]string{}
		for from, to := range t.Images {
			du, err := dataURL(filepath.Join(filepath.Dir(c.Path(a.Entry)), filepath.FromSlash(to)))
			if err != nil {
				return nil, err
			}
			inline[from] = du
		}
		t.Images = inline
		list = append(list, derived{Theme: a.Name, Output: partialPath(results[a.Name].Output), Transform: t})
	}
	spec["derived"] = list
	specPath := filepath.Join(scratch, "spec.json")
	b, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(specPath, b, 0o600); err != nil {
		return nil, err
	}
	hook := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(scratch, "hook.mjs"))}).String()
	argv := append([]string{c.Command(c.Renderer.Node), "--import", hook, inst.Entry},
		build(primary, partialPath(results[primary.Name].Output))...)
	env := append(os.Environ(), "BIBLIOMATICS_APPEARANCES_SPEC="+specPath)
	began := time.Now()
	runErr := o.Runner.Run(ctx, filepath.Dir(c.Path(primary.Entry)), env, argv, o.Log)
	l := &Layout{Seconds: time.Since(began).Seconds()}
	var rep hookReport
	data, readErr := os.ReadFile(filepath.Join(scratch, "report.json"))
	if readErr == nil {
		readErr = json.Unmarshal(data, &rep)
	}
	switch {
	case runErr != nil:
		l.Error = runErr.Error()
	case readErr != nil:
		l.Error = "the hook left no report (was the loader engaged?): " + readErr.Error()
	case rep.Primary.Geometry == nil || rep.Primary.Vacuous:
		l.Error = "the primary layout has no usable geometry fingerprint"
	}
	l.Fingerprint, l.Lanes, l.Events = rep.Primary.Geometry, rep.Lanes, rep.Events
	if l.Error != "" {
		for _, r := range results {
			_ = os.Remove(partialPath(r.Output))
		}
		return l, nil
	}
	if _, err := os.Stat(partialPath(results[primary.Name].Output)); err != nil {
		l.Error = "the primary render wrote no PDF"
		return l, nil
	}
	results[primary.Name].Method = "primary"
	seen := map[string]bool{}
	for _, d := range rep.Derived {
		r, ok := results[d.Theme]
		if !ok {
			return nil, fmt.Errorf("hook reported unknown appearance %q", d.Theme)
		}
		seen[d.Theme] = true
		r.Lane = d.Lane
		_, statErr := os.Stat(partialPath(r.Output))
		if d.Printed && d.Written && statErr == nil {
			r.Method = "derived"
			continue
		}
		reason := strings.Join(d.Refused, "; ")
		if reason == "" {
			reason = "derived print was not written"
		}
		r.Refused = reason
		_ = os.Remove(partialPath(r.Output))
	}
	for name := range transforms {
		if !seen[name] {
			results[name].Refused = "the hook did not report this appearance"
		}
	}
	return l, nil
}

// gates runs preflight on every output and the edition comparison of every
// derived output against the primary output.
func gates(ctx context.Context, c *Config, o Options, m *Manifest, results map[string]*Result) {
	var manifest *pdfverify.Manifest
	if p := c.Verify.PreflightManifest; p != "" {
		pm, err := pdfverify.ReadManifest(c.Path(p))
		if err != nil {
			m.Failures = append(m.Failures, "preflight manifest: "+err.Error())
		} else {
			manifest = &pm
		}
	}
	primary := results[c.Primary]
	var derived []string
	for _, a := range c.Appearances {
		r := results[a.Name]
		if r.Method == "none" {
			continue
		}
		file := partialPath(r.Output)
		mark := time.Now()
		if manifest != nil {
			rep, err := o.Preflight(ctx, file, *manifest)
			switch {
			case err != nil:
				r.Gates["preflight"] = Gate{Status: "failed", Detail: err.Error()}
			case !rep.Passed:
				r.Gates["preflight"] = Gate{Status: "failed", Detail: fmt.Sprintf("%d findings", len(rep.Findings))}
			default:
				r.Gates["preflight"] = Gate{Status: "passed"}
			}
		} else {
			r.Gates["preflight"] = Gate{Status: "not-run", Detail: "no preflight manifest configured"}
		}
		m.time(a.Name+".preflight", &mark)
		if r.Method == "derived" {
			derived = append(derived, a.Name)
		}
	}
	// Edition comparisons of derived outputs with the primary, one at a
	// time unless CompareWorkers allows more.
	workers := max(o.CompareWorkers, 1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	slots := make(chan struct{}, workers)
	for _, name := range derived {
		r := results[name]
		if primary.Method == "none" {
			r.Gates["edition"] = Gate{Status: "failed", Detail: "no primary output to compare with"}
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func(name string, r *Result) {
			defer func() { <-slots; wg.Done() }()
			mark := time.Now()
			cmp, err := o.Compare(ctx, partialPath(primary.Output), partialPath(r.Output))
			var gate Gate
			switch {
			case err != nil:
				gate = Gate{Status: "failed", Detail: err.Error()}
			case !cmp.Passed:
				rules := []string{}
				for _, f := range cmp.Findings {
					rules = append(rules, f.Rule)
				}
				gate = Gate{Status: "failed", Detail: "edition comparison with the primary: " + strings.Join(rules, ", ")}
			default:
				gate = Gate{Status: "passed"}
			}
			mu.Lock()
			r.Gates["edition"] = gate
			m.time(name+".edition", &mark)
			mu.Unlock()
		}(name, r)
	}
	wg.Wait()
}

// finish publishes every produced output and completes the manifest.
func finish(c *Config, m *Manifest, results map[string]*Result, began time.Time) *Manifest {
	for _, a := range c.Appearances {
		r := results[a.Name]
		if r.Method != "none" {
			if err := os.Rename(partialPath(r.Output), r.Output); err != nil {
				m.Failures = append(m.Failures, fmt.Sprintf("%s: publish: %v", a.Name, err))
				r.Method = "none"
			} else if sum, n, err := digestFile(r.Output); err == nil {
				r.SHA256, r.Bytes = sum, n
			}
		} else if !contains(m.Failures, a.Name+":") {
			m.Failures = append(m.Failures, a.Name+": no output")
		}
		for name, g := range r.Gates {
			if g.Status == "failed" {
				m.Failures = append(m.Failures, fmt.Sprintf("%s: %s gate failed: %s", a.Name, name, g.Detail))
			}
		}
		m.Appearances = append(m.Appearances, *r)
	}
	m.Seconds = time.Since(began).Seconds()
	m.Passed = len(m.Failures) == 0
	return m
}

func contains(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}
