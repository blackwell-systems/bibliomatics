# Renderer driver: the Vivliostyle viewer without the CLI (design)

**Status:** design only, for maintainer approval. No product code, command or
release is implied. It builds on [geometry reuse](geometry-reuse-design.md)
(`bibliomatics appearances`, PL4) and [incremental layout units](incremental-units-design.md)
(PL3). Source references are to the installed Vivliostyle CLI 11.6.1 and
puppeteer-core 25.10.0 distributions.

## Goal

Replace the in-memory rewrite of the Vivliostyle CLI with a `bibliomatics`
renderer driver that loads the **unmodified** Vivliostyle viewer in a
browser and talks to it only through the page: the viewer's URL parameters,
its documented global (`window.coreViewer`) and the DOM it produces. Two
reasons:

* **Licensing.** No Vivliostyle code is modified or shipped by `bibliomatics`.
  The AGPL derivative-work question raised by the rewrite hook goes away (see
  the engineering note below; a real review is still needed).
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
| Metadata, TOC, page sizes, versions | The same calls on the page, as short scripts | Our own Apache-licensed JS, evaluated with `Runtime.evaluate` |
| Font wait and print | `document.fonts.ready` in an isolated world, then `Page.printToPDF` with exactly puppeteer's parameters, read with `IO.read` | Go |
| Page boxes, metadata, outline, version | An incremental update appended to the browser's PDF: new Info, catalog (`Lang`, `Outlines`, `ViewerPreferences`), page dictionaries with boxes, a Pages node without a dropped trailing page, outline items | Go, standard library (a strict reader for the browser's classic cross-reference PDFs; anything else is refused) |
| CMYK, image replacement, PDF/X, press-ready | Not supported; a configuration asking for them is refused | |
| Markdown, EPUB, webpub manifests, themes, Docker mode, preview server | Not supported; out of scope | |
| PL4 hook checks (fingerprint, transforms, lanes, residue, image load) | Ported from the hook into the driver's own JS; geometry scripts run in an isolated world (DOM only) | Our own JS |

Node is no longer needed to render.

## Licensing (engineering note, not legal advice)

| Component | License | Rewrite hook (today) | Driver |
| --- | --- | --- | --- |
| Vivliostyle CLI | AGPL-3.0 | Loaded, and a build chunk rewritten in memory by our loader, which we ship | Not used |
| Vivliostyle Core and Viewer | AGPL-3.0 | Loaded unmodified by the CLI | Loaded unmodified from the consumer's installation into the browser, served as is |
| `mupdf` (post-processing) | AGPL-3.0 | Called by the CLI | Not used; post-processing is our own Go code |
| Chrome for Testing | BSD and others | Launched | Launched |
| Our hook, loader, driver scripts and Go code | Apache-2.0 | Shipped | Shipped |

Why the driver should avoid distributing a modified AGPL work: `bibliomatics`
ships no Vivliostyle code, modified or not; the consumer installs the viewer
themselves. The viewer runs as published, through its intended interface
(URL parameters, the `coreViewer` global the viewer itself exposes, and the
DOM it renders), much as a user's browser would. The appearance transform
changes the rendered DOM, which is the viewer's output, not its program.

Still needs a real review:

* whether scripts that call `coreViewer` in the viewer's own JavaScript world
  (metadata and TOC) are a combination with the viewer, compared with the DOM
  reads and changes done from an isolated world;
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
* structure element `/ID` strings (`node` numbers from the browser's DOM);
* object numbers, object order, cross-reference form and file size, because
  the driver appends an incremental update where the CLI rewrites the file;
* the encoding of streams the CLI re-compressed (compare decoded data);
* real number formatting (compare values; the CLI's are formatted by mupdf).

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
   in `appearances` configuration; acceptance runs both.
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

## Open questions

* Whether a reused tab really amortizes the viewer's fixed cost.
* Memory per tab at full scale, which sets the admission budget.
* Whether to keep a webpub mode for consumers whose sources need the CLI's
  manifest and theme handling.
* The licensing review above.
