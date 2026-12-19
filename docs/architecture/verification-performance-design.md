# Verification performance: faster, reusable, parallel checks (design)

**Status:** approved; items 1 to 6 are implemented (`visual --method
ranges`, `--receipts`, `--reference-cache`, `visual --workers`,
`appearances render --gate-workers`, and `units pages` with
`visual --pages`), with their acceptance tracked in issue #54. The
admission of items 4 and 5 is shared (`internal/admit`). Measurements come
from `examples/pagination/verifyprobe` on hosted runners (synthetic fixture
only).

## Problem

On a large edition, verifying the PDFs can cost more than rendering them. A
multi-appearance proof runs, for every appearance, a visual comparison of
every page against a reference (a separate render or an approved proof), an
edition comparison, an object comparison and audits, plus repository checks.
The checks themselves are sound; they are slow, repeat work on unchanged
inputs (the same approved reference is rasterized again for every
comparison and every run) and run one at a time.

## Measurements at 2,021 pages

`verifyprobe` (run 50318509290: synthetic 2,021-page edition, A5, 96 dpi,
4 vCPUs, Poppler from Ubuntu 24.04) on two equivalent PDFs of the edition
(the CLI and driver renders):

| Step | Seconds | Peak RSS |
| --- | ---: | ---: |
| `visual`: rasterize the reference (`pdftoppm -png`, whole document) | 54.1 | 30 MB |
| `visual`: rasterize the candidate | 54.1 | 30 MB |
| `visual`: decode the PNGs | 10.4 | |
| `visual`: compare (`visual.Compare`, per-pixel color conversion) | 40.0 | |
| **`visual` total, sequential** | **158.6** | |
| Same pixels as uncompressed PPM: first 100 pages, PNG against PPM | 2.69 against 0.42 | 23 MB |
| Same comparison reading pixel buffers directly | 2.79 (identical counts on all 2,021 pages) | |
| Parallel page ranges (PNG path), 1, 2 and 4 workers: wall time | 158.5, 84.0, 60.6 | pdftoppm 29 to 48 MB, Go 26 to 56 MB |
| Parallel: pages whose verdict equals the sequential run | 2,021 of 2,021 at every worker count | |
| `pdf-compare --mode edition`: reference snapshot, candidate snapshot | 6.2, 6.2 | |
| Edition comparison, uncached against a reused reference snapshot | 12.3 against 6.2 | |
| Preflight tools: `pdftotext -bbox`, `pdffonts`, `pdfinfo -dests`, `pdfinfo` | 0.92, 0.44, 0.05, 0.03 | 48 MB |
| Object graph: `qpdf --json` (pages; all objects with stream data) | 1.7; 1.7 | 244 MB |

Two findings dominate. Rasterizing to PNG costs about six times what the
same raster costs uncompressed, and the PNG then has to be decoded again;
PNG is lossless, so the pixels are the same. The comparison converts every
pixel through Go's generic color interface; reading the buffers directly is
14 times faster with identical results. Together they are about 85% of the
visual check, and removing them needs neither parallelism nor more memory.

## Items, ranked

Gains are for one comparison at 2,021 pages on the hosted runner (4 vCPUs);
on slower machines the absolute savings are larger. Figures marked
"estimated" combine the measured steps above; the implementation's own
acceptance will measure them.

### 1. A faster sequential visual path

Rasterize each PDF to uncompressed PPM in page ranges (for example 32 pages
at a time: about 85 MB of scratch for both PDFs at 96 dpi), compare each
range by reading the RGB bytes directly, and delete the range before the
next; never materialize the whole document's rasters.

* **Gain (estimated):** about 159 s to about 22 s per comparison (about
  8.5 s per PDF to rasterize, from the 100-page PNG and PPM measurement,
  about 2 s to read the PPM bytes, 2.8 s to compare), with less disk than
  now.
* **Risk:** low. Same renderer (`pdftoppm`, same resolution and
  anti-aliasing defaults), only the output encoding changes; page ranges
  must cover every page exactly once.
* **Equivalence:** unit tests on generated PDFs (identical, differing,
  different page counts and sizes) require the report (every page's sizes,
  changed pixels, fraction and verdict, and the totals) to be identical to
  the current path, and that a PPM page's pixels equal the decoded PNG's.
  During the transition the acceptance runs both paths at 2,021 pages and
  requires byte-identical reports.

### 2. Content-addressed verification receipts

A check's result is stored under a key: the SHA-256 of the canonical JSON of
(check name, check schema version, tool version and the Poppler, qpdf and
renderer versions it uses, reference SHA-256, candidate SHA-256, every
parameter after defaults are applied). A later run with the same key reuses
the stored report and says so (`reused: true` and the receipt key); any
changed input, parameter or tool version is a new key, so a result is never
reused across them. `--fresh` (and a configuration setting for proofs)
forces a new run. Receipts are files written atomically with their own
digest, verified on read; a mismatch is a miss and is reported.

* **Gain:** 100% of an unchanged check, for example the per-appearance
  comparisons against approved proofs when neither PDF changed, or a rerun
  after an unrelated failure.
* **Risk:** low if the key is complete; the key is built from the same
  options structure the check runs with, and a test enumerates every option
  field so a new parameter cannot be left out.
* **Equivalence:** a reused report equals the stored report of a run with
  the same key; tests change each key component in turn and require a miss.

### 3. Reuse the approved reference across comparisons and runs

The approved reference of a comparison rarely changes. Cache, keyed by the
reference's SHA-256 plus the parameters and tool versions that shape each
artifact:

* **page raster digests:** for each page, its size and the SHA-256 of its
  RGB raster at a given dpi. A candidate page with the same size and digest
  has zero changed pixels at any threshold, so its verdict is known without
  rasterizing the reference page. Only pages whose digests differ are
  rasterized on the reference side, by page range, to count changed pixels
  exactly;
* **the text and destination snapshot** of `pdf-compare` (`pdfverify.Snapshot`,
  reused through `CompareWithSnapshot`, which already checks the reference
  file's digest);
* **the object graph** used by object comparisons (`qpdf --json`).

Entries live under a cache directory as
`<kind>/<key>.json` plus a digest; the reference PDF's SHA-256 is verified
on every use, the entry's digest on every read, and a mismatch is a miss.
Entries are invalidated by key (any change of PDF, dpi or tool version is a
new key) and pruned by age and size.

* **Gain (estimated):** with item 1, about 10 s of 22 s per comparison when
  pages are unchanged (the reference side is skipped); measured: 6.2 s of 12.3 s per edition
  comparison; 1.7 s per object comparison. Five comparisons against the
  same approved proof pay the reference once.
* **Risk:** a digest collision would hide a difference (SHA-256: negligible);
  a stale entry is impossible while the key includes the PDF digest and tool
  versions.
* **Equivalence:** tests require reports identical to uncached runs for equal
  and differing pages; the acceptance alternates cached and uncached runs.

*As built (38dcc27):* page digests (`visual --reference-cache`) and the
edition snapshot (`pdf-compare --reference-cache`) are cached. The object
graph is not, because no command compares object graphs yet, and entries
are not pruned: delete the cache directory to reclaim space.

### 4. Parallel raster comparison with memory admission

Split the pages into ranges and give them to a bounded pool; each worker
rasterizes its range of both PDFs and compares it; the report is assembled
in page order. Before starting a range, a worker asks the same memory
pressure source as the #49 batch scheduler (`cache.PressureSource`): it
waits while pressure is at warning, with a bounded wait, and the run fails
closed if pressure stays critical. The default is 2 workers on every
platform, configurable (`--workers`).

* **Gain (measured, PNG path):** 158.5 s to 84.0 s with 2 workers, 60.6 s
  with 4. With item 1 the base is about 22 s, so 2 workers bring it to about
  12 s (estimated). Memory per worker: about 30 to 50 MB for `pdftoppm`
  plus two page buffers (about 3.5 MB for two A5 pages at 96 dpi).
* **Risk:** CPU contention with other work; memory is small and admitted.
* **Equivalence:** every page's verdict is independent of the others; the
  probe found all 2,021 verdicts equal at 1, 2 and 4 workers. Tests require
  identical reports for 1 and N workers, and a fault in one range fails the
  run.

*As built (cf4b1bc):* the first range always runs, so the comparison
progresses without adding memory use; a second or later range starts only
at or below `--memory-admit-at` (`normal` or `warning`) and never at
critical pressure, so sustained critical pressure runs ranges one at a time
instead of failing the run. Without a pressure signal ranges run one at a
time.

### 5. Concurrent edition audits with bounded memory

Run the per-appearance gates (preflight, edition comparison, object
comparison, audits) of different appearances concurrently through the same
admission, defaulting to 2 at once. Each tool is a separate process; the
largest measured footprint is `qpdf --json` at about 250 MB on 2,021 pages.

* **Gain (estimated):** up to about half of the per-appearance gate time
  with 2 at once, less where the tools are I/O-bound.
* **Risk:** memory when several large tools overlap; admission and the
  default of 2 bound it.
* **Equivalence:** each gate's report is produced by the same code on the
  same files; only the scheduling changes. The acceptance compares reports
  with those of a sequential run.

*As built (b018b44):* `appearances render` runs its preflight and edition
gates concurrently (`--gate-workers`, default 2) with the admission of item
4; it has no object comparison or audit gates. Results are recorded in the
sequential order once every gate has ended, a failed gate does not stop the
others, and a render interrupted during its gates publishes nothing.

### 6. Targeted verification during development

For a units build, verify only what changed: the pages of units rendered in
this build (from the units manifest: each unit's start page and page count
for units not reused), plus pages whose printed page references or folios
changed. For each such page the report gives the full per-page result; the
rest are listed as not checked. A targeted report is marked
`scope: "targeted"` with the page list it covered; release and approval
gates require `scope: "full"` and refuse a targeted report.

* **Gain:** proportional to the change; a one-chapter edit of a 2,021-page
  edition checks tens of pages instead of all of them.
* **Risk:** a change outside the reported pages would go unseen, which is
  why targeted reports never satisfy a release or approval gate; when a page
  count changes, every following folio changes and the targeted set grows
  to match.
* **Equivalence:** for every page it checks, a targeted report equals the
  full report's entry for that page; the acceptance runs both on the same
  build and compares the covered pages.

#### Item 6 detailed design (for review)

**What is targeted.** Only the visual comparison. It is the one check whose
cost grows with the page raster (about 21 s at 2,021 pages with two
workers and a cold reference). The edition comparison (about 6 s with a
cached reference snapshot) and preflight (about 1.5 s) stay full in every
run: they also check document-wide properties (page count, destinations,
outline, catalog) that a page list cannot cover.

**Which pages.** A page's raster in a units build is determined by the
unit page printed there, by the folio sheet page overlaid on it and by
whether its folio is suppressed. So page N's identity is: the SHA-256 of the
unit PDF holding it and its page index in that unit (with appearances, the
SHA-256 of that appearance's print of the unit), the folio sheet PDF's
SHA-256, and whether N is unnumbered. The targeted set of a build against a
previous build is every page N whose identity differs between the two
manifests, plus every page beyond the shorter build. With no previous
manifest every page is targeted. The folio sheet is rendered in chunks
(128 pages each, or one sheet when the edition has `:nth()` page rules),
and the manifest records each chunk's SHA-256 and the chunk size
(`folio_sheet.chunks` and `chunk_pages`; per appearance
`folio_sheet_chunks` and `folio_chunk_pages`): when the sheets differ, a
page is targeted if the chunk holding it differs or exists in only one
build and its folio is shown in either build. If the chunk size differs,
or either build records no chunks, every page is targeted. When a
page count changes, every following page holds different unit pages, so the
set grows to match. Assembly-only changes (destinations, outline, link
annotations, structure tree) do not change rasters. The edition comparison
and the units gates cover them, and they are never targeted. Command:

    bibliomatics units pages --manifest build/units.json --previous last-full/units.json \
      [--appearance NAME] --out build/targeted-pages.json

It writes `{schema_version, scope: "targeted", pages: [...], ranges:
[{first, last, reason}], total_pages, manifest_sha256,
previous_manifest_sha256}`, with each range's reason (unit rendered or
changed, page moved, beyond the previous build, folio sheet changed, no
previous build).

**Running it.** `visual --pages FILE` (the JSON above, or a list such as
`5-12,40`) rasterizes and compares only those pages, with the same ranges,
workers, admission and reference cache. The report keeps today's fields.
`pages` holds an entry for every checked page, identical to that page's
entry in a full report. It adds `scope: "targeted"`, `checked_pages` and
`unchecked_pages` (a count). `passed` means every checked page passed and
the page counts are equal. A full run writes `scope: "full"`. A report
without `scope` (written before this change) is full. The receipt key
includes the page list, so a targeted receipt never answers a full run.

**Refusals.** Every consumer that treats a visual report as evidence refuses
a targeted one, with a reason, rather than counting it as passed. In
bibliomatics that is the quality summary (`internal/quality`, the light and
dark visual baselines). `--pages` is refused together with the release
profile wherever a command has one. Consumers outside bibliomatics must
check `scope` the same way. This guide and the CLI reference say so.

**Equivalence.** A unit test generates PDFs and requires each targeted
page's entry to equal the full report's entry byte for byte (identical
pages, changed pages, size changes, an extra page, ranges crossing range
boundaries, 1 and 2 workers, with and without the reference cache).
`units pages` is unit-tested on synthetic manifest pairs: no change, one
re-rendered unit, a unit growing by a page (every later page targeted), a
changed folio sheet, a suppressed folio, appearances and no previous
manifest. The appearances acceptance runs `visual` full and with `--pages`
(a fixed list spread over the edition) and requires equal entries. The
units acceptance runs `units pages` on an edit build against its cold
build. The targeted set must contain every page whose full-report entry
differs between the two builds' comparisons with the control, and the
targeted entries must equal the full ones.

*As built (ce052a7, fb1b078, ea6d9e6):* as designed above. A page no unit
holds is always targeted (units leave no gaps, so it does not occur). The
folio sheet is compared as a whole: when a build's growth makes the sheet
itself change (as in the trim designs, whose sheets changed when two pages
were added), every page is targeted; comparing the sheet page by page
would narrow that.

## Order of work

1, then 2 and 3 (independent of each other), then 4, 5 and 6. Items 1 to 3
change no default behavior a consumer can see except speed and the
`reused` marker; items 4 and 5 add concurrency with a conservative default;
item 6 is development-only.

## Not proposed

Lowering the raster resolution, comparing fewer pages in a full run, or
skipping a gate when a related gate passed: each would weaken what a full
verification proves.
