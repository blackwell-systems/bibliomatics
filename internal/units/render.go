package units

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
	"github.com/blackwell-systems/bibliomatics/internal/cache"
	"github.com/blackwell-systems/bibliomatics/internal/driver"
	"github.com/blackwell-systems/bibliomatics/internal/workspace"
)

// Research preview: units render on the renderer driver (internal/driver) and
// is selected only by an explicit configuration. See
// docs/architecture/incremental-units-design.md.

// RenderConfig is the part of the configuration only units render reads.
type RenderConfig struct {
	ViewerLib string `json:"viewer_lib"` // the installed @vivliostyle/viewer/lib directory
	Browser   string `json:"browser"`    // the pinned browser executable
	// Output is the assembled PDF; Cache the render-cache directory, both
	// inside the configuration's directory.
	Output  string `json:"output"`
	Cache   string `json:"cache"`
	Port    int    `json:"port"`
	Workers int    `json:"workers,omitempty"`
	// Browsers is how many browsers share the workers' concurrent tabs
	// (default 1, at most workers).
	Browsers      int `json:"browsers,omitempty"`
	MaxIterations int `json:"max_iterations,omitempty"`
	// Fallback is "monolithic" (render the edition in one piece, recorded) or
	// "none" (fail) when units cannot be reconciled.
	Fallback        string `json:"fallback,omitempty"`
	MemorySensitive bool   `json:"memory_sensitive,omitempty"`
	TimeoutSeconds  int    `json:"timeout_seconds,omitempty"`
}

func (r *RenderConfig) defaults() error {
	if r.ViewerLib == "" || r.Browser == "" || r.Output == "" || r.Cache == "" {
		return fmt.Errorf("render needs viewer_lib, browser, output and cache")
	}
	if r.Port < 1024 || r.Port > 60000 {
		return fmt.Errorf("render.port must be between 1024 and 60000")
	}
	if r.Workers == 0 {
		r.Workers = 2
	}
	if r.MaxIterations == 0 {
		r.MaxIterations = 4
	}
	if r.Browsers == 0 {
		r.Browsers = 1
	}
	if r.Fallback == "" {
		r.Fallback = "monolithic"
	}
	if r.TimeoutSeconds == 0 {
		r.TimeoutSeconds = 1800
	}
	switch {
	case r.Workers < 1 || r.Workers > 8:
		return fmt.Errorf("render.workers must be between 1 and 8")
	case r.Browsers < 1 || r.Browsers > r.Workers:
		return fmt.Errorf("render.browsers must be between 1 and workers")
	case r.MaxIterations < 1 || r.MaxIterations > 10:
		return fmt.Errorf("render.max_iterations must be between 1 and 10")
	case r.Fallback != "monolithic" && r.Fallback != "none":
		return fmt.Errorf("render.fallback must be monolithic or none")
	}
	return nil
}

// UnitRecord is one unit in the manifest.
type UnitRecord struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Pages     int    `json:"pages"`
	Start     int    `json:"start"`
	Status    string `json:"status"`
	PDF       string `json:"pdf"`
	PDFSHA256 string `json:"pdf_sha256"`
	Seconds   int64  `json:"elapsed_ms"`
	// Reasons explains a rendered unit against the previous passing build.
	Reasons []string `json:"reasons,omitempty"`
	// Unnumbered lists the unit's pages (1-based) whose folio the edition
	// suppresses, as the renderer laid them out.
	Unnumbered []int `json:"unnumbered,omitempty"`
}

// Iteration is one reconciliation round.
type Iteration struct {
	Rendered []string `json:"rendered"`
	Changed  []string `json:"changed"`
}

// Manifest records one units render.
type Manifest struct {
	SchemaVersion int               `json:"schema_version"`
	Research      string            `json:"research"`
	ConfigSHA256  string            `json:"config_sha256"`
	Output        string            `json:"output"`
	OutputSHA256  string            `json:"output_sha256,omitempty"`
	Pages         int               `json:"pages"`
	Toolchain     map[string]string `json:"toolchain"`
	Units         []UnitRecord      `json:"units"`
	Iterations    []Iteration       `json:"iterations"`
	FolioSheet    *UnitRecord       `json:"folio_sheet,omitempty"`
	Assembly      *AssemblyReport   `json:"assembly,omitempty"`
	Gates         map[string]string `json:"gates"`
	Tagging       *TagReport        `json:"tagging,omitempty"`
	Fallback      string            `json:"fallback,omitempty"`
	// Unexplained lists rendered units that nothing in the previous passing
	// build's record explains.
	Unexplained []string `json:"unexplained,omitempty"`
	// FolioPages counts the pages that print their folio.
	FolioPages int `json:"folio_pages,omitempty"`
	// Reused is set when nothing the output depends on changed since the
	// previous passing build, whose output and manifest are reused.
	Reused bool `json:"reused,omitempty"`
	// CachePruned counts unit renders removed from the cache because this
	// passing build did not use them.
	CachePruned int `json:"cache_pruned,omitempty"`
	// Browser records the build's one browser, when any unit rendered.
	Browser *BrowserUsage      `json:"browser,omitempty"`
	Passed  bool               `json:"passed"`
	Seconds map[string]float64 `json:"seconds"`
}

// unitResult is what a rendered unit PDF says about its layout.
type unitResult struct {
	length  int
	anchors map[string]int // local page (1-based) of every anchor
	folios  []bool         // whether each page of the render prints the folio
	pdf     string
	status  string
	elapsed int64
	skip    int // leading pages dropped (a lead page for a verso start)
}

func fileSHA(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]), nil
}

var cssLink = regexp.MustCompile(`(?i)<link\b[^>]*rel="stylesheet"[^>]*>`)

// references derives the materialized page-reference forms from the
// declared page references: a ".CLASS a::after" rule whose content prints
// text after the number. The renderer lays such content out with the
// number in its own span, so units carry the same structure as elements.
func references(c *Config, sheets []sheetRules) ([]Reference, string) {
	var refs []Reference
	var overrides strings.Builder
	selector := regexp.MustCompile(`^\.([A-Za-z_][A-Za-z0-9_-]*) a::after$`)
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			if len(rule.Context) != 1 {
				continue
			}
			for _, d := range rule.Decls {
				if strings.ToLower(d.Property) != "content" || !strings.Contains(d.Value, pageRef) {
					continue
				}
				before, after, _ := strings.Cut(d.Value, pageRef)
				sel := strings.TrimSpace(rule.Context[0])
				literal := strings.ReplaceAll(d.Value, pageRef, "attr(data-tbk-page)")
				if m := selector.FindStringSubmatch(sel); m != nil && strings.TrimSpace(after) != "" {
					refs = append(refs, Reference{Span: m[1], Before: unquote(before), After: unquote(after)})
					fmt.Fprintf(&overrides, "%s { content: none; }\n", sel)
					continue
				}
				fmt.Fprintf(&overrides, "%s { content: %s; }\n", sel, literal)
			}
		}
	}
	return refs, overrides.String()
}

// unquote joins the CSS string tokens of a content fragment.
func unquote(s string) string {
	var out strings.Builder
	for _, m := range regexp.MustCompile(`"([^"]*)"|'([^']*)'`).FindAllStringSubmatch(s, -1) {
		out.WriteString(m[1] + m[2])
	}
	return out.String()
}

// folioOff hides the folio margin box in unit renders; the folios are drawn
// once for the whole book from the folio sheet. The box keeps its content,
// so the renderer still generates it on exactly the pages whose cascade
// gives it content, which folioScript records.
const folioOff = "@page { @%s { visibility: hidden; } }\n"

// folioScript returns, for every page of a render in order, whether the
// folio margin box was generated (the renderer generates no box whose
// content is none, as on a :blank or named page that suppresses the folio).
const folioScript = `Array.from(document.querySelectorAll(
  "#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]")).map(
  (p) => p.querySelector('[data-vivliostyle-page-margin-box="%s"]') !== null)`

var marginBoxes = []string{"top-left-corner", "top-left", "top-center", "top-right", "top-right-corner",
	"bottom-left-corner", "bottom-left", "bottom-center", "bottom-right", "bottom-right-corner",
	"left-top", "left-middle", "left-bottom", "right-top", "right-middle", "right-bottom"}

// folioBox finds the margin box that prints the folio.
func folioBox(sheets []sheetRules) string {
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			if len(rule.Context) == 2 && strings.TrimSpace(rule.Context[0]) == "@page" {
				for _, d := range rule.Decls {
					if strings.ToLower(d.Property) == "content" && strings.Contains(d.Value, "counter(page") {
						return strings.TrimPrefix(rule.Context[1], "@")
					}
				}
			}
		}
	}
	return ""
}

// sheetStyle keeps only the folio: every other margin box is empty and no
// background is painted, so the sheet adds nothing but the folio.
func sheetStyle(box string) string {
	var b strings.Builder
	b.WriteString("@page { background: transparent;")
	for _, m := range marginBoxes {
		if m != box {
			fmt.Fprintf(&b, " @%s { content: none; }", m)
		}
	}
	b.WriteString(" }\nhtml, body { background: transparent !important; }\n")
	b.WriteString(".tbk-folio-page { break-before: page; height: 1px; }\n.tbk-folio-page:first-child { break-before: auto; }\n")
	return b.String()
}

// job is one document the render cache renders in a tab.
type job struct {
	id, html, name string
	extra          []string // inputs besides the document and the edition's shared ones
}

// sheetChunk is the folio sheet chunk size: even, so every chunk starts on
// a recto like the edition's first page.
const sheetChunk = 128

// pageSelectors finds page rules that a chunk's first page would match.
var pageSelectors = regexp.MustCompile(`@page[^{]*:nth\(`)

// joinSheet concatenates the rendered folio chunks into one sheet in the
// cache directory (named by the chunk digests, so an unchanged sheet is
// reused) and reports it as rendered when any chunk rendered.
func joinSheet(jobs []job, res map[string]unitResult, cacheDir string, chunk int) (unitResult, error) {
	if len(jobs) == 1 {
		return res[jobs[0].id], nil
	}
	sheet := unitResult{status: "cache-hit"}
	h := sha256.New()
	args := []string{"--empty", "--deterministic-id", "--pages"}
	for _, j := range jobs {
		r := res[j.id]
		if r.status == "rendered" {
			sheet.status = "rendered"
		}
		sheet.elapsed += r.elapsed
		sum, err := fileSHA(r.pdf)
		if err != nil {
			return sheet, err
		}
		fmt.Fprintln(h, sum)
		args = append(args, r.pdf)
	}
	sheet.pdf = filepath.Join(cacheDir, fmt.Sprintf("folios-%d-x%d-%s.pdf", chunk, len(jobs), hex.EncodeToString(h.Sum(nil))[:16]))
	if workspace.Regular(sheet.pdf) {
		return sheet, nil
	}
	partial := sheet.pdf + ".partial"
	if err := runQPDF(append(args, "--", partial)...); err != nil {
		return sheet, err
	}
	return sheet, os.Rename(partial, sheet.pdf)
}

func sheetSize(pages int) int {
	size := 64
	for size < pages {
		size *= 2
	}
	return size
}

// Render builds the configured edition from units on the renderer driver
// and writes the assembled output and the manifest.
func Render(ctx context.Context, c *Config, manifestPath string, logs io.Writer) (*Manifest, error) {
	if c.Render == nil {
		return nil, fmt.Errorf("units config: render section required")
	}
	rc := *c.Render
	if err := rc.defaults(); err != nil {
		return nil, fmt.Errorf("units config: %w", err)
	}
	m := &Manifest{SchemaVersion: 1, Research: "PL3 units on the renderer driver; not accepted", ConfigSHA256: c.digest,
		Output: rc.Output, Toolchain: map[string]string{}, Units: []UnitRecord{}, Iterations: []Iteration{},
		Gates: map[string]string{}, Seconds: map[string]float64{}}
	begin := time.Now()
	lap := func(name string) { m.Seconds[name] = time.Since(begin).Seconds() }
	report, err := Check(c)
	if err != nil {
		return nil, err
	}
	if !report.Passed {
		m.Gates["contract"] = "failed"
		return m, writeManifest(manifestPath, m, fmt.Errorf("unit contract refused: %s", report.Refusals[0].Detail))
	}
	m.Gates["contract"] = "passed"
	root, err := workspace.Open(c.base)
	if err != nil {
		return nil, err
	}
	entry := c.Path(c.Entry)
	doc, err := appearance.Load(entry)
	if err != nil {
		return nil, err
	}
	var sheets []sheetRules
	for _, s := range doc.Sheets {
		rules, err := appearance.ParseCSS(s.Text)
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, sheetRules{href: s.Href, rules: rules})
	}
	refs, overrides := references(c, sheets)
	box := folioBox(sheets)
	dir := filepath.Dir(entry)
	prefix := ".bibliomatics-unit"
	docs, err := splitEdition(c, doc.HTML, prefix, sheets)
	if err != nil {
		return nil, err
	}
	// Unit stylesheets: the edition's own, then the folio removal and, for
	// page-printing units, the literal page-number forms.
	// Unit 0 holds the edition's first page; every other unit restores what
	// @page :first suppresses on its own first page.
	restore := firstRestore(sheets)
	frontCSS := fmt.Sprintf(folioOff, box) + overrides
	bodyCSS := fmt.Sprintf(folioOff, box) + restoreCSS(restore)
	literalCSS := bodyCSS + overrides
	literal := func(i int) string {
		if i == 0 {
			return prefix + "-front.css"
		}
		return prefix + "-literal.css"
	}
	writeHidden := func(name, text string) (string, error) {
		path := filepath.Join(dir, name)
		return path, os.WriteFile(path, []byte(text), 0o644)
	}
	if _, err := writeHidden(prefix+"-body.css", bodyCSS); err != nil {
		return nil, err
	}
	if _, err := writeHidden(prefix+"-literal.css", literalCSS); err != nil {
		return nil, err
	}
	if _, err := writeHidden(prefix+"-front.css", frontCSS); err != nil {
		return nil, err
	}
	defer func() {
		matches, _ := filepath.Glob(filepath.Join(dir, prefix+"*"))
		for _, f := range matches {
			_ = os.Remove(f)
		}
	}()
	withSheet := func(text, sheet string) string {
		return strings.Replace(text, "</head>", `<link rel="stylesheet" href="./`+sheet+`">`+"\n</head>", 1)
	}
	// Inputs every unit depends on besides its own HTML.
	common := []string{}
	for _, s := range doc.Sheets {
		rel, err := root.Relative(s.Path)
		if err != nil {
			return nil, err
		}
		common = append(common, rel)
	}
	srcRef := regexp.MustCompile(`\ssrc="([^"#?:]+)"`)
	assets := map[string]bool{}
	for _, mm := range srcRef.FindAllStringSubmatch(doc.HTML, -1) {
		if p, err := root.Relative(filepath.Join(dir, filepath.FromSlash(mm[1]))); err == nil {
			assets[p] = true
		}
	}
	for a := range assets {
		common = append(common, a)
	}
	sort.Strings(common)
	viewerSHA, err := fileSHA(filepath.Join(rc.ViewerLib, "js", "vivliostyle-viewer.js"))
	if err != nil {
		return nil, fmt.Errorf("viewer: %w", err)
	}
	browserSHA, err := fileSHA(rc.Browser)
	if err != nil {
		return nil, fmt.Errorf("browser: %w", err)
	}
	m.Toolchain["viewer_sha256"], m.Toolchain["browser_sha256"], m.Toolchain["driver"] = viewerSHA, browserSHA, "D0"
	identity := fmt.Sprintf("units/2 driver=D0 viewer=%s browser=%s", viewerSHA, browserSHA)
	// One browser renders every unit in up to rc.Workers concurrent tabs,
	// served by one server, both started only when a unit must render.
	session := &renderSession{ctx: ctx, browser: rc.Browser, count: rc.Browsers, port: rc.Port + 1, dir: dir, viewerLib: rc.ViewerLib}
	defer session.close()
	finish := func(cause error) error {
		session.record(m)
		return writeManifest(manifestPath, m, cause)
	}
	timeout := time.Duration(rc.TimeoutSeconds) * time.Second
	documentURL := fmt.Sprintf("http://localhost:%d/vivliostyle/%s", rc.Port, filepath.Base(entry))
	count, last := len(docs), len(docs)-1
	cacheDir := c.Path(rc.Cache)
	cacheRel, err := root.Relative(cacheDir)
	if err != nil {
		return nil, err
	}
	inputs, err := inputsSHA(string(root), common)
	if err != nil {
		return nil, err
	}
	prior := readState(cacheDir)
	state := &buildState{SchemaVersion: 1, Identity: identity, Inputs: inputs, Units: map[string]unitDigests{}}
	output := c.Path(rc.Output)
	if state.Edition, err = editionKey(identity, inputs, c.digest, doc.HTML, output); err != nil {
		return nil, err
	}
	if r := reuse(prior, state.Edition, output); r != nil {
		// Nothing the output depends on changed: no unit is rendered or assembled.
		m = r
		lap("total")
		return m, writeManifest(manifestPath, m, nil)
	}
	printed := map[int]string{} // the document each unit was last rendered from
	used := map[string]bool{}   // cache entries this build used, kept by the prune
	// run renders a batch of jobs through the render cache in-process. Each
	// document has its own cache entry, named by its digest, so an
	// intermediate reconciliation round does not evict a unit's final render.
	// Each render also records which pages print the folio box (see
	// pageMap), beside its cache entry; a cache entry without it renders again.
	inspectFolios := fmt.Sprintf(folioScript, box)
	var batch func(jobs []job, force bool) (map[string]unitResult, error)
	run := func(jobs []job) (map[string]unitResult, error) {
		out, err := batch(jobs, false)
		if err != nil {
			return nil, err
		}
		var missing []job
		for _, j := range jobs {
			r := out[j.id]
			if r.folios, err = readPageMap(r.pdf); err != nil {
				missing = append(missing, j)
				continue
			}
			out[j.id] = r
		}
		if len(missing) == 0 {
			return out, nil
		}
		again, err := batch(missing, true)
		if err != nil {
			return nil, err
		}
		for _, j := range missing {
			r := again[j.id]
			if r.folios, err = readPageMap(r.pdf); err != nil {
				return nil, fmt.Errorf("%s: %w", j.id, err)
			}
			out[j.id] = r
		}
		return out, nil
	}
	batch = func(jobs []job, force bool) (map[string]unitResult, error) {
		plan := cache.BatchPlan{SchemaVersion: 1, Classes: map[string]cache.BatchClass{
			"tabs": {Limit: rc.Workers, MemorySensitive: rc.MemorySensitive}}}
		names := make([]string, len(jobs))
		for k, j := range jobs {
			names[k] = j.id + "-" + textSHA(j.html)[:16] + ".pdf"
			used[names[k]] = true
			final := filepath.Join(cacheDir, names[k])
			path, err := writeHidden(j.name, j.html)
			if err != nil {
				return nil, err
			}
			rel, err := root.Relative(path)
			if err != nil {
				return nil, err
			}
			plan.Stages = append(plan.Stages, cache.BatchStage{ID: j.id, Class: "tabs",
				Inputs: append(append([]string{rel}, common...), j.extra...), Output: filepath.ToSlash(filepath.Join(cacheRel, names[k])),
				Command: []string{"bibliomatics-units-driver", "port=" + strconv.Itoa(session.port), "{output}"}, Identity: identity,
				Produce: func(ctx context.Context, output string) error {
					b, srv, done, err := session.acquire()
					if err != nil {
						return err
					}
					res, err := driver.Render(ctx, b, driver.Options{Entry: path, Server: srv, Timeout: timeout, SingleDocument: true,
						Inspect: inspectFolios})
					done()
					if err != nil {
						return err
					}
					if err := writePageMap(final, res.Inspect); err != nil {
						return err
					}
					return os.WriteFile(output, res.PDF, 0o644)
				}})
		}
		result, err := cache.RunBatchWith(ctx, root, plan, cache.BatchOptions{Workers: rc.Workers, Force: force, Logs: logs})
		if err != nil {
			return nil, fmt.Errorf("%w: %+v", err, result.Stages)
		}
		out := map[string]unitResult{}
		for i, s := range result.Stages {
			out[jobs[i].id] = unitResult{pdf: filepath.Join(cacheDir, names[i]), status: s.Status, elapsed: s.ElapsedMillis}
		}
		return out, nil
	}
	cssRel := func(name string) string {
		p, _ := root.Relative(filepath.Join(dir, name))
		return p
	}
	// inspect reads a unit PDF's kept length and local anchor pages.
	leads := map[int]bool{} // units rendered with a lead page, by the last decision
	inspect := func(i int, r unitResult) (unitResult, error) {
		if leads[i] {
			r.skip = 1
		}
		g, err := loadGraph(r.pdf)
		if err != nil {
			return r, err
		}
		dests, err := unitDestinations(g)
		if err != nil {
			return r, err
		}
		r.anchors = map[string]int{}
		for name, d := range dests {
			if name == "" {
				continue
			}
			_, frag, err := decodeDest(name)
			if err != nil {
				return r, err
			}
			if d.page < r.skip {
				return r, fmt.Errorf("%s: destination %s on the dropped lead page", docs[i].Name, frag)
			}
			r.anchors[frag] = d.page + 1 - r.skip
		}
		r.length = len(g.pages)
		if len(r.folios) != r.length {
			return r, fmt.Errorf("%s: page map has %d pages, the render %d", docs[i].Name, len(r.folios), r.length)
		}
		r.folios = r.folios[r.skip:]
		r.length -= r.skip
		if i != last {
			r.length--
		}
		for a, p := range r.anchors {
			if p > r.length {
				return r, fmt.Errorf("%s: destination %s on the dropped sentinel page", docs[i].Name, a)
			}
		}
		for a := range docs[i].Target {
			if _, ok := r.anchors[a]; !ok {
				return r, fmt.Errorf("%s: no destination for exposed target %s", docs[i].Name, a)
			}
		}
		return r, nil
	}
	users := []int{}
	for i, d := range docs {
		if i == 0 || i == last || strings.Contains(d.HTML, `class="pageref"`) || strings.Contains(d.HTML, `class="tbk-digit-box"`) {
			users = append(users, i)
		}
	}
	isUser := map[int]bool{}
	for _, i := range users {
		isUser[i] = true
	}
	// Round 0: every body unit that prints no page, and a probe of every
	// page-printing unit but the index, at the same time.
	var first []job
	for i := 1; i < last; i++ {
		if !isUser[i] {
			printed[i] = withSheet(docs[i].HTML, prefix+"-body.css")
			first = append(first, job{id: fmt.Sprintf("unit-%d", i), name: docs[i].Name,
				html: printed[i], extra: []string{cssRel(prefix + "-body.css")}})
		}
	}
	for _, i := range users[:len(users)-1] {
		text, _, err := NumberPrinted(docs[i].HTML, nil, refs)
		if err != nil {
			return nil, err
		}
		first = append(first, job{id: fmt.Sprintf("probe-%d", i), name: strings.TrimSuffix(docs[i].Name, ".html") + "-probe.html",
			html: withSheet(text, literal(i)), extra: []string{cssRel(literal(i))}})
	}
	results, err := run(first)
	if err != nil {
		return nil, err
	}
	known := map[int]unitResult{}
	for i := 0; i < last; i++ {
		id := fmt.Sprintf("unit-%d", i)
		if isUser[i] {
			id = fmt.Sprintf("probe-%d", i)
		}
		r, ok := results[id]
		if !ok {
			continue
		}
		if known[i], err = inspect(i, r); err != nil {
			return nil, err
		}
	}
	lap("bodies")
	globalPages := func() (map[string]int, error) {
		pages, page := map[string]int{}, 1
		for i := 0; i < last; i++ {
			if page%2 == 0 {
				return nil, fmt.Errorf("unit %d would start on verso page %d", i, page)
			}
			for a, p := range known[i].anchors {
				pages[a] = page + p - 1
			}
			page += known[i].length
		}
		return pages, nil
	}
	// The folio sheet: the edition's head and stylesheets, one empty page per
	// folio, in chunks of sheetChunk pages that each start their page counter
	// at the chunk's first folio, so that the chunks render concurrently and
	// stay cached as the edition grows (a chunk's first page restores a folio
	// that @page :first suppresses). An edition with :nth() page rules gets
	// one sheet, since a chunk's pages would match them differently.
	head := doc.HTML[:strings.Index(doc.HTML, "<body")]
	if _, err := writeHidden(prefix+"-sheet.css", sheetStyle(box)); err != nil {
		return nil, err
	}
	chunked := true
	for _, sh := range doc.Sheets {
		if pageSelectors.MatchString(sh.Text) {
			chunked = false
		}
	}
	folioJobs := func(pages int) ([]job, int) {
		size, n := sheetChunk, (pages+sheetChunk-1)/sheetChunk
		if !chunked {
			size, n = sheetSize(pages), 1
		}
		jobs := make([]job, n)
		for k := range jobs {
			var b strings.Builder
			for i := 0; i < size; i++ {
				b.WriteString("<div class=\"tbk-folio-page\"></div>\n")
			}
			text := withSheet(head, prefix+"-sheet.css")
			if k > 0 {
				first := fmt.Sprintf("counter-reset: page %d;", k*size)
				if _, ok := restore[box]; ok {
					first += fmt.Sprintf(" @%s { content: counter(page); }", box)
				}
				text = strings.Replace(text, "</head>", "<style>@page :first { "+first+" }</style>\n</head>", 1)
			}
			jobs[k] = job{id: fmt.Sprintf("folios-%d-%d", size, k), name: fmt.Sprintf("%s-folios-%d.html", prefix, k),
				html: text + "<body>\n" + b.String() + "</body>\n</html>\n", extra: []string{cssRel(prefix + "-sheet.css")}}
		}
		return jobs, size
	}
	finals := map[int]unitResult{}
	converged, cycle := false, false
	seen := map[string]bool{}
	for round := 1; round <= rc.MaxIterations && !converged; round++ {
		pages, err := globalPages()
		if err != nil {
			return nil, err
		}
		var jobs []job
		for _, i := range users {
			text, _, err := NumberPrinted(docs[i].HTML, pages, refs)
			if err != nil {
				return nil, err
			}
			if docs[i].FreeStart {
				// The unit's identity includes its start parity: a verso
				// start renders behind a lead page.
				start := 1
				for k := 0; k < i; k++ {
					start += known[k].length
				}
				if leads[i] = start%2 == 0; leads[i] {
					text = withLead(text)
				}
			}
			printed[i] = withSheet(text, literal(i))
			jobs = append(jobs, job{id: fmt.Sprintf("unit-%d", i), name: docs[i].Name,
				html: printed[i], extra: []string{cssRel(literal(i))}})
		}
		if round == 1 {
			// The folio chunks the probed lengths already need (the index
			// counts one page) render alongside the first round.
			estimate := 1
			for i := 0; i < last; i++ {
				estimate += known[i].length
			}
			chunks, _ := folioJobs(estimate)
			jobs = append(jobs, chunks...)
		}
		res, err := run(jobs)
		if err != nil {
			return nil, err
		}
		it := Iteration{Rendered: []string{}, Changed: []string{}}
		for _, i := range users {
			r, err := inspect(i, res[fmt.Sprintf("unit-%d", i)])
			if err != nil {
				return nil, err
			}
			finals[i] = r
			if r.status == "rendered" {
				it.Rendered = append(it.Rendered, docs[i].Name)
			}
			if i != last && (r.length != known[i].length || !sameAnchors(r.anchors, known[i].anchors)) {
				it.Changed = append(it.Changed, docs[i].Name)
			}
			if i != last {
				known[i] = r
			}
		}
		m.Iterations = append(m.Iterations, it)
		if len(it.Changed) == 0 {
			converged = true
			break
		}
		state := fmt.Sprint(stateOf(known, last))
		if seen[state] {
			cycle = true
			break
		}
		seen[state] = true
	}
	lap("reconcile")
	if !converged {
		reason := fmt.Sprintf("page references did not converge in %d iterations", len(m.Iterations))
		if cycle {
			reason = fmt.Sprintf("page references cycle after %d iterations", len(m.Iterations))
		}
		if rc.Fallback == "none" {
			m.Gates["reconcile"] = "refused"
			return m, finish(fmt.Errorf("%s", reason))
		}
		m.Fallback = reason + "; rendered as one document"
		return fallback(ctx, session, rc, entry, c, manifestPath, m, timeout)
	}
	m.Gates["reconcile"] = "passed"
	for i := 1; i < last; i++ {
		if !isUser[i] {
			finals[i] = known[i]
		}
	}
	lengths := make([]int, count)
	total := 0
	for i := 0; i < count; i++ {
		lengths[i] = finals[i].length
		total += lengths[i]
	}
	free := make([]bool, count)
	for i := range free {
		free[i] = docs[i].FreeStart
	}
	first0, err := starts(lengths, free)
	if err != nil {
		return nil, err
	}
	sheetJobs, chunk := folioJobs(total)
	sheetRes, err := run(sheetJobs)
	if err != nil {
		return nil, err
	}
	sheet, err := joinSheet(sheetJobs, sheetRes, cacheDir, chunk)
	if err != nil {
		return nil, err
	}
	used[filepath.Base(sheet.pdf)] = true
	lap("sheet")
	work, err := os.MkdirTemp(cacheDir, ".assemble-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	var parts []AssemblyUnit
	var stamped []int // the edition's pages that print their folio
	for i := 0; i < count; i++ {
		parts = append(parts, AssemblyUnit{PDF: finals[i].pdf, Document: docs[i].Name, Pages: lengths[i],
			Skip: finals[i].skip, FreeStart: docs[i].FreeStart})
		var unnumbered []int
		for p := 0; p < lengths[i]; p++ {
			if finals[i].folios[p] {
				stamped = append(stamped, first0[i]+p)
			} else {
				unnumbered = append(unnumbered, p+1)
			}
		}
		sha, _ := fileSHA(finals[i].pdf)
		state.Units[docs[i].Name] = unitDigests{Source: textSHA(docs[i].HTML), Printed: textSHA(printed[i]), Lead: finals[i].skip > 0}
		var reasons []string
		if finals[i].status == "rendered" {
			if reasons = renderReasons(prior, state, docs[i].Name); len(reasons) == 0 {
				m.Unexplained = append(m.Unexplained, docs[i].Name)
			}
		}
		m.Units = append(m.Units, UnitRecord{Name: docs[i].Name, Kind: docs[i].Kind, Pages: lengths[i], Start: first0[i],
			Status: finals[i].status, PDF: finals[i].pdf, PDFSHA256: sha, Seconds: finals[i].elapsed, Reasons: reasons,
			Unnumbered: unnumbered})
	}
	m.FolioPages = len(stamped)
	sheetSHA, _ := fileSHA(sheet.pdf)
	m.FolioSheet = &UnitRecord{Name: "folios", Kind: "sheet", Pages: len(sheetJobs) * chunk, Status: sheet.status, PDF: sheet.pdf, PDFSHA256: sheetSHA}
	stage := filepath.Join(work, "unfolioed.pdf")
	if m.Assembly, err = Assemble(parts, stage, documentURL, work, false); err != nil {
		return nil, fmt.Errorf("assembly: %w", err)
	}
	artifacts := filepath.Join(work, "folios.pdf")
	if _, err := Artifacts(sheet.pdf, artifacts, work); err != nil {
		return nil, err
	}
	partial := output + ".partial"
	if err := Overlay(stage, artifacts, stamped, partial); err != nil {
		return nil, err
	}
	lap("assemble")
	if err := checkPrintedFolios(partial, total, stamped); err != nil {
		m.Gates["folios"] = "failed: " + err.Error()
		return m, finish(err)
	}
	m.Gates["folios"] = "passed"
	if m.Tagging, err = CheckTags(partial); err != nil {
		return nil, err
	}
	if !m.Tagging.Passed {
		m.Gates["structure"] = "failed"
		return m, finish(fmt.Errorf("structure check failed: %v", m.Tagging.Findings))
	}
	m.Gates["structure"] = "passed"
	if err := os.Rename(partial, output); err != nil {
		return nil, err
	}
	m.Pages = total
	m.OutputSHA256, _ = fileSHA(output)
	if m.CachePruned, err = pruneCache(cacheDir, used); err != nil {
		return nil, err
	}
	m.Passed = true
	lap("total")
	session.record(m)
	snapshot := *m
	state.Output, state.Manifest = m.OutputSHA256, &snapshot
	if err := writeState(cacheDir, state); err != nil {
		return nil, err
	}
	return m, finish(nil)
}

func sameAnchors(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func stateOf(known map[int]unitResult, last int) []any {
	var out []any
	for i := 0; i < last; i++ {
		keys := make([]string, 0, len(known[i].anchors))
		for k := range known[i].anchors {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out = append(out, known[i].length)
		for _, k := range keys {
			out = append(out, k, known[i].anchors[k])
		}
	}
	return out
}

// fallback renders the edition as one document and records why.
func fallback(ctx context.Context, session *renderSession, rc RenderConfig, entry string, c *Config,
	manifestPath string, m *Manifest, timeout time.Duration) (*Manifest, error) {
	b, _, done, err := session.acquire()
	if err != nil {
		return nil, err
	}
	// In book mode on the edition's own port, as the monolithic CLI renders it.
	res, err := driver.Render(ctx, b, driver.Options{Entry: entry, Port: rc.Port, ViewerLib: rc.ViewerLib, Timeout: timeout})
	done()
	if err != nil {
		return nil, fmt.Errorf("fallback render: %w", err)
	}
	output := c.Path(rc.Output)
	if err := driver.WriteFile(output, res.PDF); err != nil {
		return nil, err
	}
	m.OutputSHA256, _ = fileSHA(output)
	m.Gates["reconcile"] = "fallback"
	m.Passed = true
	session.record(m)
	return m, writeManifest(manifestPath, m, nil)
}

// checkPrintedFolios requires the last word of every stamped page to be its
// physical page number; pages whose folio the edition suppresses are skipped.
func checkPrintedFolios(pdf string, pages int, stamped []int) error {
	out, err := exec.Command("pdftotext", "-layout", "-l", strconv.Itoa(pages), pdf, "-").Output()
	if err != nil {
		return fmt.Errorf("pdftotext: %w", err)
	}
	texts := strings.Split(string(out), "\f")
	if len(texts) < pages {
		return fmt.Errorf("extracted %d pages, expected %d", len(texts), pages)
	}
	for _, page := range stamped {
		i := page - 1
		var last string
		for _, line := range strings.Split(texts[i], "\n") {
			if f := strings.Fields(line); len(f) > 0 {
				last = f[len(f)-1]
			}
		}
		if last != strconv.Itoa(i+1) {
			return fmt.Errorf("page %d prints folio %q", i+1, last)
		}
	}
	return nil
}

func writeManifest(path string, m *Manifest, cause error) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".partial"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return cause
}

// VerifyReport is the result of re-checking a units manifest without rendering.
type VerifyReport struct {
	SchemaVersion int      `json:"schema_version"`
	Manifest      string   `json:"manifest"`
	Passed        bool     `json:"passed"`
	Findings      []string `json:"findings"`
}

// Verify re-checks a manifest: the configuration digest, the output and every
// unit and folio sheet PDF it names by digest, its recorded gates, and the
// viewer and browser identity. A missing or failed gate is a finding.
func Verify(c *Config, manifestPath string) (*VerifyReport, error) {
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	r := &VerifyReport{SchemaVersion: 1, Manifest: manifestPath, Findings: []string{}}
	add := func(format string, args ...any) { r.Findings = append(r.Findings, fmt.Sprintf(format, args...)) }
	if m.SchemaVersion != 1 {
		add("unsupported manifest schema %d", m.SchemaVersion)
	}
	if m.ConfigSHA256 != c.digest {
		add("configuration changed since the render")
	}
	if !m.Passed {
		add("the render did not pass")
	}
	digest := func(what, path, want string) {
		got, err := fileSHA(path)
		switch {
		case err != nil:
			add("%s %s: %v", what, path, err)
		case got != want:
			add("%s %s: digest changed", what, path)
		}
	}
	if c.Render != nil {
		digest("output", c.Path(c.Render.Output), m.OutputSHA256)
		if sha, err := fileSHA(filepath.Join(c.Render.ViewerLib, "js", "vivliostyle-viewer.js")); err != nil || sha != m.Toolchain["viewer_sha256"] {
			add("viewer differs from the render's")
		}
		if sha, err := fileSHA(c.Render.Browser); err != nil || sha != m.Toolchain["browser_sha256"] {
			add("browser differs from the render's")
		}
	}
	if m.Fallback == "" {
		for _, u := range m.Units {
			digest("unit", u.PDF, u.PDFSHA256)
		}
		if m.FolioSheet == nil {
			add("no folio sheet recorded")
		} else {
			digest("folio sheet", m.FolioSheet.PDF, m.FolioSheet.PDFSHA256)
		}
		for _, g := range []string{"contract", "reconcile", "folios", "structure"} {
			if m.Gates[g] != "passed" {
				add("gate %s: %q", g, m.Gates[g])
			}
		}
	} else if m.Gates["contract"] != "passed" || m.Gates["reconcile"] != "fallback" {
		add("fallback recorded without its gates")
	}
	r.Passed = len(r.Findings) == 0
	return r, nil
}
