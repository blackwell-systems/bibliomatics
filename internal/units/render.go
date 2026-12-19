package units

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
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
	// CheckScope is "full" (the default) or, for draft builds, "changed":
	// check only what can differ from the previous passing build (see
	// checkscope.go; units verify refuses such a manifest). "both" runs the
	// full and the scoped checks and records whether they agree.
	CheckScope string `json:"check_scope,omitempty"`
	// AssemblyWorkers bounds how many appearances assemble and are checked
	// at once (default the CPU count, at most 4; between 1 and 16). With
	// memory_sensitive, a second or later concurrent assembly starts only
	// under normal host memory pressure.
	AssemblyWorkers int `json:"assembly_workers,omitempty"`
	// MemoryAdmitAt is the highest host memory pressure at which a memory
	// sensitive render or extra assembly starts: normal (the default) or
	// warning (critical still waits).
	MemoryAdmitAt string `json:"memory_admit_at,omitempty"`
}

// defaults fills and checks the render settings; with appearances, each
// appearance names its output instead of render.output.
func (r *RenderConfig) defaults(appearances bool) error {
	if r.ViewerLib == "" || r.Browser == "" || r.Cache == "" || (r.Output == "") != appearances {
		return fmt.Errorf("render needs viewer_lib, browser and cache, and output unless appearances name theirs")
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
	if r.AssemblyWorkers == 0 {
		r.AssemblyWorkers = min(runtime.NumCPU(), 4)
	}
	if r.CheckScope == "" {
		r.CheckScope = "full"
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
	case r.AssemblyWorkers < 1 || r.AssemblyWorkers > 16:
		return fmt.Errorf("render.assembly_workers must be between 1 and 16")
	case r.MemoryAdmitAt != "" && r.MemoryAdmitAt != "normal" && r.MemoryAdmitAt != "warning":
		return fmt.Errorf("render.memory_admit_at must be normal or warning")
	case r.CheckScope != "full" && r.CheckScope != "changed" && r.CheckScope != "both":
		return fmt.Errorf("render.check_scope must be full, changed or both")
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
	// ImpactLinks and ImpactMillis are the selector-impact check's links
	// with materialized page references and its cost in the unit's render.
	ImpactLinks  int     `json:"impact_links,omitempty"`
	ImpactMillis float64 `json:"impact_ms,omitempty"`
	// Prints gives, with appearances, the SHA-256 of each appearance's
	// print of the unit's layout.
	Prints map[string]string `json:"prints,omitempty"`
	// For the folio sheet: the SHA-256 of each rendered chunk in order and
	// the pages per chunk (chunk k holds pages k*ChunkPages+1 onwards).
	Chunks     []string `json:"chunks,omitempty"`
	ChunkPages int      `json:"chunk_pages,omitempty"`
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
	// CheckScope is the configured check scope when it is not "full", and
	// CheckScopes what each output's checks covered.
	CheckScope  string             `json:"check_scope,omitempty"`
	CheckScopes []CheckScopeRecord `json:"check_scopes,omitempty"`
	// UnresolvedResources lists the style sheet references ("sheet:
	// reference") that are not followed as inputs (another scheme, a
	// root-relative path or one outside the book root); they are part of
	// every unit render's identity.
	UnresolvedResources []string `json:"unresolved_resources,omitempty"`
	// UnitFacts counts unit PDF inspections answered from the facts record
	// beside the render ("reused") and read from the PDF ("derived").
	UnitFacts  map[string]int    `json:"unit_facts,omitempty"`
	Units      []UnitRecord      `json:"units"`
	Iterations []Iteration       `json:"iterations"`
	FolioSheet *UnitRecord       `json:"folio_sheet,omitempty"`
	Assembly   *AssemblyReport   `json:"assembly,omitempty"`
	Gates      map[string]string `json:"gates"`
	Tagging    *TagReport        `json:"tagging,omitempty"`
	Fallback   string            `json:"fallback,omitempty"`
	// Unexplained lists rendered units that nothing in the previous passing
	// build's record explains.
	Unexplained []string `json:"unexplained,omitempty"`
	// Appearances records each appearance's assembled output, with
	// appearances configured.
	Appearances []AppearanceRecord `json:"appearances,omitempty"`
	// FolioPages counts the pages that print their folio.
	FolioPages int `json:"folio_pages,omitempty"`
	// Reused is set when nothing the output depends on changed since the
	// previous passing build, whose output and manifest are reused.
	Reused bool `json:"reused,omitempty"`
	// CachePruned counts unit renders removed from the cache because this
	// passing build did not use them.
	CachePruned int `json:"cache_pruned,omitempty"`
	// Browser records the build's one browser, when any unit rendered.
	Browser *BrowserUsage `json:"browser,omitempty"`
	// MemoryAdmissionWaitSeconds is the time renders and assemblies spent
	// waiting for memory admission (render.memory_sensitive).
	MemoryAdmissionWaitSeconds float64            `json:"memory_admission_wait_seconds,omitempty"`
	Passed                     bool               `json:"passed"`
	Seconds                    map[string]float64 `json:"seconds"`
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
	// The render's selector-impact check: links checked and its cost.
	impactLinks int
	impactMs    float64
	// With appearances: the render's set record and each appearance's PDF
	// (pdf is then the primary appearance's).
	record string
	pdfs   map[string]string
	// toc is the renderer's table of contents (the outline probe).
	toc json.RawMessage
	// targets is the render's measured destination targets (page map).
	targets json.RawMessage
	// factsReused: inspection read the render's facts record, not the PDF.
	factsReused bool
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

// references derives the materialized page-reference forms: the contents,
// the print index, declared ".CLASS a::after" forms and any other declared
// form ("marked": its selector, evaluated on the edition, marks the links
// it prints for, see PrepareEdition). The renderer lays target-counter
// content out as the ::after text with the number in its own span, so units
// carry the same structure as elements, styled by every ::after rule
// (mirrorAfter).
func references(c *Config, sheets []sheetRules) ([]Reference, string) {
	var refs []Reference
	var overrides strings.Builder
	selector := regexp.MustCompile(`^\.([A-Za-z_][A-Za-z0-9_-]*) a::after$`)
	seen := map[string]int{} // selector -> index in refs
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
				for _, item := range splitTop(rule.Context[0]) {
					sel := strings.TrimSpace(item)
					ref := Reference{Before: unquote(before), After: unquote(after)}
					switch m := selector.FindStringSubmatch(sel); {
					case m != nil:
						ref.Kind, ref.Span = "span", m[1]
					case sel == "#toc a::after":
						ref.Kind = "toc"
					case sel == ".tbk-index-page::after":
						ref.Kind = "index"
					default:
						base := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(sel, "::after"), ":after"))
						parsed, ok := parseSelector(base)
						if !ok || base == sel {
							// The contract refuses such a form; keep the literal number.
							literal := strings.ReplaceAll(d.Value, pageRef, "attr(data-tbk-page)")
							fmt.Fprintf(&overrides, "%s { content: %s; }\n", sel, literal)
							continue
						}
						ref.Kind, ref.Selector, ref.sel = "marked", base, parsed
					}
					if k, dup := seen[sel]; dup {
						if ref.Kind == "marked" {
							refs[k] = ref // A later rule of the same selector wins the cascade.
						}
						continue
					}
					seen[sel] = len(refs)
					refs = append(refs, ref)
					fmt.Fprintf(&overrides, "%s { content: none; }\n", sel)
				}
			}
		}
	}
	if len(refs) > 0 {
		overrides.WriteString(mirrorAfter(sheets))
	}
	return refs, overrides.String()
}

// mirrorAfter carries every ::after rule of the edition, in source order and
// inside its enclosing at-rules, to the materialized markup: each selector
// item ending in ::after becomes "BASE > .tbk-ref-after", with the rule's
// declarations but content (!important kept). Every generated selector
// differs from its original by the same specificity step, so the cascade
// among them, and so the result on each link, is the pseudo-element's.
func mirrorAfter(sheets []sheetRules) string {
	var b strings.Builder
	for _, sh := range sheets {
		for _, rule := range sh.rules {
			if len(rule.Context) == 0 || strings.HasPrefix(rule.Context[len(rule.Context)-1], "@") {
				continue
			}
			var items []string
			for _, item := range strings.Split(rule.Context[len(rule.Context)-1], ",") {
				item = strings.TrimSpace(item)
				for _, suffix := range []string{"::after", ":after"} {
					if strings.HasSuffix(item, suffix) {
						items = append(items, strings.TrimSpace(strings.TrimSuffix(item, suffix))+" > .tbk-ref-after")
						break
					}
				}
			}
			var decls strings.Builder
			for _, d := range rule.Decls {
				if strings.ToLower(d.Property) != "content" {
					fmt.Fprintf(&decls, " %s: %s;", d.Property, d.Value)
				}
			}
			if len(items) == 0 || decls.Len() == 0 {
				continue
			}
			text := strings.Join(items, ", ") + " {" + decls.String() + " }"
			for k := len(rule.Context) - 2; k >= 0; k-- {
				text = rule.Context[k] + " { " + text + " }"
			}
			b.WriteString(text + "\n")
		}
	}
	return b.String()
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
	plain          bool     // with appearances: print the sentinel layout once (a probe)
	// toc renders in the viewer's book mode and keeps the renderer's table
	// of contents beside the render (the outline probe).
	toc bool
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
	if err := rc.defaults(c.Appearances != nil); err != nil {
		return nil, fmt.Errorf("units config: %w", err)
	}
	m := &Manifest{SchemaVersion: 1, Research: "PL3 units on the renderer driver; not accepted", ConfigSHA256: c.digest,
		Output: rc.Output, Toolchain: map[string]string{}, Units: []UnitRecord{}, Iterations: []Iteration{},
		Gates: map[string]string{}, Seconds: map[string]float64{}}
	begin := time.Now()
	lap := func(name string) { m.Seconds[name] = time.Since(begin).Seconds() }
	// An unchanged edition is reused before the contract check and the split.
	reused, early := earlyReuse(c, &rc)
	if reused != nil {
		m = reused
		lap("reuse_early")
		lap("total")
		return m, writeManifest(manifestPath, m, nil)
	}
	report, err := Check(c)
	if err != nil {
		return nil, err
	}
	if !report.Passed {
		m.Gates["contract"] = "failed"
		return m, writeManifest(manifestPath, m, fmt.Errorf("unit contract refused: %s", report.Refusals[0].Detail))
	}
	m.Gates["contract"] = "passed"
	src := early.src
	if src == nil {
		if src, err = loadEditionSource(c); err != nil {
			return nil, err
		}
	}
	root, entry, doc := src.root, src.entry, src.doc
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
	// Units rewrite cross-unit links; when the edition's style sheets select
	// on href values, every href is kept as data-tbk-href and the sheets are
	// served with those selectors on data-tbk-href (see unitOverlay), so
	// every rule matches what it matches in the edition.
	var sheetTexts []string
	for _, s := range doc.Sheets {
		sheetTexts = append(sheetTexts, s.Text)
	}
	keepHref, err := usesHrefSelectors(sheetTexts)
	if err != nil {
		return nil, err
	}
	source, err := PrepareEdition(doc.HTML, refs, keepHref)
	if err != nil {
		return nil, err
	}
	docs, err := splitEdition(c, source, prefix, sheets)
	if err != nil {
		return nil, err
	}
	if keepHref {
		if overrides, err = rewriteHrefSelectors(overrides); err != nil {
			return nil, fmt.Errorf("unit style sheet: %w", err)
		}
		m.Gates["href_selectors"] = "kept"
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
	kin := early.key
	if kin == nil {
		if kin, err = readKeyInputs(c, &rc, src); err != nil {
			if roles, ok := err.(rolesError); ok {
				m.Gates["roles"] = "refused: " + roles.err.Error()
				return m, writeManifest(manifestPath, m, roles.err)
			}
			return nil, err
		}
	}
	common, identity, aset := kin.common, kin.identity, kin.aset
	var optional []string // style sheet resources, present or absent
	if len(kin.sheetRes.optional) > 0 {
		optional = kin.sheetRes.optional
	}
	if len(kin.sheetRes.unresolved) > 0 {
		m.UnresolvedResources = kin.sheetRes.unresolved
	}
	m.Toolchain["viewer_sha256"], m.Toolchain["browser_sha256"], m.Toolchain["driver"] = kin.viewerSHA, kin.browserSHA, "D0"
	if aset != nil {
		m.Gates["roles"] = "passed"
		m.Toolchain["appearance_set_sha256"] = aset.digest
	}
	// What the shared server serves instead of the edition's style sheets to
	// unit renders: the appearance sentinel sheets, and with href selectors
	// those rewritten to data-tbk-href.
	var unitOverlay map[string][]byte
	if aset != nil {
		unitOverlay = aset.overlay
	}
	if keepHref {
		served := map[string][]byte{}
		for k, v := range unitOverlay {
			served[k] = v
		}
		for _, s := range doc.Sheets {
			key := path.Clean(s.Href)
			text := s.Text
			if b, ok := served[key]; ok {
				text = string(b)
			}
			rewritten, err := rewriteHrefSelectors(text)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Href, err)
			}
			served[key] = []byte(rewritten)
		}
		unitOverlay = served
	}
	lap("prepare")
	// spent accumulates time by kind of work outside the laps (recorded as
	// spent_<kind> seconds): the render cache batches (renders and cache
	// checks), reading cached page maps, reading unit PDFs, numbering pages.
	spent := map[string]time.Duration{}
	var spentMu sync.Mutex
	since := func(kind string, t0 time.Time) {
		spentMu.Lock()
		spent[kind] += time.Since(t0)
		spentMu.Unlock()
	}
	// One browser renders every unit in up to rc.Workers concurrent tabs,
	// served by one server, both started only when a unit must render.
	session := &renderSession{ctx: ctx, browser: rc.Browser, count: rc.Browsers, port: rc.Port + 1, dir: dir, viewerLib: rc.ViewerLib}
	defer session.close()
	finish := func(cause error) error {
		spentMu.Lock()
		for k, v := range spent {
			m.Seconds["spent_"+k] = v.Seconds()
		}
		spentMu.Unlock()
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
	ek := early.ek
	if ek == nil {
		if ek, err = computeEditionKey(c, &rc, src, kin); err != nil {
			return nil, err
		}
	}
	inputs, output := ek.inputs, ek.output
	prior := readState(cacheDir)
	state := &buildState{SchemaVersion: 1, Identity: identity, Inputs: inputs, Units: map[string]unitDigests{}, Edition: ek.key}
	// When the early decision could not compute the key, this is the reuse
	// decision; otherwise it repeats it on the state read now.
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
	// It also records every destination target's top on its page, in
	// unscaled CSS px (driver.TargetTopsScript: the viewer's print rules for
	// page containers applied for the measurement and removed before the
	// print), from which assembly writes the edition's destination views.
	inspectFolios := fmt.Sprintf(inspectScript, fmt.Sprintf(folioScript, box), impactScript, strings.TrimSuffix(driver.TargetTopsScript, "()"))
	var batch func(jobs []job, force bool) (map[string]unitResult, error)
	// complete reads a cached render's page map and, for a Set render, the
	// set record and every appearance's PDF; anything missing is an error.
	complete := func(j job, r unitResult) (unitResult, error) {
		defer since("read_page_maps", time.Now())
		var err error
		pm, err := readPageMap(r.pdf)
		if err != nil {
			return r, err
		}
		r.folios, r.impactMs, r.impactLinks, r.targets = pm.Folios, pm.ImpactMillis, pm.ImpactLinks, pm.Targets
		if len(pm.Targets) == 0 || string(pm.Targets) == "null" {
			// Rendered before every render measured its targets: render again.
			return r, fmt.Errorf("%s: no measured destination targets", filepath.Base(r.pdf))
		}
		used[filepath.Base(pageMapPath(r.pdf))] = true
		if j.toc {
			if r.toc, err = os.ReadFile(tocPath(r.pdf)); err != nil {
				return r, err
			}
			used[filepath.Base(tocPath(r.pdf))] = true
		}
		if aset == nil || j.plain {
			return r, nil
		}
		pdfs, err := aset.readSet(r.pdf)
		if err != nil {
			return r, err
		}
		for _, p := range pdfs {
			used[filepath.Base(p)] = true
		}
		r.record, r.pdfs, r.pdf = r.pdf, pdfs, pdfs[aset.names[0]]
		return r, nil
	}
	run := func(jobs []job) (map[string]unitResult, error) {
		out, err := batch(jobs, false)
		if err != nil {
			return nil, err
		}
		var missing []job
		for _, j := range jobs {
			r, err := complete(j, out[j.id])
			if err != nil {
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
			r, err := complete(j, again[j.id])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", j.id, err)
			}
			out[j.id] = r
		}
		return out, nil
	}
	batch = func(jobs []job, force bool) (map[string]unitResult, error) {
		defer since("render_batches", time.Now())
		plan := cache.BatchPlan{SchemaVersion: 1, Classes: map[string]cache.BatchClass{
			"tabs": {Limit: rc.Workers, MemorySensitive: rc.MemorySensitive}},
			Memory: &cache.MemoryPolicy{AdmitAt: rc.MemoryAdmitAt}}
		names := make([]string, len(jobs))
		for k, j := range jobs {
			names[k] = j.id + "-" + textSHA(j.html)[:16] + ".pdf"
			if aset != nil && !j.plain {
				names[k] = strings.TrimSuffix(names[k], ".pdf") + ".set.json"
			}
			used[names[k]] = true
			final := filepath.Join(cacheDir, names[k])
			path, err := writeHidden(j.name, j.html)
			if err != nil {
				return nil, err
			}
			opts := driver.Options{Entry: path, Timeout: timeout, SingleDocument: !j.toc, Inspect: inspectFolios}
			toc := j.toc
			// Every render of an appearance build lays out under the
			// sentinel stylesheets (the shared server serves them to all
			// its renders while any is active); a Set prints each appearance.
			opts.Overlay = unitOverlay
			if aset != nil && !j.plain {
				opts.Set = aset.driverSet(j.html)
			}
			set := opts.Set != nil
			rel, err := root.Relative(path)
			if err != nil {
				return nil, err
			}
			plan.Stages = append(plan.Stages, cache.BatchStage{ID: j.id, Class: "tabs",
				Inputs: append(append([]string{rel}, common...), j.extra...), OptionalInputs: optional, Output: filepath.ToSlash(filepath.Join(cacheRel, names[k])),
				Command: []string{"bibliomatics-units-driver", "port=" + strconv.Itoa(session.port), "{output}"}, Identity: identity,
				Produce: func(ctx context.Context, output string) error {
					b, srv, done, err := session.acquire()
					if err != nil {
						return err
					}
					o := opts
					o.Server = srv
					res, err := driver.Render(ctx, b, o)
					done()
					if err != nil {
						return err
					}
					if err := writePageMap(final, res.Inspect); err != nil {
						return err
					}
					if toc {
						if err := writeTOC(final, res.TOC); err != nil {
							return err
						}
					}
					if set {
						return aset.writeSet(output, final, res)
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
			m.MemoryAdmissionWaitSeconds += float64(s.AdmissionWaitMillis) / 1000
		}
		return out, nil
	}
	cssRel := func(name string) string {
		p, _ := root.Relative(filepath.Join(dir, name))
		return p
	}
	// Unit facts (facts.go) spare re-reading an unchanged unit PDF with qpdf.
	qpdf, err := qpdfVersion()
	if err != nil {
		return nil, err
	}
	m.UnitFacts = map[string]int{"reused": 0, "derived": 0}
	// inspect reads a unit PDF's kept length and local anchor pages.
	leads := map[int]bool{} // units rendered with a lead page, by the last decision
	inspect := func(i int, r unitResult) (unitResult, error) {
		if leads[i] {
			r.skip = 1
		}
		facts, reused, err := loadUnitFacts(r.pdf, qpdf)
		if err != nil {
			return r, err
		}
		r.factsReused = reused
		r.anchors = map[string]int{}
		for name, page := range facts.Destinations {
			if name == "" {
				continue
			}
			_, frag, err := decodeDest(name)
			if err != nil {
				return r, err
			}
			if page < r.skip {
				return r, fmt.Errorf("%s: destination %s on the dropped lead page", docs[i].Name, frag)
			}
			r.anchors[frag] = page + 1 - r.skip
		}
		r.length = facts.Pages
		if len(r.folios) != r.length {
			return r, fmt.Errorf("%s: page map has %d pages, the render %d", docs[i].Name, len(r.folios), r.length)
		}
		r.folios = r.folios[r.skip:]
		r.length -= r.skip
		if i != last || docs[i].Trailer {
			r.length-- // The end sentinel page, or the last unit's exposure page.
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
	// inspectAll inspects several unit PDFs at once (each read is a qpdf
	// process and a JSON decode), keeping the first error in unit order.
	inspectAll := func(units []int, get func(i int) unitResult) (map[int]unitResult, error) {
		defer since("read_unit_pdfs", time.Now())
		out := make([]unitResult, len(units))
		errs := make([]error, len(units))
		slots := make(chan struct{}, inspectWorkers())
		var wg sync.WaitGroup
		for n, i := range units {
			wg.Add(1)
			slots <- struct{}{}
			go func(n, i int, r unitResult) {
				defer func() { <-slots; wg.Done() }()
				out[n], errs[n] = inspect(i, r)
			}(n, i, get(i))
		}
		wg.Wait()
		got := make(map[int]unitResult, len(units))
		for n, i := range units {
			if errs[n] != nil {
				return nil, errs[n]
			}
			got[i] = out[n]
			used[filepath.Base(factsPath(out[n].pdf))] = true
			if out[n].factsReused {
				m.UnitFacts["reused"]++
			} else {
				m.UnitFacts["derived"]++
			}
		}
		return got, nil
	}
	users := []int{}
	for i, d := range docs {
		// Every unit that prints a page number of a declared form takes part
		// in reconciliation, whichever unit holds the target.
		if i == 0 || i == last || strings.Contains(d.HTML, `class="pageref"`) || strings.Contains(d.HTML, `class="tbk-digit-box"`) ||
			strings.Contains(d.HTML, ` data-tbk-ref="`) {
			users = append(users, i)
		}
	}
	isUser := map[int]bool{}
	for _, i := range users {
		isUser[i] = true
	}
	// Round 0: every body unit that prints no page, and a probe of every
	// page-printing unit, at the same time. The last unit (the isolated
	// index, or the last part) starts no later unit, so it is probed only
	// when another unit links to an anchor in it (for example a contents
	// entry for the index heading), whose page the other unit prints.
	targeted := len(docs[last].Target) > 0
	probes := users[:len(users)-1]
	if targeted {
		probes = users
	}
	var first []job
	for i := 1; i < last; i++ {
		if !isUser[i] {
			printed[i] = withSheet(docs[i].HTML, prefix+"-body.css")
			first = append(first, job{id: fmt.Sprintf("unit-%d", i), name: docs[i].Name,
				html: printed[i], extra: []string{cssRel(prefix + "-body.css")}})
		}
	}
	for _, i := range probes {
		t0 := time.Now()
		text, _, err := NumberPrinted(docs[i].HTML, nil, refs)
		since("number_pages", t0)
		if err != nil {
			return nil, err
		}
		first = append(first, job{id: fmt.Sprintf("probe-%d", i), name: strings.TrimSuffix(docs[i].Name, ".html") + "-probe.html", plain: true,
			html: withSheet(text, literal(i)), extra: []string{cssRel(literal(i))}})
	}
	// The outline probe: the front unit's text with every cross-unit link
	// local again, in the viewer's book mode (so no other unit document is
	// loaded), whose table of contents is the renderer's own, as for the
	// edition; assembly builds the document outline from it.
	tocText := docs[0].HTML
	for _, d := range docs[1:] {
		tocText = strings.ReplaceAll(tocText, `href="`+d.Name+`#`, `href="#`)
	}
	first = append(first, job{id: "toc", name: prefix + "-toc.html", html: tocText, plain: true, toc: true})
	results, err := run(first)
	if err != nil {
		return nil, err
	}
	outline, err := outlineFromTOC(results["toc"].toc)
	if err != nil {
		return nil, err
	}
	bodyID := func(i int) string {
		if isUser[i] {
			return fmt.Sprintf("probe-%d", i)
		}
		return fmt.Sprintf("unit-%d", i)
	}
	var bodies []int
	for i := 0; i <= last; i++ {
		if i == last && !targeted {
			continue
		}
		if _, ok := results[bodyID(i)]; ok {
			bodies = append(bodies, i)
		}
	}
	known, err := inspectAll(bodies, func(i int) unitResult { return results[bodyID(i)] })
	if err != nil {
		return nil, err
	}
	lap("bodies")
	globalPages := func() (map[string]int, error) {
		pages, page := map[string]int{}, 1
		for i := 0; i <= last; i++ {
			if page%2 == 0 && i < last {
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
			t0 := time.Now()
			text, _, err := NumberPrinted(docs[i].HTML, pages, refs)
			since("number_pages", t0)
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
		inspected, err := inspectAll(users, func(i int) unitResult { return res[fmt.Sprintf("unit-%d", i)] })
		if err != nil {
			return nil, err
		}
		for _, i := range users {
			r := inspected[i]
			finals[i] = r
			if r.status == "rendered" {
				it.Rendered = append(it.Rendered, docs[i].Name)
			}
			// The last unit's length moves no later unit; its anchors matter
			// when another unit prints their pages.
			switch {
			case i != last:
				if r.length != known[i].length || !sameAnchors(r.anchors, known[i].anchors) {
					it.Changed = append(it.Changed, docs[i].Name)
				}
				known[i] = r
			case targeted:
				if !sameAnchors(r.anchors, known[i].anchors) {
					it.Changed = append(it.Changed, docs[i].Name)
				}
				known[i] = r
			}
		}
		m.Iterations = append(m.Iterations, it)
		if len(it.Changed) == 0 {
			converged = true
			break
		}
		state := fmt.Sprint(stateOf(known, last+1))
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
		return fallback(ctx, session, rc, entry, c, aset, manifestPath, m, timeout)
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
	lap("sheet")
	// One assembly per appearance from the same plan; a build without
	// appearances has one, named "".
	names, outs := []string{""}, []string{output}
	if aset != nil {
		names, outs = aset.names, aset.outputs
	}
	pick := func(r unitResult, name string) unitResult {
		if name != "" {
			r.pdf = r.pdfs[name]
		}
		return r
	}
	var stamped []int // the edition's pages that print their folio
	for i := 0; i < count; i++ {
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
		rec := UnitRecord{Name: docs[i].Name, Kind: docs[i].Kind, Pages: lengths[i], Start: first0[i],
			Status: finals[i].status, PDF: finals[i].pdf, PDFSHA256: sha, Seconds: finals[i].elapsed, Reasons: reasons,
			ImpactLinks: finals[i].impactLinks, ImpactMillis: finals[i].impactMs,
			Unnumbered: unnumbered}
		if aset != nil {
			rec.Prints = map[string]string{}
			for _, name := range names {
				p := finals[i].pdfs[name]
				rec.Prints[name], _ = fileSHA(p)
				if n, err := pageCount(p); err != nil || n != len(finals[i].folios)+finals[i].skip {
					return nil, fmt.Errorf("%s: appearance %s has %d pages, the layout %d", docs[i].Name, name, n, len(finals[i].folios)+finals[i].skip)
				}
			}
		}
		m.Units = append(m.Units, rec)
	}
	m.FolioPages = len(stamped)
	works := make([]string, len(names)) // full assemblies' work directories, by appearance
	var refsMu sync.Mutex
	var fullWorks []string // full assemblies to reuse, in preference order
	refCache := &ReferenceCache{}
	// The renderer prints "??" for a page reference it cannot resolve; an
	// output may contain it only as often as the edition's own text does.
	allowedUnresolved := strings.Count(html.UnescapeString(anyTag.ReplaceAllString(doc.HTML, "")), "??")
	// buildOne assembles one appearance into its partial output; a derived
	// appearance first tries an earlier full assembly. checkOne then runs
	// the output's checks.
	buildOne := func(ai int) (*assembled, error) {
		name := names[ai]
		a := &assembled{method: "primary", gates: map[string]string{}, seconds: map[string]float64{}, t0: time.Now()}
		step := a.step
		res := map[string]unitResult{}
		for id, r := range sheetRes {
			res[id] = pick(r, name)
		}
		sheet, err := joinSheet(sheetJobs, res, cacheDir, chunk)
		if err != nil {
			return nil, err
		}
		sheetSHA, _ := fileSHA(sheet.pdf)
		a.sheet = &UnitRecord{Name: "folios", Kind: "sheet", Pages: len(sheetJobs) * chunk, Status: sheet.status, PDF: sheet.pdf, PDFSHA256: sheetSHA,
			ChunkPages: chunk}
		for _, j := range sheetJobs {
			sum, err := fileSHA(res[j.id].pdf)
			if err != nil {
				return nil, err
			}
			a.sheet.Chunks = append(a.sheet.Chunks, sum)
		}
		step("sheet")
		work, err := os.MkdirTemp(cacheDir, ".assemble-")
		if err != nil {
			return nil, err
		}
		var parts []AssemblyUnit
		for i := 0; i < count; i++ {
			targets, err := parseTargets(finals[i].targets)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", docs[i].Name, err)
			}
			parts = append(parts, AssemblyUnit{PDF: pick(finals[i], name).pdf, Document: docs[i].Name, Pages: lengths[i],
				Skip: finals[i].skip, FreeStart: docs[i].FreeStart, Targets: targets})
		}
		// The folio overlay is applied in the same qpdf pass as the
		// assembly rewrite, straight into the partial output.
		artifacts, err := cachedArtifacts(sheet.pdf, work)
		if err != nil {
			return nil, err
		}
		step("artifacts")
		a.partial = outs[ai] + ".partial"
		post := overlayArgs(artifacts, stamped)
		if ai > 0 {
			refsMu.Lock()
			try := append([]string(nil), fullWorks...)
			refsMu.Unlock()
			k, diff, err := assembleLike(parts, try, refCache, a.partial, work, false, post...)
			if err != nil {
				return nil, fmt.Errorf("assembly %s: %w", name, err)
			}
			if k >= 0 {
				refsMu.Lock()
				a.method = "reused " + names[slices.Index(works, try[k])]
				refsMu.Unlock()
			} else {
				a.method = "full: " + diff[0]
			}
		}
		if !strings.HasPrefix(a.method, "reused") {
			if a.assembly, err = assemble(parts, a.partial, documentURL, work, false, post, outline, results["toc"].pdf); err != nil {
				return nil, fmt.Errorf("assembly %s: %w", name, err)
			}
			refsMu.Lock()
			works[ai], fullWorks = work, append(fullWorks, work)
			refsMu.Unlock()
		}
		step("assemble")
		a.sheetPDF = sheet.pdf
		return a, nil
	}
	// checkOne runs the fail-closed checks of an assembled output at the
	// same time (each reads the finished file and decides nothing for the
	// others), then reports them in a fixed order: the PDF check (an error),
	// the folio positions, the structure tree and, with appearances, the
	// sentinel scan; the first failure is the appearance's.
	unitAllowed := make([]int, count)
	for i := range unitAllowed {
		unitAllowed[i] = strings.Count(html.UnescapeString(anyTag.ReplaceAllString(docs[i].HTML, "")), "??")
	}
	if rc.CheckScope != "full" {
		m.CheckScope = rc.CheckScope
	}
	var scopeMu sync.Mutex
	checkOne := func(ai int, a *assembled) error {
		name := names[ai]
		var prevManifest *Manifest
		if prior != nil {
			prevManifest = prior.Manifest
		}
		rec := CheckScopeRecord{Appearance: name, Scope: "full"}
		var sel *checkSelection
		if rc.CheckScope != "full" {
			var reason string
			if sel, reason = changedSelection(m, prevManifest, a.sheet, name, total, unitAllowed); sel == nil {
				rec.Reason = reason
			} else {
				rec.Scope, rec.Pages, rec.TextPages = "changed", ranges(sel.pages, total), ranges(sel.text, total)
			}
		}
		scoped, full := sel != nil, sel == nil || rc.CheckScope == "both"
		// Each check runs scoped, full or (with "both") both. With "changed",
		// a check whose selection is too large for scoping to pay runs full.
		var sc scopedChecks
		if scoped {
			sc = scopedChecks{placeholders: true, folios: true, structure: true}
			if rc.CheckScope == "changed" {
				rec.FullChecks = sc.cap(len(sel.text), len(sel.pages), total)
			}
		}
		fc := scopedChecks{placeholders: full || !sc.placeholders, folios: full || !sc.folios, structure: full || !sc.structure}
		var sUnresolved string
		var sUnresolvedErr, sFolioErr, sTagErr error
		var sTags *TagReport
		var wg sync.WaitGroup
		var pdfErr, folioErr, tagErr, leakErr error
		var tags *TagReport
		var leak string
		run := func(key string, f func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				f()
				a.step(key)
			}()
		}
		run("check", func() { pdfErr = checkPDF(a.partial) })
		var unresolved string
		var unresolvedErr error
		if fc.placeholders {
			run("placeholders", func() { unresolved, unresolvedErr = unresolvedReferences(a.partial, allowedUnresolved) })
		}
		if fc.folios {
			run("folios", func() { folioErr = checkPrintedFolios(a.partial, a.sheetPDF, total, stamped) })
		}
		if fc.structure {
			run("structure", func() { tags, tagErr = CheckTags(a.partial) })
		}
		if sc.placeholders {
			run("placeholders_changed", func() {
				sUnresolved, sUnresolvedErr = unresolvedReferencesIn(a.partial, ranges(sel.text, total), sel.allowed)
			})
		}
		if sc.folios {
			run("folios_changed", func() { sFolioErr = checkPrintedFoliosIn(a.partial, a.sheetPDF, total, stamped, sel.pages) })
		}
		if sc.structure {
			run("structure_changed", func() { sTags, sTagErr = checkTags(a.partial, zeroBased(sel.pages)) })
		}
		if aset != nil {
			run("sentinel_scan", func() { leak, leakErr = sentinelLeak(a.partial, aset.roles.SentinelColors()) })
		}
		wg.Wait()
		if pdfErr != nil {
			return fmt.Errorf("assembly %s: %w", name, pdfErr)
		}
		if sTagErr != nil {
			return sTagErr
		}
		if sUnresolvedErr != nil {
			return sUnresolvedErr
		}
		if scoped && full {
			// Both ran: the scoped outcome must equal the full one.
			agreed := tagErr == nil && (unresolved == "") == (sUnresolved == "") && (folioErr == nil) == (sFolioErr == nil) &&
				tags != nil && sTags != nil && tags.Passed == sTags.Passed
			rec.Agreed = &agreed
			if !agreed {
				a.fail("check_scope", fmt.Errorf("check_scope: %s: scoped checks disagree with the full checks", name))
			} else {
				a.gates["check_scope"] = "passed"
			}
		}
		// Without "both", a check that ran scoped only gives the outcome.
		if sc.placeholders && !fc.placeholders {
			unresolved = sUnresolved
		}
		if sc.folios && !fc.folios {
			folioErr = sFolioErr
		}
		if sc.structure && !fc.structure {
			tags = sTags
		}
		scopeMu.Lock()
		m.CheckScopes = append(m.CheckScopes, rec)
		scopeMu.Unlock()
		if tagErr != nil {
			return tagErr
		}
		if leakErr != nil {
			return leakErr
		}
		if unresolvedErr != nil {
			return unresolvedErr
		}
		// Every check ran: record each outcome, and the first failure in
		// order as the appearance's.
		a.tags = tags
		if unresolved != "" {
			a.fail("placeholders", fmt.Errorf("placeholders: %s: %s", name, unresolved))
		} else {
			a.gates["placeholders"] = "passed"
		}
		if folioErr != nil {
			a.fail("folios", fmt.Errorf("folios: %s: %w", name, folioErr))
		} else {
			a.gates["folios"] = "passed"
		}
		if !tags.Passed {
			a.fail("structure", fmt.Errorf("structure check failed (%s): %v", name, tags.Findings))
		} else {
			a.gates["structure"] = "passed"
		}
		if aset != nil {
			// Every appearance prints from a sentinel layout: no sentinel
			// colour may reach the assembled output.
			if leak != "" {
				a.fail("sentinel_scan", fmt.Errorf("sentinel_scan: %s: %s", name, leak))
			} else {
				a.gates["sentinel_scan"] = "passed"
			}
		}
		return nil
	}
	// The primary first; once its assembly exists, its checks and every
	// derived appearance (assembled reusing the first full assembly it
	// matches, then checked) run concurrently, each appearance holding one
	// of render.assembly_workers slots from its assembly to its last check.
	built := make([]*assembled, len(names))
	errs := make([]error, len(names))
	slots := newAssemblySlots(rc.AssemblyWorkers, rc.MemorySensitive, nil)
	slots.admitAt, _ = cache.ParseAdmitAt(rc.MemoryAdmitAt)
	slots.logs = logs
	defer func() { m.MemoryAdmissionWaitSeconds += slots.waited.Seconds() }()
	if errs[0] = slots.acquire(ctx); errs[0] == nil {
		built[0], errs[0] = buildOne(0)
		if errs[0] != nil {
			slots.release()
		}
	}
	if errs[0] == nil {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer slots.release()
			errs[0] = checkOne(0, built[0])
		}()
		for ai := 1; ai < len(names); ai++ {
			wg.Add(1)
			go func(ai int) {
				defer wg.Done()
				if errs[ai] = slots.acquire(ctx); errs[ai] != nil {
					return
				}
				defer slots.release()
				if built[ai], errs[ai] = buildOne(ai); errs[ai] == nil {
					errs[ai] = checkOne(ai, built[ai])
				}
			}(ai)
		}
		wg.Wait()
	}
	defer func() {
		matches, _ := filepath.Glob(filepath.Join(cacheDir, ".assemble-*"))
		for _, d := range matches {
			_ = os.RemoveAll(d)
		}
	}()
	partials := make([]string, len(names))
	for ai := range names {
		partials[ai] = outs[ai] + ".partial"
	}
	failed, err := settleAssemblies(built, errs)
	if err != nil {
		_ = publishOutputs(partials, outs, err)
		return nil, err
	}
	for _, name := range names {
		for i := 0; i < count; i++ {
			used[filepath.Base(graphPath(pick(finals[i], name).pdf))] = true
		}
	}
	sort.Slice(m.CheckScopes, func(i, j int) bool { return m.CheckScopes[i].Appearance < m.CheckScopes[j].Appearance })
	for ai, a := range built {
		used[filepath.Base(a.sheet.PDF)] = true
		used[filepath.Base(artifactsPath(a.sheet.PDF))] = true
		if ai == 0 {
			m.FolioSheet, m.Assembly, m.Tagging = a.sheet, a.assembly, a.tags
		}
		if aset != nil {
			m.Appearances = append(m.Appearances, AppearanceRecord{Name: names[ai], Output: outs[ai], FolioSheetSHA256: a.sheet.PDFSHA256,
				FolioSheetChunks: a.sheet.Chunks, FolioChunkPages: a.sheet.ChunkPages, Pages: total, Gates: a.gates, Assembly: a.method, Seconds: a.seconds})
		} else {
			for k, v := range a.seconds {
				m.Seconds["assemble_"+k] = v
			}
		}
	}
	lap("assemble")
	if aset == nil {
		for k, v := range built[0].gates {
			m.Gates[k] = v // Every check's outcome, passed or failed.
		}
	}
	if failed >= 0 {
		// One failed check fails the build: no appearance's output is
		// published, including derived ones assembled before it failed.
		a := built[failed]
		m.Gates[a.failedGate] = "failed: " + a.failed.Error()
		if err := publishOutputs(partials, outs, a.failed); err != nil {
			return nil, err
		}
		return m, finish(a.failed)
	}
	m.Gates["folios"], m.Gates["structure"] = "passed", "passed"
	if err := publishOutputs(partials, outs, nil); err != nil {
		return nil, err
	}
	for ai := range names {
		if aset != nil {
			m.Appearances[ai].OutputSHA256, _ = fileSHA(outs[ai])
		}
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

// fallback renders the edition as one document (each appearance's edition,
// with appearances) and records why.
func fallback(ctx context.Context, session *renderSession, rc RenderConfig, entry string, c *Config, aset *appearanceSet,
	manifestPath string, m *Manifest, timeout time.Duration) (*Manifest, error) {
	entries, outputs := []string{entry}, []string{c.Path(rc.Output)}
	if aset != nil {
		entries, outputs = nil, aset.outputs
		for _, name := range aset.names {
			for _, a := range c.Appearances.Appearances {
				if a.Name == name {
					entries = append(entries, c.Path(a.Entry))
				}
			}
		}
	}
	for k := range entries {
		b, _, done, err := session.acquire()
		if err != nil {
			return nil, err
		}
		// In book mode on the edition's own port, as the monolithic CLI renders it.
		res, err := driver.Render(ctx, b, driver.Options{Entry: entries[k], Port: rc.Port, ViewerLib: rc.ViewerLib, Timeout: timeout})
		done()
		if err != nil {
			return nil, fmt.Errorf("fallback render: %w", err)
		}
		if err := driver.WriteFile(outputs[k], res.PDF); err != nil {
			return nil, err
		}
		sum, _ := fileSHA(outputs[k])
		if k == 0 {
			m.OutputSHA256 = sum
		}
		if aset != nil {
			m.Appearances = append(m.Appearances, AppearanceRecord{Name: aset.names[k], Output: outputs[k], OutputSHA256: sum,
				Gates: map[string]string{"reconcile": "fallback"}})
		}
	}
	m.Gates["reconcile"] = "fallback"
	m.Passed = true
	session.record(m)
	return m, writeManifest(manifestPath, m, nil)
}

// checkPrintedFolios checks every folio by position. The folio sheet's
// page p holds one word, p, in the folio margin box: that word's box is the
// folio region. On every stamped page the output must show exactly one word
// in that region, equal to the page number and at the sheet's position; on
// every page whose folio the edition suppresses, the region must be empty.
func checkPrintedFolios(pdf, sheet string, pages int, stamped []int) error {
	return checkPrintedFoliosIn(pdf, sheet, pages, stamped, nil)
}

// checkPrintedFoliosIn is checkPrintedFolios on the selected pages (1-based;
// nil: every page).
func checkPrintedFoliosIn(pdf, sheet string, pages int, stamped []int, only map[int]bool) error {
	rs := []PageRange{{First: 1, Last: pages}}
	if only != nil {
		rs = ranges(only, pages)
	}
	isStamped := map[int]bool{}
	for _, p := range stamped {
		isStamped[p] = true
	}
	for _, r := range rs {
		n := r.Last - r.First + 1
		want, err := bboxWordsIn(sheet, r.First, r.Last)
		if err != nil {
			return err
		}
		got, err := bboxWordsIn(pdf, r.First, r.Last)
		if err != nil {
			return err
		}
		if len(want) < n || len(got) < n {
			return fmt.Errorf("extracted %d sheet and %d output pages of pages %d to %d", len(want), len(got), r.First, r.Last)
		}
		for page := r.First; page <= r.Last; page++ {
			folio := want[page-r.First]
			if len(folio) != 1 || folio[0].text != strconv.Itoa(page) {
				return fmt.Errorf("folio sheet page %d does not hold exactly its number", page)
			}
			region := folio[0]
			var inside []bboxWord
			for _, w := range got[page-r.First] {
				if w.overlaps(region) {
					inside = append(inside, w)
				}
			}
			if !isStamped[page] {
				if len(inside) > 0 {
					return fmt.Errorf("page %d suppresses its folio but shows %q in the folio region", page, inside[0].text)
				}
				continue
			}
			if len(inside) != 1 || inside[0].text != region.text || !inside[0].near(region, 0.5) {
				var words []string
				for _, w := range inside {
					words = append(words, w.text)
				}
				return fmt.Errorf("page %d shows %q in its folio region, expected exactly %q at the folio position", page, words, region.text)
			}
		}
	}
	return nil
}

// bboxWord is one word of pdftotext -bbox output, in points.
type bboxWord struct {
	text                   string
	xMin, yMin, xMax, yMax float64
}

func (w bboxWord) overlaps(r bboxWord) bool {
	return w.xMin < r.xMax && r.xMin < w.xMax && w.yMin < r.yMax && r.yMin < w.yMax
}

func (w bboxWord) near(r bboxWord, tol float64) bool {
	d := func(a, b float64) bool { return a-b <= tol && b-a <= tol }
	return d(w.xMin, r.xMin) && d(w.yMin, r.yMin) && d(w.xMax, r.xMax) && d(w.yMax, r.yMax)
}

var (
	bboxPage   = regexp.MustCompile(`<page\b`)
	bboxWordRe = regexp.MustCompile(`<word xMin="([0-9.]+)" yMin="([0-9.]+)" xMax="([0-9.]+)" yMax="([0-9.]+)">([^<]*)</word>`)
)

// bboxWords returns the words of the first pages of a PDF with their boxes.
func bboxWords(pdf string, pages int) ([][]bboxWord, error) { return bboxWordsIn(pdf, 1, pages) }

// bboxWordsIn returns the words of pages first to last of a PDF with their
// boxes, one slice per page.
func bboxWordsIn(pdf string, first, last int) ([][]bboxWord, error) {
	out, err := exec.Command("pdftotext", "-bbox", "-f", strconv.Itoa(first), "-l", strconv.Itoa(last), pdf, "-").Output()
	if err != nil {
		return nil, fmt.Errorf("pdftotext -bbox %s: %w", pdf, err)
	}
	text := string(out)
	starts := bboxPage.FindAllStringIndex(text, -1)
	result := make([][]bboxWord, len(starts))
	for i, st := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		for _, m := range bboxWordRe.FindAllStringSubmatch(text[st[0]:end], -1) {
			var v [4]float64
			for k := range v {
				v[k], _ = strconv.ParseFloat(m[k+1], 64)
			}
			result[i] = append(result[i], bboxWord{text: html.UnescapeString(m[5]), xMin: v[0], yMin: v[1], xMax: v[2], yMax: v[3]})
		}
	}
	return result, nil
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
	if m.CheckScope == "changed" {
		add("the render's checks were scoped to the pages changed since the previous build (render.check_scope changed, a draft); verify a full build")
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
	if c.Appearances != nil {
		if len(m.Appearances) != len(c.Appearances.Appearances) {
			add("manifest records %d appearances, the configuration %d", len(m.Appearances), len(c.Appearances.Appearances))
		}
		for _, a := range m.Appearances {
			digest("output "+a.Name, a.Output, a.OutputSHA256)
		}
		// The sentinel scan again, on the outputs as they are now (fail closed).
		if m.Fallback == "" {
			if set, err := loadAppearances(c); err != nil {
				add("role contract: %v", err)
			} else {
				for _, a := range m.Appearances {
					if a.Gates["sentinel_scan"] != "passed" {
						add("appearance %s: gate sentinel_scan: %q", a.Name, a.Gates["sentinel_scan"])
					}
					if leak, err := sentinelLeak(a.Output, set.roles.SentinelColors()); err != nil {
						add("appearance %s: sentinel scan: %v", a.Name, err)
					} else if leak != "" {
						add("appearance %s: %s", a.Name, leak)
					}
				}
			}
		}
	}
	if c.Render != nil {
		if c.Appearances == nil {
			digest("output", c.Path(c.Render.Output), m.OutputSHA256)
		}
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
		// Unresolved page references again, on the outputs as they are now.
		if source, err := os.ReadFile(c.Path(c.Entry)); err != nil {
			add("edition: %v", err)
		} else {
			allowed := strings.Count(html.UnescapeString(anyTag.ReplaceAllString(string(source), "")), "??")
			outputs := []string{}
			if c.Appearances != nil {
				for _, a := range m.Appearances {
					outputs = append(outputs, a.Output)
				}
			} else if c.Render != nil {
				outputs = append(outputs, c.Path(c.Render.Output))
			}
			for _, o := range outputs {
				if msg, err := unresolvedReferences(o, allowed); err != nil {
					add("placeholders: %v", err)
				} else if msg != "" {
					add("%s: %s", o, msg)
				}
			}
		}
	} else if m.Gates["contract"] != "passed" || m.Gates["reconcile"] != "fallback" {
		add("fallback recorded without its gates")
	}
	r.Passed = len(r.Findings) == 0
	return r, nil
}

// unresolvedReferences reports when a PDF's text contains the renderer's
// unresolved page reference ("??") more often than allowed.
func unresolvedReferences(pdf string, allowed int) (string, error) {
	out, err := exec.Command("pdftotext", "-q", pdf, "-").Output()
	if err != nil {
		return "", fmt.Errorf("pdftotext %s: %w", pdf, err)
	}
	if n := strings.Count(string(out), "??"); n > allowed {
		return fmt.Sprintf("%d unresolved page references (\"??\") where the edition's text has %d", n, allowed), nil
	}
	return "", nil
}

// inspectWorkers bounds concurrent unit PDF reads: the CPU count, at most 8.
func inspectWorkers() int {
	return min(runtime.NumCPU(), 8)
}
