# Renderer maintenance: new Vivliostyle and Chrome releases

This runbook is for maintainers. Use it when Vivliostyle (CLI, Core or
Viewer) or Chrome for Testing publishes a new version, and a consumer wants
`bibliomatics appearances` (and the units preview) to support it. Every
supported version is a row in a table compiled into the binary. Each row is
added only with recorded evidence that the output equals the reference CLI's
on that version. Anything else is refused at run time and falls back to
separate CLI renders, or fails with `--no-fallback`.

## What is pinned, and where

| Component | Pinned by | Where |
| --- | --- | --- |
| Vivliostyle CLI for the hook path (`renderer.driver` unset or `"cli"`) | CLI and Core versions, build chunk file name and SHA-256 | `Supported` in `internal/appearance/renderer.go`; rewrite anchors in `internal/appearance/assets/loader.mjs` |
| Vivliostyle Viewer and Core for the driver path (`renderer.driver: "driver"`) | Viewer and Core versions, SHA-256 of `lib/index.html` and `lib/js/vivliostyle-viewer.js`, one proved browser, the reference CLI | `SupportedViewers` in `internal/driver/viewer.go` |
| Chrome for Testing for the driver path | The browser's product string (`Chrome/159.0.8154.112`), one table row per proved browser | `SupportedViewers` (`Browser`) |
| Browser command line | The CLI's launch arguments through puppeteer | `Arguments` in `internal/driver/browser.go` |
| Hosted reference installation | The CLI version in `package.json` and `package-lock.json` | `examples/pagination/renderers/<version>/` |
| Browsers offered to hosted proofs | The `chrome` input choices | `.github/workflows/driver-spike.yml`, `.github/workflows/appearances-acceptance.yml` |

The hook path does not pin Chrome; its in-browser gates run on every render.
The driver pins the viewer build and the browser together, because it
reimplements what the CLI does around the viewer (browser arguments, viewer
URL, print parameters and PDF post-processing). It is proved equivalent only
for the exact pair.

## Security releases come first

A security fix in Vivliostyle or Chrome takes precedence over this table.
Consumers may move to the fixed version at once. Until a row for the new
version is proved, `appearances` refuses it, records the reason
(`renderer_refused` or `driver_refused` in the manifest) and renders every
appearance separately with the CLI. That output is slower but correct.

Never make an unverified bundle run:

* do not add a row, digest or browser string without the evidence below;
* do not weaken or bypass the digest checks, the loader's anchor count or
  the browser check, even temporarily;
* do not point a consumer at a locally patched viewer or CLI.

Prove the new version (this runbook), then add the row.

## A new Chrome for Testing version

1. **Offer it to the hosted proofs.** Add the version to the `chrome` input
   `options` of `driver-spike.yml` and `appearances-acceptance.yml`. Keep the
   default on the currently supported browser. The workflows install the
   browser with `@puppeteer/browsers` from the pinned CLI's installation and
   require `chrome --version` to contain the requested version.
2. **Run the driver spike** (`driver-spike.yml`, manual) with `chrome` set to
   the new version, at `scale` 16 and `chapters` 8, then 100 and 8, then 500
   and 48. The CLI reference runs on the same browser. The spike renders the
   fixture with the CLI and with the driver on the same port, and records the
   CLI's browser command line from `/proc` while the CLI runs.
3. **Read each report** (`build/driver/report.json` in the artifact, also
   printed by the Summary step). All of these must hold:
   * `passed` is true: `pdf-compare --mode edition` exit 0, logical anchors
     equal, no raster page differing (full-page color raster of every page)
     and no unexplained semantic difference;
   * `semantic.masks_needed` lists only `dates` and `node_ids` (the masking
     set in the equivalence plan of the driver design, linked below);
   * `browser_args.same_order` is true, with `only_cli` and `only_driver`
     empty;
   * `driver.browser_version` is the new browser.
   Then run the spike again with `origin_probe` set, at the same three
   scales, to check destination parity (see
   [Destination parity](#destination-parity-on-knife-edge-targets)).
4. **If the argument lists differ,** the CLI (through puppeteer or Chrome
   defaults) launches the new browser differently. Make the list per table
   entry. Today `Arguments` is global, and the version is read only after
   launch, so the driver must learn the version first (for example from
   `chrome --version`). Then re-run the spike. Do not edit the global list in
   a way that changes the arguments used for an already proved browser.
5. **Add the row.** Copy the viewer row it was proved with into
   `SupportedViewers`, set `Browser` to the product string the spike reports,
   and record the three spike run IDs in the comment above the table. Keep
   the older rows unless the maintainer retires them.
   `Installation.ForBrowser` picks the row for the browser that is running,
   and `appearances verify` accepts any supported row of the installed viewer
   build.
6. **Run the appearances acceptance** (`appearances-acceptance.yml`) with the
   new `chrome` at 16 and 8, 100 and 8, and 500 and 48, after the row is on
   main. Each run must pass all 14 checks, including `driver` (separate
   renders on the driver) and `roles` (five themes derived from one sentinel
   layout). Every theme must show 0 raster pages differing, logical anchors
   equal and no unexplained difference against its separate CLI render. The
   roles and driver manifests must record the new browser and no
   `driver_refused`. Run 2,000 pages only when the maintainer asks.
7. **Record the evidence.** Add the run IDs to the CHANGELOG entry and, when
   the roadmap tracks it, ask the maintainer to record them there. Update the
   supported browsers in [rendering](rendering.md#several-appearances-from-one-layout-preview).

## A new Vivliostyle release

A CLI release can change the CLI, Core, Viewer, puppeteer or the CLI's own
post-processing. Treat it as a new renderer, prove the driver on it and,
while the hook path is still offered, re-derive the hook.

1. **Add a hosted installation.** Create
   `examples/pagination/renderers/<version>/` with a `package.json` that
   pins `@vivliostyle/cli` exactly, and commit its `package-lock.json`
   (`npm install --package-lock-only --ignore-scripts`). The workflows
   install it with `npm ci --ignore-scripts`. Parameterize the workflows'
   renderer path in the same way as `chrome` if two releases must be proved
   side by side.
2. **Identify the viewer build.** From that installation read the versions in
   `node_modules/@vivliostyle/{cli,core,viewer}/package.json`, and compute
   SHA-256 of `@vivliostyle/viewer/lib/index.html` and
   `@vivliostyle/viewer/lib/js/vivliostyle-viewer.js`. These are what
   `ResolveViewer` checks.
3. **Driver path.** Run the driver spike against the new installation (the
   CLI and the driver are both taken from it) at the three scales, on a
   supported Chrome. Check the report as in step 3 above. Also check that
   `driver.viewer_core_version` is the new Core. A failure here usually
   means the CLI now does something around the viewer the driver does not
   reproduce. See [When equivalence fails](#when-equivalence-fails). Check
   destination parity with `origin_probe` as for a new browser. On
   success add a `SupportedViewers` row (viewer, Core, both digests, the
   browser, `Reference` set to the new CLI version), then run the appearances
   acceptance at the three scales.
4. **Hook path** (only while it is offered). The loader rewrites three call
   sites of one CLI build chunk in memory and refuses anything else. For a
   new CLI find the chunk that holds the print call, the post-processing call
   and the layout wait, and record its file name and SHA-256 in `Supported`.
   Check that every string in the loader's `REWRITES` occurs exactly once;
   change an anchor only to the new release's equivalent call site. Then run
   the appearances acceptance on the new installation. Finding the anchors
   means reading the CLI's AGPL-3.0 build output. That is part of the
   licensing question below. The preferred course is to drop the hook once
   the maintainer accepts the driver path (D4 of the driver design), and not
   to re-derive it.
5. **Units preview.** `units render` runs on the driver and records the
   viewer and browser digests in its manifest. Re-run its acceptance on the
   new pair with its owner.

## Destination parity on knife-edge targets

The spike's semantic comparison already requires every destination to be
equal, but the fixture has few destinations, and Chrome floors a
destination's top: a target a few thousandths of a pixel below a whole pixel
lands on a different pixel if the page origin moves by that much. The origin
probe (`driver-spike.yml` with `origin_probe` set, which runs
`examples/pagination/origin_probe.py` instead of the spike) checks this
directly. It adds 2,000 linked knife-edge targets to the fixture (empty
blocks 20 px plus a varying number of 1/512 px tall, the viewer's layout
unit at its 8x zoom, so their tops fall on most sub-pixel phases), renders
it with the CLI and with the driver, and reports:

* `variants.driver.destinations`: every destination's `/XYZ` view compared
  exactly; `differ` and `knife_differ` must be 0 and `only_cli` and
  `only_other` empty;
* `variants.driver.measure`: the media state, the computed zoom, transform
  and margins around the page containers, the viewer's `@page` rule, every
  page container's top and every target's top at full precision, each
  measured in the CLI just before it prints (through `origin_hook.mjs`) and
  in the driver after layout (`origin_measure.js`); `env` must be empty and
  `written.differing_pages` (per-page digests of the inline styles the
  viewer wrote) 0;
* `knife_phases`: how many sub-pixel phases the targets cover.

With CLI 11.6.1 the probe finds the CLI still in screen media when it
prints, as the driver is; a release that changes that shows up here as
`env.print`. Proved for Chrome for Testing 159 and viewer 2.47.2
at 16, 100 and 500 pages (runs 50367034743, 50367050534, 50367065303):
every destination identical, 0 of 2,000 knife-edge targets differing.

## Chrome's destination offsets

Units assembly predicts destination tops with Chrome's per-page offset
(see [destination tops](../architecture/renderer-driver-design.md), and
`driver.DestinationOffset`). A Chrome release can change it.

**Automatic guard.** `snap-probe.yml` runs on every push to main that
changes the driver's supported browsers (`internal/driver/viewer.go`), the
offset law (`internal/driver/targets.go`) or a pinned Chrome for Testing
version in any workflow (it compares the versions named before and after
the push and skips otherwise). It probes every browser in
`SupportedViewers` on the plain fixture twice: at 16 pages with probes on
every page at three heights on the page, and at 500 pages (48 chapters,
about 515 printed pages) on the pages either side of every power-of-two
page origin up to 2^18 px (for A5, pages 5 and 6 up to 330 and 331) and on
page 500. `snap_probe.py --check` fails the
run unless, for the CLI and the driver alike, every probed page's measured
offset interval (at most 1/512 px wide) contains
`DestinationOffset(K, paper height)`, every destination of the CLI's print
follows the law, the driver's destinations and target tops equal the
CLI's on the 1/512 px grid, and `driver.TargetTopsScript` equals the
probe's own measurement. The report's `check` lists any failure. A failure
blocks adopting the browser for units renders until the law is updated.

**By hand, at 2,000 pages.** The guard covers page origins up to 2^18 px
(about page 330 for A5). For larger editions, after a browser upgrade also
dispatch `snap-probe.yml` with `control` `plain`, `scale` 2000, `chapters`
48, `check` 1 and probes either side of the later boundaries (for A5:
`659,660,1319,1320,2000@300:512;659,660,1319,1320@60:512;659,660,1319,1320@700:512`).
Its `check` must pass. If it or the guard fails, record the new law in the
design and in `DestinationOffset` before adopting the browser.

## When equivalence fails

* Do not add the row. Consumers keep the previous pin, or the fallback.
* Read the spike report: `browser_args` (argument drift),
  `semantic.masks_needed` and its samples (which PDF objects differ),
  `equivalence.raster.differing` and the compare directory (which pages),
  and `equivalence.edition_findings`.
* A difference may be masked only with a written justification added to the
  masking set in the driver design, and only when it cannot change text,
  geometry, links or appearance. Real-number formatting, for example, turned
  out to change text extraction and could not stay masked.
* Match the new behavior from observed output only. Do not copy or translate
  code from AGPL-3.0 projects (Vivliostyle, mupdf) into `bibliomatics`. Write
  driver changes from the viewer's public API declarations, CDP and ISO
  32000-1, and explain them in those terms in comments, not by naming the
  CLI's functions.
* Open an issue with the run IDs, and keep public reports synthetic.

## Licensing status

The hook path rewrites AGPL-3.0 Vivliostyle CLI code in memory, and the
driver serves the unmodified AGPL-3.0 viewer to a browser it controls. The
driver's scripts all run in the viewer page's main JavaScript world: some
call the viewer's documented `coreViewer` API, the others read or change
only the DOM it rendered. The licensing review of both is **pending with
the maintainer** and must be completed before any release that includes
`appearances`; see the licensing section of the
[driver design](../architecture/renderer-driver-design.md). Re-deriving hook
anchors for new CLI releases depends on the outcome of that review.

Related: [Rendering](rendering.md),
[Renderer driver design](../architecture/renderer-driver-design.md),
[Geometry reuse design](../architecture/geometry-reuse-design.md).
