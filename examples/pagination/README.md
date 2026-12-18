# PL0 synthetic pagination baseline

This research fixture exercises sequential publication layout in a single HTML file.
It uses the public acceptance styles, native print-index extension and existing PDF
verifiers. Its isolated npm lock targets Vivliostyle CLI 11.3.3 with Core and Viewer
2.45.1. The normal acceptance workflow and Go module remain independent.

## Run

The [workflow](../../.github/workflows/pagination-baseline.yml) runs a small light
control, forced repeat and a deliberately incompatible A4 control on relevant pull
requests. Manual runs select 16, 100, 500, 1000 or 2000 nominal pages and one to
three independent renders per theme. The two manual jobs use separate hosted
runners. A final job checks reference hashes and compares light and dark outputs.
Run 16 first. Increase one step at a time only if memory, free disk and elapsed
time on the target host support the next run. The workflow does not dispatch
itself or change release evidence.

For a local control, use Python 3.10+, Go 1.27.4, Node 22.23.5, npm, Asciidoctor
2.0.23, Poppler, qpdf, fontconfig, DejaVu fonts, and a trusted Chromium browser.
Run from a clean repo root on Linux or macOS. CI installs Chrome for Testing
152.0.7977.75. Use an absolute browser path and a fresh output directory.

```sh
npm --prefix examples/pagination ci --ignore-scripts --no-audit --no-fund
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
python3 -m unittest discover -s examples/pagination
python3 examples/pagination/benchmark.py --browser "$CHROME" \
  --out build/reference --scale 16 --theme light --repetitions 2 --port 14571
```

Use an unused five-digit port. Use the same port sequentially when comparing
PDFs because the renderer encodes it in named destinations. Browser installation
and package setup stay outside measured runs. The pinned CLI rejects a zero
timeout after layout, so the command requests its longest safe integer-second
interval (2,147,483 seconds, converted to milliseconds). No additional process
deadline or renderer patch is installed. Hosted job limits still apply.

## Read the evidence

Each run has a new directory, regenerated source and assets, a fresh converter
invocation, browser and PDF. There is no render-cache hit. Ordinal zero is the
initial control, with subsequent forced runs on the same host. Filesystem and OS
caches may already be warm. Inspect report.json for actual page counts, identity,
hashes, individual samples and elapsed variation. Total run time includes
verification and repeats additionally include edition comparison. Compare stage
times separately. A missing report or false passed flag is incomplete evidence.

A reader thread copies renderer output to the log and timestamps each progress
marker when its bytes arrive, so adjacent markers no longer share one sample.
A blocking wait records the exact exit time. Layout still includes asset loading,
CSS processing and reflow; the pinned CLI prints no finer markers. Export includes
browser shutdown before PDF processing. Shutdown after the success marker can
include inherited pipes. User and system CPU from wait4 cover the command and its
waited children only. On Linux the harness also samples /proc every 200 ms for
every process in the command's session or process tree and reports
`tree_cpu_seconds`, the larger of that sampled total and wait4. It is a lower
bound: work after the last sample of a short-lived process is missed. macOS
reports it as unavailable (null), not zero. Process-tree RSS and the
output-directory size are sampled at the same interval. RSS sums can double-count
shared pages and miss short peaks or detached descendants. The disk sample covers
generated files inside each run directory and excludes system temp, browser
cache and dependency installation. Sampling overhead is material on short commands.
The machine-readable report retains all runs, including failed stages where
possible. Inspect logs and preserve artifacts before removing the workspace.

The fixture has four sectors, eight instruments, recto breaks, running strings,
a chapter-local observation counter, an extended listing and table, internal
links in both directions, notes, SVGs with intrinsic and explicit dimensions,
contents and a numeric channel/sensor index. The harness requires all sixteen
logical entries, a unique physical Index heading and native preflight checks for
numeric labels, links and embedded fonts. It checks repeated text, geometry and
destinations with pdf-compare. The wide control must independently pass preflight
and fail edition comparison with changed width.

This is an initial PL0 baseline. By default page numbering is continuous and
notes are endnotes; the opt-in designs below add a page-number reset and paged
footnotes. Semantic checks on all running heads and independently timed
asset/CSS phases remain open.
The [hosted measurements](results/hosted/README.md) cover every scale through
2,013 actual pages. Never extrapolate throughput from the smoke fixture.
See the [research roadmap](../../docs/architecture/parallel-pagination-roadmap.md).

## Partitioned layout (PL1)

`--chapters 48` generates 48 instruments grouped four per sector (12 parts),
closer to a reference book with many shorter chapters; it needs a scale above
16 and the index then has 96 terms. The default of eight instruments is the
hosted baseline fixture and remains byte-identical to it. The workflow's
`chapters` and `variants` inputs select the shape and either all layouts or
only the monolithic control, `spine-strings` and the reconciled layouts.

`--layout` selects how the same converted HTML reaches the renderer. The
default `monolithic` passes `book.html` directly and is unchanged from the
hosted baseline. `manifest` passes the same file as the only entry of a
configuration file, isolating any effect of the configured publication path.
`spine` converts once, then splits the HTML before each part heading into a
front-matter item and one item per sector, rewriting links to anchors in
another item. Conversion is never repeated per part, so anchors, numbering,
contents and the single generated index stay identical.

`spine-strings` additionally declares each item's incoming running string.
The pinned renderer does not carry a named string from one spine item into the
next, so the text of the last `h2` before the cut is applied as a literal
`string-set: instrument` on the item's first part heading and recorded in
`partition.json` as `incoming_strings`. This covers the fixture's one running
string only.

The blank page that the renderer inserts between spine items to start the next
item on a recto is generated without margin boxes (Vivliostyle Core 2.45.1
`ops.ts`, issue #666), so it cannot carry a page number that the monolithic
`:blank` page has. Moving the break into the preceding item is not possible
because a forced `break-after` on the final element of a flow is discarded
(issue #1880). Treat such boundaries as unsupported in PL1 and reconcile them
explicitly in PL2.

`--split chapter` also cuts before every top-level chapter, so each part
heading, chapter and the index become separate items; only an item that
opens with a part heading inherits a carried string. `spine-reconciled`
renders the `spine-strings` publication twice. With chapter granularity the
index item begins inside the converter's footnotes container (the print-index
extension inserts the index there), so that one cut crosses an element
boundary; the renderer's HTML parser closes the elements and the gate still
compares the result with the control. The provisional pass finds the
pages with no extracted words: every page laid out inside an item carries a
folio, so these are the recto blanks the renderer inserted at item starts.
Each blank is placed between the owner of the last destination before it and
the owner of the first destination after it, which must be adjacent items.
For each one, the item ending before it receives an explicit trailing blank
page (a named page with the folio and no running head, like the monolithic
`:blank` page), and the final pass renders the corrected items. The report
records the provisional blanks, padded items, any remaining unnumbered blank
pages and both render stages; total time includes both passes. When the
provisional pass finds no inserted blank, it is already final and the second
pass is skipped (`final_pass` is false).

`--blank-folios none` is an edition design choice applied to the control and
every candidate alike: intentionally blank pages carry no folio. The renderer's
inserted recto blanks then match the monolithic `:blank` pages in text, so the
single-pass `spine-strings` layout can be equivalent without reconciliation.
The pinned core also clears the page background on those inserted blanks, so
dark themes must be checked separately; the raster comparison samples every
page without extracted text for this reason. Reconciliation is refused with
this option because it finds inserted blanks by their missing folio.

`spine-spliced` avoids the second full pass. After one `spine-strings` pass it
renders a small stand-in document with one page per inserted blank, using the
same stylesheet, the boundary-blank page rule and `counter-reset: page N` for
each folio, then uses `qpdf --pages` to replace each inserted blank with the
matching stand-in page. Pages kept from the primary PDF keep its named
destinations and links. The report records both render stages; the gate
requires the spliced PDF to be equivalent to the monolithic control.

`units` renders every `spine-strings` item as an independent publication with
its own directory, configuration, port and browser, through a pool of
`--workers` (one to four). Cross-unit references stay unresolved and recto
blanks are not reconciled, so units are never assembled or compared: the
report gives per-unit pages and stage timings, the sum and maximum render time
and the pool's wall time. It measures the cost of partitioned layout and the
available parallelism, not an equivalent edition.

`units-assembled` (PL2 prototype) renders independent units and assembles one
PDF that the equivalence gate compares with the control. The split isolates the
print index, so the units are the front matter with the contents, each part (or
chapter) and the index. Each unit:

- starts its page counter with `@page :first { counter-reset: page N-1 }`. Core
  2.45.1 documents this as equivalent to the `startPage` document option
  (`core-viewer.ts` lines 150 to 158), which the CLI cannot pass because
  publication manifests set `startPage: null` (`epub.ts` lines 1387 to 1392).
  The harness checks every printed folio against its global page;
- ends (unless it is the last) with a sentinel that forces a recto break. When
  the unit ends on a recto the renderer inserts the same numbered `:blank`
  page as the control, inside the document; the sentinel page is dropped;
- gets a hidden empty link to each of its anchors that only other units link
  to, so that the renderer emits a named destination for it. This is an
  unverified hypothesis (the CLI relies on hidden contents links for outline
  destinations); a missing destination fails the run;
- prints literal global pages instead of `target-counter` when it is the
  contents or the index (`data-tbk-page`). Any other page-dependent generated
  content is refused.

Every start is odd and depends only on the lengths of the units before it,
because body layout does not read the page number. The contents length feeds
every start and prints them, so its final render must keep its measured length;
otherwise all finals are rendered again, at most three times, before the run
fails. `--schedule pipelined` (default) measures the contents first and then
starts the lowest unit whose predecessors' lengths are known, measuring ahead
when no final is ready; `two-pass` measures every unit before any final.
`assemble.py` concatenates the kept pages with qpdf and rewrites one `/Dests`
dictionary named as the control's `book.html` on the same port, every
cross-unit `/URI` link and renamed destination as a named destination, and
the contents outline. Concatenation alone keeps only the first file's
structure tree, with wrong parent keys, so `tagging.py` rebuilds one tree when
every unit is tagged: one `Document` element holding every unit's top-level
elements in order, every structure element copied under a new object number
with page and annotation references mapped, parent-tree keys offset (page
`/StructParents` and annotation `/StructParent` values with them), per-unit
element IDs prefixed (each renderer document numbers its nodes from the start,
and table `/Headers` attributes refer to them), and marked content on dropped
sentinel pages removed. Mixed tagged and untagged units are refused. Every run
checks the result: the catalog is marked, every page's marked-content IDs and
every annotation key resolve through the parent tree to a reachable element
whose parent links back, and assembled units have the control's counts of
headings, tables, rows, cells, figures, lists, code and asides (the renderer
tags margin boxes as asides; with overlaid folios the control has one more
per page, because the overlaid folios are artifacts). Font subsets are
repeated per unit. The workflow's `assembled` variant runs the control, the chapter-split
reconciled spine, and pipelined one and two workers plus two-pass two workers.

`--reference` names an independent monolithic PDF rendered on the same host,
port and theme. The run records the native edition comparison unchanged in
`control.json`. Renderer destination names embed the document URL, so a
multi-item publication is expected to fail only its `named-destinations` rule.
`logical.json` maps each destination to its logical anchor and requires the
same physical page for every anchor. It also requires every other edition rule
to pass and compares grayscale renders of the first, second, middle and last
pages and every anchor page. The preflight manifest for configured layouts is
built from the destination names actually emitted, and each index occurrence
must resolve to exactly one of them. The workflow's `partition` experiment runs
all three layouts sequentially on one runner and fails unless both candidates
are logically equivalent to the monolithic control.

## Incremental unit reuse (PL3)

`--unit-cache DIR` (with `--layout units-assembled`) renders every unit through
the #49 render cache (`bibliomatics render-cache`, single-output mode) rooted at
`DIR`, which persists across runs. The cache decides reuse; the harness makes
its key a complete unit identity (`incremental.py`):

- the input directory holds exactly what the renderer consumes: the unit HTML
  after its incoming state is applied (the page counter start, and for the
  contents and index units the literal global page of every link target),
  the stylesheet, the image and the configuration;
- the identity string is a digest of the identity components: document,
  prepared source, style, assets, toolchain (renderer versions, viewer bundle
  digest, lockfiles, browser, fonts, Node), the unit's fixed port and its
  incoming layout state (start page, parity, printed label, page counter and
  every page number it prints);
- the command includes the renderer and browser paths and the port.

A unit is reused only on an exact key match; there is no partial reuse. A
static `--plan` is not used because a final unit's inputs depend on the
lengths of the units rendered before it, and plan dependencies would key a
unit on its predecessors' output bytes. The cache detects a missing output, a
digest mismatch (corruption) and a key mismatch (stale), and publishes a new
output by rename only after the command succeeds, so an interrupted render
publishes nothing. The command renders in scratch outside its input directory
and refuses a PDF that `qpdf --check` rejects. The assembled `book.pdf` is
renamed into place only after assembly and its structure check.

A sidecar next to each cached PDF records the identity components of the
render that produced it, bound to the PDF digest and the cache key. It never
decides reuse. It explains each outcome (the components that changed, or the
entry state: missing, corrupted, foreign metadata) and a reuse that
contradicts it fails the run. A unit whose prepared source, styles, assets and
toolchain are unchanged is seeded with the length and anchors of its cached
final, derived again from the verified PDF, so it needs no measuring render;
the final render of a seeded unit must agree with its seed. Incoming state
then propagates through the existing schedule and contents convergence; if
convergence exceeds its bound, the run refuses the units and renders the
sequential edition (`incremental.fallback`).

Body layout does not read the page number, but every page prints its folio.
With inline folios (the default) a unit whose start changes is therefore
rendered again even though its geometry is unchanged. Every unit starts on a
recto, so a parity change never crosses a unit boundary: a blank inside the
unit appears or disappears and later units shift by 0 or 2 pages. A book whose
units may start on either side would need each unit keyed by its starting
side as well (a verso start rendered after a discarded leading page); the
fixture never needs it, so it is not implemented.

`--unit-folios overlay` separates folios from layout. Every unit is rendered
once with `@page { @bottom-center { content: none } }` and no page-counter
reset, so its PDF depends only on its own content and is reused after edits
that only move it; there are no measuring renders. All body units render at
once; the contents and index then render with literal global pages, again
until the contents keeps the length assumed (from its cached PDF when there is
one). A folio sheet (the book's head and stylesheet, one empty page per folio,
transparent page background, no running head) is rendered once at the next
power of two of the page count and cached, its marked content is turned into
`/Artifact` marked content, and `qpdf --overlay` draws page `n` of the sheet
over page `n` of the assembled book. The assembled book's folios are then
checked page by page, and the usual edition, logical and raster gates apply.
The overlay supports continuous decimal folios on every page only
(`--page-labels decimal`, `--blank-folios numbered`). The contents and index
still render again whenever a page number they print changes.

`--unit-browser shared` (renderer 11.6.1) starts one long-lived Chromium with
the CLI's own headless build arguments (`browser_server.mjs`; a test checks
them against the installed CLI source) and passes `--browser-url` to every
unit build. Each build opens and closes its own browser context. If the
browser exits it is launched again on the same DevTools port and the unit is
rendered once more. The launcher's digest is part of every unit identity.

`--stable-index-ids` (control and candidate alike, `stableids.py`) renames each
index occurrence anchor after its owning section and its ordinal within that
section (`tbk-ix-<section id>-<k>`) in the converted HTML and the index target
sidecar. The print-index extension numbers occurrences document-wide, so
without this an added term renames every later occurrence anchor and changes
every later unit. A consumer's converter gives the same locality if occurrence
anchors derive from an edit-stable section identity plus a section-local
ordinal.

The benchmark owns every process it starts. On Linux it is a child subreaper,
so a browser that the renderer's launcher detached into its own session is
reparented to the benchmark when its render is interrupted, fails or times out
(`--unit-timeout`), and is stopped by ancestry, never by name. SIGTERM stops
the render-cache commands first (each cancels its renderer and removes its
staging directory) and then every remaining descendant. The report records
the processes left at the end and those still alive after cleanup.

`--edit` applies one deterministic edit to the generated fixture (control and
candidate alike, `edits.py`); the edited chapter is the middle one:

| Edit | Change | Expected invalidation |
| --- | --- | --- |
| `length` | one word, same length | the edited unit only |
| `grow` | two extra station pages | the edited unit, every later unit (start), contents and index (printed pages) |
| `parity` | one extra station page | the edited unit; later units, contents and index only if the shift is 2 |
| `anchor` | index occurrences move to the chapter's last station | the edited unit and the index (printed pages) |
| `index` | one added index term | the edited unit, the index, and every later unit, because the converter numbers occurrence anchors in document order |
| `style` | a shared stylesheet rule | every unit |

With `--unit-folios overlay` a shift no longer renders later body units:
`grow` and `parity` render the edited unit plus the contents and index when a
printed page changes, and with `--stable-index-ids` `index` renders only the
edited unit and the index. A style change still invalidates every unit; a
color-only change could later route to the PL4 derived-appearance path.

`python3 incremental.py DIR --fault missing=part1.html ...` damages cached
finals (`missing`, `corrupted`, `stale`: another unit's complete entry,
`interrupted`: output removed and a truncated staged PDF left behind) for the
recovery run. The report's `incremental` record lists seeded units, every
render and reuse with its reasons, the rendered and reused finals, the edited
unit and whether every body unit before it was reused.

The workflow's `incremental` experiment renders the unedited monolithic
control and cold units into a new cache, then from a copy of that cache: a
no-edit run (no renders allowed), each edit against a clean monolithic render
of the edited fixture, the damaged-entry recovery, and the style edit
interrupted after its first unit is published and then resumed. Every run must
be equivalent; `length` must render only the edited unit, `style` must reuse
nothing, recovery must render exactly the damaged finals and the resumed run
must reuse at least one unit. The `renderer` input selects 11.3.3 or 11.6.1;
`renderer_patch` applies to 11.3.3 only. `incremental_mode` selects `baseline`,
`shared` (one browser), `overlay` (shared plus folio overlay) or
`overlay-stable` (overlay plus stable index anchors; 11.6.1 only for the last
three), and `unit_split` selects part or chapter units. The overlay modes also
require every body unit after the edit to be reused for `grow`, `parity` and
`anchor` (and `index` with stable anchors). The interrupt signals only the
benchmark; a further run with a one-second unit timeout must fail; and in
every case no browser, launcher or render-cache process may remain. Every
assembled run must also pass the tagging check and match the control's
semantic element counts.

## Opt-in fixture designs (PL0 controls)

Two options change the edition design for the control and every candidate
alike; without them the generated sources and stylesheet are unchanged.
`designs.py` holds the rules, their pinned Core 2.45.1 source citations, the
transforms and the checks.

`--page-labels front-roman` numbers the front matter (title and contents) in
lower-roman on a named `front` page, leaves the blank before the body without a
folio and counts the body from 1 with no reset at all: front pages set
`counter-increment: page 0` and print their own `tbk-front-page` counter. The
content wrapper and endnote container share the named page `body`, the naming
that paginated exactly like the default in run 50070104613. Two reset designs
failed and are documented in `designs.py`: an element reset (every body page
printed 1, run 50070104613) and a page-context reset on a named part-heading
page (lost recto blank and repeated folios, run 50071770244); runs with these
labels refuse element page-counter resets. Spine layouts refuse the design,
because Core starts each spine item's counter at the previous item's last page
counter plus one and counts the blank inserted at an item start; monolithic,
manifest and assembled units honour it. Neither the CLI nor Core writes
`/PageLabels` (confirmed in the run 50070104613 PDF), so the labels are page
text only and viewers keep physical page numbers. Everything that
assumed folio equals physical page now uses the label of the page:

- every run checks that the last text line of each page is its label;
- the preflight manifest's `first_numbered_page` is the physical body start
  (the page of `_sector_1`), so the index's printed numbers are body labels;
- assembled units take the label of their start, the body unit keeps its own
  reset, the contents and index print body labels, and every unit folio is
  checked. A unit that would start inside the front matter is refused.

`--footnotes paged` moves each converter endnote to directly after its
reference as a `float: footnote` element, once, on the converted HTML. Core's
generated call and marker use `counter(footnote)`, which restarts in every
document, so they are suppressed and the converter's static numbers are kept;
spine items and units then number notes like the control. The design also
adds a note to each chapter's last station, so a note falls on the last page
before every chapter boundary (a spine item or unit boundary with the chapter
split, and at each part end with the part split). Every run requires
each note's destination on its reference's page and the note text on that
page. Each note now lives in its reference's spine item or unit, so fewer links
cross items.

The workflow's `fixture_design` input (`front-roman`, `paged-footnotes` or
`both`) passes these options to every render in the `partition` and `patch`
experiments.

## CPU profiles of layout

`--profile-cpu` launches the browser through a wrapper that adds a fixed
remote debugging port, attaches `cdp_profile.mjs` to the viewer page over the
Chrome DevTools Protocol and samples the V8 profiler every 2 ms from page
load until the renderer reports that it is building the PDF. The profile is
saved as `render.cpuprofile` (loadable in browser developer tools), and
`profile_summary.py` writes self and inclusive time per function to
`profile-summary.json`, mapping bundled frames to the original Vivliostyle
sources through the package source maps. Time spent in browser layout that
script triggers is attributed to the calling function. Profiling adds
overhead, so compare where time goes, not the elapsed times. The workflow's
`profile` experiment profiles the monolithic and chapter-split layouts at
one scale on one runner.

## Research renderer patch

A CPU profile of the 515-page monolithic render attributed about 60% of
renderer time to `getElementOffset`, `getFirstInFlowElementAtOrAfter` and the
style checks they call (Core 2.45.1 `xml-doc.ts:80`, `ops.ts:1280`). The search
for the first block at or after a page's start offset uses a TreeWalker whose
filter descends into every earlier element, so each page visits everything
before it. `renderer_patch.py offset-walk` rejects a whole subtree when the
element after it starts at or before the target offset, which cannot change
the element found because offsets increase in document order.
`test_offset_walk.mjs` checks the exact patched filter against the original
on random documents with the renderer's own DOM implementation, and fails on a
deliberately wrong variant. The workflow's `patch` experiment renders an
unpatched monolithic reference, applies the patch, and requires the patched
monolithic and spliced spine renders to be exactly equivalent to it.

Vivliostyle is AGPL-3.0. The patch applies only to the isolated research
installation under `node_modules`, only when the bundle digest matches the
pinned 2.45.1 viewer, is recorded here in full, and is not distributed or used
by the Bibliomatics core. Any production use needs an upstream change or an
explicit decision about a maintained patch.

## Local smoke measurement

At clean commit `8cb70a1843d188d2edab09cd6adc6f8b8a4ad5a2`, run the command above
with port 14573 and a separate output directory per theme. Use two repetitions
for [light](results/light.json), then one each for [wide](results/wide.json) and
[dark](results/dark.json). These measurements used the local Edge executable on
a shared macOS host. The hosted toolchain still requires independent verification.

The 16-scale fixture yielded 29 light pages twice, 29 dark pages and 27 A4 pages.
All four passed structural and numeric preflight. The repeat and dark outputs
passed native edition comparison against the first light reference. The A4
comparison exited 1 as required and the first page width changed.

The light renderer took 55.48 and 54.20 seconds. The layout interval was 22.93
and 22.85 seconds. The interval from the success message to process exit took
27.56 and 26.55 seconds. Profile browser teardown on the hosted reference first,
then compare the growth of layout time at larger scales. These two measurements
cannot establish the bottleneck for large documents.
