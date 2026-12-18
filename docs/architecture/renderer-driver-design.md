# Renderer driver: the Vivliostyle viewer without the CLI (design)

**Status:** design approved; implemented in `internal/driver` as a research
preview, used by `bibliomatics appearances` with `renderer.driver: "driver"`
and by `bibliomatics units render` (see [rendering](../guides/rendering.md)).
Not accepted for release; the licensing review below is pending. It builds on [geometry reuse](geometry-reuse-design.md)
(`bibliomatics appearances`, PL4) and [incremental layout units](incremental-units-design.md)
(PL3). Source references are to the installed Vivliostyle CLI 11.6.1 and
puppeteer-core 25.10.0 distributions.

## Goal

Replace the in-memory rewrite of the Vivliostyle CLI with a `bibliomatics`
renderer driver that loads the **unmodified** Vivliostyle viewer in a
browser and talks to it only through the page: the viewer's URL parameters,
its documented global (`window.coreViewer`) and the DOM it produces. Two
reasons:

* **Licensing.** The driver path modifies no Vivliostyle code and ships
  none: it serves the consumer's installed viewer unmodified, and its page
  scripts and PDF post-processing are `bibliomatics`' own implementation,
  expressed in terms of the viewer's public API, the Chrome DevTools Protocol
  and ISO 32000-1. The AGPL derivative-work question raised by the rewrite
  hook does not arise in that form (see the engineering note below; a real
  review is still needed).
* **Speed.** One long-lived browser lays out many documents. Each render
  stops paying for a Node process, the CLI's module load and its own browser
  launch. That is most of the measured per-unit floor of incremental units,
  and it removes the per-launch stall of headless Microsoft Edge on macOS.

The driver must produce the same PDFs as the CLI under the equivalence rules
below, or list each difference and why it is acceptable.

## What the CLI does today

Read from `@vivliostyle/cli` 11.6.1 `dist/` and `puppeteer-core` 25.10.0.

**Input mode.** `vivliostyle build book.html` is the **webbook** mode
(`resolve-*.js`, `resolveSingleInputConfig`): the workspace is the HTML
file's directory, served unmodified by `sirv` under the base path
`/vivliostyle`, so the document URL is `http://localhost:PORT/vivliostyle/book.html`.
A configuration file with entries (`-c vivliostyle.config.json`, used by the
PL2 and PL3 unit prototypes) is the **webpub** mode: the CLI generates a
publication manifest and re-serializes every HTML entry through jsdom with
theme links and a title (`compile-*.js`, `transformManuscript`,
`processManuscriptHtml`). The driver supports the webbook mode only (see
"Units" for what that means for unit renders).

**Server and URLs.** A Vite dev server on `localhost:PORT` (default 13000)
serves the document under `/vivliostyle/` and the viewer's `lib/` directory
under `/__vivliostyle-viewer/`. The viewer's `index.html` is served with one
added `<script type="module">` for Vite's hot-reload client, which does
nothing in a build. The renderer names every PDF destination after the
document URL (`viv-id-` plus the escaped URL and fragment), so **the port and
path are part of the output**.

**Viewer parameters** (`getViewerParams`): `#src=<document URL>&bookMode=true&renderAllPages=true`,
plus `style`, `userStyle` and an `@page` data URL when size, crop marks,
bleed, crop offset or CSS options are given, and `cmykReserveMap` for CMYK
output.

**Browser launch** (`launchBrowser`, puppeteer `ChromeLauncher.defaultArgs`):
puppeteer's default arguments plus the CLI's (`--disable-field-trial-config`,
`--disable-back-forward-cache`, a `--disable-features` list including
`PaintHolding` and `RenderDocument`, `--hide-scrollbars`,
`--force-device-scale-factor=1`, `--disable-web-security`, `--lang=en`,
`--no-startup-window` and others), a fresh profile directory, headless, and
`LANG=en.UTF-8`. One page with viewport 800 by 600.

**Waiting for typesetting.** Network idle, then `window.coreViewer` exists,
then `coreViewer.readyState === "complete"` (polled every second). A console
error from `vivliostyle-viewer.js` fails the build; a non-2xx response is
logged as an error.

**Extraction before printing.**

* Metadata: `coreViewer.getMetadata()`.
* Table of contents: `coreViewer.showTOC(true)`, wait for the `done` event
  with `a === "toc"`, `coreViewer.getTOC()`, `showTOC(false)`.
* Page sizes: for each page container, its style width and height and the
  bleed box offset and padding (converted from px to pt by 0.75).
* The viewer core version from the settings menu text, and the browser
  version string.

**Printing** (`page.pdf` to CDP `Page.printToPDF`): margins 0,
`printBackground: true`, `tagged: true` (`generateTaggedPDF`),
`preferCSSPageSize: true`, `generateDocumentOutline: false`, scale 1, no
header or footer, `transferMode: ReturnAsStream`. puppeteer first waits for
`document.fonts.ready` in an isolated world.

**Post-processing** (`postProcessPDF`, with the AGPL-licensed `mupdf`
package):

* page boxes: if there is exactly one more PDF page than page containers,
  delete the last page; then set each page's MediaBox, BleedBox and TrimBox
  from the page size data;
* metadata: Info `Title`, `Author`, `Subject`, `Keywords` from the viewer
  metadata, `Creator` as `Vivliostyle (Vivliostyle.js <core>; <browser>)`,
  `CreationDate` only if the metadata has a date, catalog `Lang`, and
  `ViewerPreferences /Direction /R2L` for right-to-left;
* outline: one outline item per TOC entry, `Dest` naming the destination,
  with `Count`, `First`, `Last`, `Prev`, `Next` and `Parent`;
* a minimum PDF version (1.2 to 1.4 depending on what was set);
* the whole file is rewritten (`saveToBuffer("compress")`);
* CMYK conversion, image replacement, PDF/X labelling and press-ready
  preflight run only when configured.

## What the driver reimplements, and where

| CLI step | Driver | Where |
| --- | --- | --- |
| Vite server for the document and viewer | A static HTTP server: `/vivliostyle/` from the document directory, `/__vivliostyle-viewer/` from the installed viewer's `lib/` (unmodified files; no hot-reload script) | Go `net/http` |
| Browser launch and CDP | Launch the pinned browser with the CLI's exact argument list (pinned per renderer table entry), CDP over `--remote-debugging-pipe` (NUL-delimited JSON on file descriptors 3 and 4, no WebSocket needed) | Go `os/exec`, `encoding/json` |
| Viewport, navigation, waits | `Emulation.setDeviceMetricsOverride` as puppeteer sets 800 by 600, `Page.navigate` to the viewer URL, poll `coreViewer.readyState`, fail on viewer console errors and non-2xx responses | Go |
| Metadata, TOC, page sizes, versions | The viewer's documented API (`getMetadata()`; `showTOC()`, its `done` event and `getTOC()`) and the page containers' inline sizes, read by short scripts; CSS px are converted to pt in Go | Our own Apache-licensed JS, evaluated with `Runtime.evaluate` in the page's main world |
| Font wait and print | `document.fonts.ready` (in the page's main world), then `Page.printToPDF` with exactly puppeteer's parameters, read with `IO.read` | Go |
| Page boxes, metadata, outline, version, the whole-file save | The same changes (Info, catalog `Lang`, `Outlines`, `ViewerPreferences`, page boxes, a Pages node without a dropped trailing page, outline items), then the whole file written anew in the form observed in the reference output: every real number held in single precision and written as the shortest decimal prefix of its upper rounding boundary that stays inside the rounding interval (D2 found that this formatting changes text extraction), stream data copied unchanged | Go, standard library (a strict reader for the browser's classic cross-reference PDFs; anything else is refused) |
| CMYK, image replacement, PDF/X, press-ready | Not supported; a configuration asking for them is refused | |
| Markdown, EPUB, webpub manifests, themes, Docker mode, preview server | Not supported; out of scope | |
| PL4 hook checks (fingerprint, transforms, lanes, residue, image load) | Ported from the hook into the driver's own JS; like every driver script they run in the page's main world, and the geometry scripts use only the DOM | Our own JS |

Node is no longer needed to render.

## Licensing (engineering note, not legal advice)

| Component | License | Rewrite hook (today) | Driver |
| --- | --- | --- | --- |
| Vivliostyle CLI | AGPL-3.0 | Loaded, and a build chunk rewritten in memory by our loader, which we ship | Not used |
| Vivliostyle Core and Viewer | AGPL-3.0 | Loaded unmodified by the CLI | Loaded unmodified from the consumer's installation into the browser, served as is |
| `mupdf` (post-processing) | AGPL-3.0 | Called by the CLI | Not used; post-processing is our own Go code |
| Chrome for Testing | BSD and others | Launched | Launched |
| Our hook, loader, driver scripts and Go code | Apache-2.0 | Shipped | Shipped |

Why the driver should avoid distributing a modified AGPL work: the driver
path ships no Vivliostyle code, modified or not; the consumer installs the
viewer themselves. The driver's page scripts and its PDF post-processing
are its own implementation, expressed in terms of the viewer's public API
declarations, CDP and ISO 32000-1 (outlines 12.3.3, the document information
dictionary 14.3.3, page boundaries 14.11.2); the CLI is the reference for
the output they must reproduce. The viewer runs as published, through its
intended interface (URL parameters, the `coreViewer` global the viewer
itself exposes, and the DOM it renders), much as a user's browser would. The appearance transform
changes the rendered DOM, which is the viewer's output, not its program.

Still needs a real review:

* whether scripts evaluated in the viewer page's main JavaScript world
  (`Runtime.evaluate` without a context ID) form a combination with the
  viewer: those that call `coreViewer` (readiness, metadata and TOC) and
  those that only read or change the DOM it rendered (page sizes, geometry
  fingerprints and appearance transforms). None runs in an isolated world;
* whether AGPL-3.0 section 13 (remote network interaction) applies to a
  viewer served on loopback to a browser started by the same user, and what
  a consumer who runs `bibliomatics` as a service must offer;
* the notices `bibliomatics` should print or document for a third-party AGPL
  program it drives but does not ship.

## Equivalence plan

The driver is accepted only if, on the synthetic fixture at 16, 100, 500 and
full scale (2,021 pages, 48 chapters), for the five color-only appearances
and the theme-image variants, each driver PDF compared with a CLI PDF of the
same input on the same port passes:

* `pdf-compare --mode edition` (exit 0);
* the logical anchor comparison;
* a full-page color raster of every page (0 differing pages);
* a **semantic object comparison**: both files read as qpdf JSON object
  graphs, compared from the trailer by reachability rather than by object
  number, streams compared decoded, numbers compared numerically.

Masking set (each must be justified when it is used):

* `CreationDate` and `ModDate` written by the browser;
* the trailer `/ID`;
* structure element `/ID` strings (`node` numbers from the browser's DOM)
  and, as a consequence, the order of the structure `IDTree`'s names, which
  are sorted by those IDs. The comparison pairs structure elements through
  the structure tree and then requires both `IDTree`s to name the same
  paired elements. The renderer assigns node numbers lazily, so their order
  can differ between two runs (seen on macOS at 109 pages, run 50269871358:
  two table header cells numbered first by the driver; the structure trees
  were otherwise identical);
* object order, cross-reference layout and file size (the driver's save
  is not byte-identical to mupdf's);
* the encoding of streams the CLI re-compressed (compare decoded data).

D0 and D2 results (runs 50247444857, 50247660616, 50247664070, 50251466609):
the trailer `/ID` and stream encodings needed no mask, and the Creator
string matched byte for byte. A real-number tolerance was needed while the
driver kept the browser's numbers, and it hid a real difference: a Type 3
font matrix of 2^-11 written `.00048828125` by the browser and
`.00048828127` by mupdf changed Poppler's duplicate-glyph handling under
stroked text. With that formatting matched from the observed output (all
462 reals of the 515-page CLI output) the tolerance is gone; only dates and structure node
IDs are masked.

Anything else that differs fails. Expected differences to confirm or remove:

* the hot-reload script the CLI injects into the viewer page. It should
  change nothing; if the PDF differs, serve the same tag (it is not
  Vivliostyle code);
* puppeteer protocol calls the driver does not make (lifecycle and network
  domains). They should not affect layout; the raster and object
  comparisons decide.

The CLI path stays the reference until this passes; afterwards a periodic
CLI control per renderer version keeps checking it.

## Appearances on the driver

The driver owns the page, so the geometry fingerprint, transforms, residue
and image checks, restore and lanes run directly instead of through
rewritten CLI call sites. Lanes become ordinary tabs in the same browser
laying out the same URL. The appearance contract, gates and manifest do not
change; the manifest records the driver version instead of the CLI chunk.

## Units on the driver

* **One persistent browser per build**, one tab per unit in flight. A tab is
  reused by navigating to the next unit's viewer URL; a full navigation
  resets the viewer state. Tabs are closed if they exceed a page or memory
  budget.
* **Webbook entries.** Each unit is served as a single HTML document (the
  units already are), not as a webpub manifest. Unit PDFs then differ from
  the prototype's CLI webpub renders, so units are re-proved against the
  monolithic control with the existing unit gates, not against CLI unit
  PDFs.
* **Stable ports.** One HTTP server on one declared port serves every unit
  under `/vivliostyle/`, with unique file names. Destination names stay
  comparable across runs and workers; the per-unit port in the PL3 cache key
  becomes the build's port.
* **Process ownership via the #49 scheduler.** The browser is one resource
  owned by the build, with its process group recorded and stopped on
  cancellation, timeout or abort. Unit renders become tab jobs in a resource
  class whose limit is the number of concurrent tabs.
* **Memory admission.** Tabs are admitted against a memory budget derived
  from measured peak memory per laid-out page (to be measured); the
  scheduler's pressure policy applies as for unit processes today.
* **Appearances per unit.** Each unit tab prints every derivable appearance
  (the planned derived unit PDFs), with derived outputs bound to the primary
  unit PDF digest and the appearance set digest.

## Failure contract

A render's deadline (`Options.Timeout`) bounds every browser command, but a
render never waits for it when the work cannot finish: if the tab's
renderer crashes or the tab detaches (`Inspector.targetCrashed`,
`Target.targetCrashed`, `Target.detachedFromTarget`), or the browser exits
or its pipe closes, every pending wait is cancelled at once and `Render`
returns a `*CrashError` naming the stage (target, navigate, layout,
extract, print or appearances) with the browser's last output, which holds
Chrome's crash line (for example `Received signal 11 SEGV_MAPERR`). The tab
is closed with a bounded wait; other renders on the same browser continue
while the browser runs. There are no automatic retries; callers decide.

Layout is complete, and a print may start, only when `coreViewer.readyState`
is `complete` and the viewer application's `<body>` reports
`data-vivliostyle-viewer-status="complete"` without `aria-busy="true"`.
The viewer updates those attributes through an observable that notifies
100 ms after changes stop, so they can trail `readyState`; a body printed
while still `aria-busy` is tagged as an extra `/NonStruct` level. The CLI
polls once a second and so always saw the settled body. The driver waits
for that condition (polling, on the render's deadline) after layout and
before every print, the per-appearance prints of a set included, and
fails with a `*ViewerStatusError` naming the status it was stuck at.

## Browser and renderer pinning

* The driver drives **Chrome for Testing** at a pinned version. Other
  browsers (Edge, system Chrome) are refused unless a table entry lists them.
* A compiled **renderer table** lists supported combinations: viewer and core
  version, digests of the viewer's `lib/index.html` and
  `lib/js/vivliostyle-viewer.js`, the browser version, and the exact browser
  argument list that matches the CLI version used as the reference.
* An unknown viewer version, digest or browser version is refused, with
  fallback to the CLI path while it exists.
* Adding a version means re-running the equivalence plan against the CLI on
  that version and adding one table entry.

## Migration path

1. **D0, spike.** The driver renders the monolithic fixture; the semantic
   object comparison is built and run against the CLI at 16 pages.
2. **D1, equivalence.** Full plan at 16, 100, 500 and full scale, light and
   dark; every difference removed or justified in this note.
3. **D2, appearances.** `renderer.driver` selects the driver or the CLI hook
   in `appearances` configuration; acceptance runs both. The role-based
   sentinel transform (below) ships on the driver only, with its own
   fixture themes.
4. **D3, units.** Units render on the driver, proved against monolithic
   controls; incremental timings measured again.
5. **D4, retire the hook.** After acceptance and maintainer approval, the CLI
   rewrite hook and its loader are removed; the CLI stays only as the
   equivalence reference in research workflows.

## Estimated savings

Measured inputs: CLI process start and module load about 1.3 s per render
(0.74 s process start and 0.6 s CLI setup in the PL3 profile), viewer fixed
cost about 1 s, headless Edge stalls of 20 to 50 s per page open on macOS.

| Case | Today | With the driver (estimate) |
| --- | --- | --- |
| One monolithic render | layout + print + about 1.3 s startup | layout + print + one browser launch shared by everything in the build |
| Five appearances (PL4) | one render | unchanged, minus about 1.3 s |
| Unit render floor | about 2.6 s per unit | about 1 s per unit (viewer only); less if a reused tab keeps the viewer's compiled code warm (to be measured) |
| 14-unit empty cache at 2,021 pages, two workers (110 s measured) | 14 x 2.6 s of floor | saves about 14 x 1.3 s / 2 workers, about 9 s |
| 62-unit chapter split at 515 pages | floor dominated; slower than 14 units | saves about 62 x 1.3 s / 2, about 40 s; may make small units viable |
| Local preview with headless Edge on macOS | 20 to 50 s per render | paid once per build, or never with Chrome for Testing |

These are estimates from measured components, not measurements of the
driver. D0 and D1 record the real figures.

## Role-based appearances: a sentinel palette

The value-based contract of `appearances` v1 maps each primary color to one
derived color. Real theme stylesheets break it in five ways (reproduced here
with synthetic examples only):

1. **Scoped paint custom properties.** A content-mode box declares
   `.note { --box-bg: #eef3f8; }` instead of `:root`.
2. **Paint inside a shorthand that v1 treats as layout.** `h1 { -webkit-text-stroke: 0.4px var(--heading-stroke); }`.
3. **Color functions.** `tr:nth-child(even) td { background: color-mix(in srgb, var(--canvas) 85%, var(--text)); }`.
4. **Non-color theme values.** `:root { color-scheme: dark; --diagram-weight: 1.5; }`, with the number
   consumed by inline diagrams (`stroke-width: var(--diagram-weight)`).
5. **Palette collisions.** One theme uses one value for two roles another
   theme separates (`--canvas` and `--box-bg` both `#ffffff` in one theme,
   different in another), so no value-to-value map exists from any primary.

The fix is to stop deriving from a real theme. The driver lays the
publication out once with a **sentinel theme**, in which every paint role
has its own unique value, and derives **every** appearance, the primary
included, by mapping each sentinel to that theme's value for the same role.

### Roles

A role is one place where a theme supplies a paint value, identified by its
position in the stylesheets (sheet, rule, declaration and property, after the
selector and at-rule context), never by its value:

* **custom property roles:** every declaration of a custom property, at the
  root or on any selector (the `.note` declaration of `--box-bg` and the
  `:root` declaration are two roles);
* **literal roles:** every literal paint value in a declaration, one role per
  value token (the color of `border: 1px solid #ccc`, each color of a
  multi-layer `box-shadow`, the color of `-webkit-text-stroke`).

Kinds:

* **color roles**, whose value is a color the contract can evaluate exactly
  (hex, `rgb()`, `hsl()`, named colors, `transparent`, and `color-mix(in srgb ...)`
  and `color-mix(in srgb-linear ...)` of evaluable colors with explicit or
  default percentages). `light-dark()`, `currentColor` inside a function,
  relative color syntax, `lab()`, `oklch()` and other spaces are refused until
  each has an exact evaluator and equivalence evidence;
* **numeric paint roles**, whose consumers are all paint properties (below)
  and whose value is a number or length, for example `--diagram-weight`
  consumed only by `stroke-width` in inline SVG;
* **color-scheme**, under the evidence rule below.

A custom property's kind is decided by its consumers, computed transitively
through `var()`: if every consumer is a paint property it is a paint role;
if any consumer is not, it is layout and must be equal in every theme.

**Paint properties** (extended): `color`, `background-color`, the four border
colors, `outline-color`, `text-decoration-color`, `text-emphasis-color`,
`column-rule-color`, `caret-color`, `fill`, `stroke`, `stop-color`,
`flood-color`, `lighting-color`, `-webkit-text-stroke-color`,
`-webkit-text-fill-color`, the color tokens of `box-shadow` and
`text-shadow`, and for numeric roles `opacity`, `fill-opacity`,
`stroke-opacity`, `stop-opacity` and `stroke-width` on SVG elements inside an
inline `<svg>` with explicit width, height and viewBox. In shorthands
(`border*`, `outline`, `column-rule`, `text-decoration`, `background`,
`-webkit-text-stroke`, shadows) only the color tokens are paint; every other
token, including stroke width and shadow offsets, must be equal across
themes. `accent-color`, `filter`, `backdrop-filter`, `mix-blend-mode` and
`background-image` are not paint here and must be equal.

### Extended static contract

Themes share geometry when, after root and scoped custom properties are
resolved per declaration site:

* the stylesheets have the **same structure**: the same rules in the same
  order, the same selectors, and the same declarations (same properties,
  including the same custom property declaration sites). Only role values
  may differ. A role present in one theme and absent in another is refused,
  because the cascade winner could then differ by element;
* every non-role token is byte-equal;
* every color role evaluates exactly in every theme, and every numeric role
  parses to a number with a unit the contract knows;
* the converted HTML is equal except for theme image sources (as in v1);
* `color-scheme` meets the evidence rule.

Value collisions between roles, inside one theme or across themes, are
allowed: roles are positions, not values.

### color-scheme

`color-scheme` changes the used value of system colors (`Canvas`,
`CanvasText` and others), the default page and form-control colors and
`light-dark()`. In Chrome it also changes form-control and scrollbar
rendering, whose metrics are not specified to be scheme-independent. It is
treated as a paint role only when all of these hold, and refused otherwise:

* the converted HTML has no form controls (`input`, `select`, `textarea`,
  `button`, `meter`, `progress`) and no `light-dark()` or system color appears
  in any stylesheet or inline style;
* every theme sets explicit `color` and `background-color` on the root, so
  no UA default color depends on the scheme;
* in the browser, applying each theme's `color-scheme` (with the rest of its
  transform) leaves the geometry fingerprint unchanged;
* the equivalence gate below passes for every theme that sets it.

Evidence to record per renderer version: the fingerprint results and the
separate-render comparisons of the fixture themes that set `color-scheme: dark`.

### Sentinel allocation

* **Order:** roles are numbered in stylesheet order (sheet, rule,
  declaration, token), so the same stylesheets always get the same sentinels.
* **Colors:** opaque 8-bit sRGB values drawn in order from a fixed sequence
  that skips any value already **forbidden**: every color literal in any
  theme stylesheet, in the HTML (inline `style` attributes, color
  attributes, inline SVG) and in SVG theme images; black, white, `transparent`
  and the browser's default link, visited and system colors. Raster image
  pixels cannot be in the DOM's paint values, so they are not enumerated.
* **Function results:** every color function with a sentinel argument is
  evaluated in Go. Every result must also be unique and unforbidden; on a
  collision the allocation retries with the next deterministic offset of the
  sequence, a bounded number of times, then refuses.
* **Numeric roles** get unique values in an unused range (for example
  `1.0001` to `1.9999` with four decimal places), checked against every
  numeric literal of the same property in the stylesheets and the HTML.
* **Layout:** the sentinel theme is each theme's stylesheet with every role
  value replaced by its sentinel. Its non-role text is identical to every
  theme's, so its geometry is theirs by construction; the fingerprint
  checks it.

### Browser-side transform and residue check

Which form reaches the laid-out DOM for a color function was decided by the
D0 inventory of the pinned viewer (Core 2.47.2, run 50246882281):
Vivliostyle resolves `var()` and writes `color-mix(in srgb, rgb(32, 64, 96) 85%, rgb(224, 192, 160))`
inline, so the browser evaluates the function itself (its computed value is
`color(srgb 0.238431 0.326275 0.414118)`, not an 8-bit color, so mapping
computed results would be inexact). `var()` inside `-webkit-text-stroke` and
scoped custom properties arrive as resolved `rgb()` longhands, and every
custom property is also copied into each element's inline style, so the
transform rewrites those declarations too and the residue check covers them.
The transform supports both forms; only the first occurs on this viewer:

* if the inline value keeps the function with sentinel arguments
  (`color-mix(in srgb, rgb(...) 85%, rgb(...))`), the transform replaces each
  sentinel argument with the theme's value for that role, and the browser
  evaluates the function exactly as it would in a separate render;
* if the inline value is already a computed color, the transform maps that
  computed sentinel result to the Go-evaluated theme result. Before any
  print, a **self-check** evaluates every sentinel and theme function result
  in the page (a probe element's computed style) and refuses if any differs
  from Go's value.

Per derived appearance, in every page:

1. replace every sentinel color and numeric sentinel in every inline paint
   value (longhands and the color tokens of shadows), page-context boxes
   included, with that theme's value for the role; set each theme's
   `color-scheme` where the theme declares it;
2. **refuse** if any inline paint value contains a color or number that is
   neither a known sentinel nor allowed fixed content (a value the transform
   cannot explain);
3. swap theme images (as in v1) and wait for them;
4. **residue check:** no computed paint value of any element in the printed
   page (including SVG `fill` and `stroke`, `-webkit-text-stroke-color`,
   shadows and `::marker`) may contain any sentinel color, sentinel function
   result or numeric sentinel;
5. geometry fingerprint equal to the sentinel layout's; print; restore from
   the undo log; restored fingerprint equal.

The sentinel layout itself is never printed or published.

### Equivalence gate

For every theme, the primary included, the derived PDF is compared with an
independent separate render of that theme (the CLI, or the driver rendering
the theme's own stylesheet directly) on the same port: edition comparison,
logical anchors, a full-page color raster of every page and the semantic
object comparison with the masking set above. Acceptance runs it at 16, 100,
500 and full scale on the fixture themes below, and periodically on one
rotating theme in production.

### Fixture themes for the five patterns

A synthetic `roles` theme family in the research fixture (an opt-in source
and stylesheet variant in the geometry harness, so the hosted baseline
sources stay byte-identical) adds admonition blocks, a striped table and an
inline SVG diagram to the generated book, and five themes:

| Theme | Pattern |
| --- | --- |
| `roles-light` | `:root` palette, `.admonitionblock { --box-bg; --box-rule }` scoped, `color-scheme: light` |
| `roles-dark` | same structure, dark values, `color-scheme: dark`, `-webkit-text-stroke: 0.4px var(--heading-stroke)` on headings |
| `roles-mix` | striped rows `color-mix(in srgb, var(--canvas) 85%, var(--text))`, shadows with theme colors |
| `roles-diagram` | `--diagram-weight` consumed only by `stroke-width` in the inline SVG, `--diagram-ink` color role |
| `roles-collide` | `--canvas` and `--box-bg` equal, `--text` equal to `--heading-stroke`, colliding with other themes' separate values |

Each must pass the equivalence gate against its own separate render, and the
contract must still refuse: a role declared in one theme only, a changed
stroke width, a `light-dark()` value, a form control with `color-scheme`, a
custom property consumed by `margin`, and a function the evaluator does not
support.

## Destination tops (Chrome printing behaviour)

Chrome writes a named destination's view as `[page /XYZ left top null]`,
with the top a whole CSS px: for a target whose top is t CSS px below its
page container's top, on page index K (0-based) of the printed document,

    top = B - 0.75 * floor(t + o_K)  pt

where B is the top of the document destination (the empty name) and o_K is
a per-page offset. Measured with injected probes (below) on Chrome for
Testing 152.0.7977.75 and 159.0.8154.112 with the viewer 2.47.2, identical
in the CLI 11.6.1 and the driver:

    o_K = 2^(floor(log2(K * P)) - 21) px   once K * P >= 4096 px

with P the paper height in CSS px: the viewer prints on
`@page {size: ...}` with the largest page height rounded up to whole points
(A5 prints on 596 pt, P = 794.67 px), not the page container's height
(793.70 px for A5; the two first disagree at K = 165, and the paper height
fits). Below 4096 px the offset is under the probe's resolution of 1/512 px.
So it is a staircase: 1/512 px from K * P = 4096, doubling at every power
of two (1/32 px at 65,536 px, about page 83 of an A5 edition; 1/16 px from
page 165; 1/8 px from page 330). It does not depend on the target's height
on its page (the same at t of about 60, 300 and 700 px), only on the page's
origin. t lies on the viewer's layout grid (1/512 px inside its 8x zoomed
pages) and each measured offset is in [o_K, o_K + 1/512), so
floor(t + o_K) is exact. `driver.DestinationOffset` returns o_K and
`driver.TargetTopsScript` measures t.

Consequences: the same page content printed at a different index can snap
to a different pixel when its target lies within o_K of a whole pixel. A
unit document printed on its own has a smaller page origin than the same
page in the edition, so its tops can be one px higher.

How it was measured: `examples/pagination/snap_probe.py`
(`.github/workflows/snap-probe.yml`) prints a side PDF after injecting,
into chosen page containers, absolutely positioned zero-height targets at
t = base + j/512 px, each with a link so Chrome names it. Where their
floored tops jump bounds o_K to an interval 1/512 px wide; the page's own
layout does not change. t is in layout CSS px relative to the page
container, measured right before printing under the viewer's own print
rules for page containers, added for the measurement and removed again
(`driver.TargetTopsScript`): in screen media the viewer scales the spread
to fit the window, so a plain measurement returns tops multiplied by its
output scale (1.33 for A5 in the CLI's 800 by 600 window). Under the rules
every top lies on the 1/512 px grid, and the probe checks the law against
every destination of the entry's own print. The CLI lays out and
prints in screen media, as the driver does. Runs: 50369736573 (155 pages,
every page), 50370673344 and 50370687763 (515 pages, pages around the
boundaries at 2^17 and 2^18, on 152 and 159).

## Open questions

* Whether a reused tab really amortizes the viewer's fixed cost.
* Memory per tab at full scale, which sets the admission budget.
* Whether to keep a webpub mode for consumers whose sources need the CLI's
  manifest and theme handling.
* The licensing review above.
* Which form color functions take in the laid-out DOM (D0 inventory), and
  whether Go's evaluation matches Chrome's for every supported function.
