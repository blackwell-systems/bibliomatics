# PL1, PL2, renderer patch and upgrade measurements

Recorded 2026-12-17 from the `pagination-baseline` workflow on ubuntu-24.04
(four cores) with Chrome for Testing 152.0.7977.75, Vivliostyle CLI 11.3.3 and
Core/Viewer 2.45.1 unless a section names another renderer. Each run renders its own monolithic control and every
candidate sequentially on one runner and port. Compare timings only within a
run, because runners differ. Each value is one sample. Artifacts are retained
for seven days; the linked runs hold the reports.

**Equivalent** means the candidate passes:
- the native edition comparison, except destination names where noted;
- the same physical page for every logical anchor;
- identical text on every page;
- identical grayscale rasters of sampled pages, including every page without text;
- native preflight with every print-index entry.

**Fixture shapes.** "8 chapters" is the hosted PL0 fixture. "48 chapters" is the opt-in shape with four chapters per part.

## Renderer patch (offset-walk)

The research patch, the shared-browser launcher and the PL4 research units runner measured here have since been removed from the repository; the measurements stand as recorded.

| Pages | Run | Unpatched monolithic (s) | Patched monolithic (s) | Layout (s) | Equivalent |
| ---: | --- | ---: | ---: | ---: | --- |
| 515 (48 ch.) | [50061415316](https://github.com/blackwell-systems/bibliomatics/actions/runs/50061415316) | 41.2 | 15.0 | 36.9 to 10.9 | yes, every edition rule |
| 2,021 (48 ch.) | [50061441994](https://github.com/blackwell-systems/bibliomatics/actions/runs/50061441994) | 816 | 139 | 791 to 102 | yes, every edition rule |
| 2,019 (48 ch., front-roman and paged footnotes) | [50074154023](https://github.com/blackwell-systems/bibliomatics/actions/runs/50074154023) | 649 | 137 | | yes, every edition rule |

**Effect of the patch.** It makes the monolithic render 5.9x faster at 2,021 pages (layout 7.8x) with identical output. With it, the spliced spine (133 + 3 s at 2,021 pages) is no faster than the patched monolithic.

**Source.** The [CPU profile](https://github.com/blackwell-systems/bibliomatics/actions/runs/50060113152) of the unpatched 515-page render attributed about 60% of renderer time to the offset search that the patch bounds. The patch and its checks are described in the [README](../../README.md#research-renderer-patch).

## Renderer upgrade (CLI 11.6.1)

Upstream fixed the same quadratic page-start search in Vivliostyle Core and Viewer 2.46.0 ([vivliostyle.js #2217](https://github.com/vivliostyle/vivliostyle.js/pull/2217), released 2026-11-03); CLI 11.5.0 and later include it. The harness selects CLI 11.6.1 (Core and Viewer 2.47.2) with `--renderer 11.6.1`, installed from its own lockfile in `examples/pagination/renderers/11.6.1`. The `upgrade` experiment renders every variant on one runner: 2,021 pages, 48 chapters, light theme ([50201503807](https://github.com/blackwell-systems/bibliomatics/actions/runs/50201503807)).

| Renderer | Layout | Render (s) | Layout phase (s) | Run total (s) | Equivalent |
| --- | --- | ---: | ---: | ---: | --- |
| 11.3.3, unpatched | monolithic | 814 | 786 | 829 | reference |
| 11.3.3, offset-walk | monolithic | 111 | 83 | 145 | yes, to 11.3.3 unpatched |
| 11.6.1 | monolithic | 116 | 93 | 155 | reference for 11.6.1 |
| 11.6.1 | spliced spine, chapter split | 61 + 2 (stand-in) | | 108 | yes, to 11.6.1 monolithic |
| 11.6.1 | assembled units, pipelined, 2 workers | 84 (unit wall time) | | 116 | yes, to 11.6.1 monolithic |

"Run total" includes conversion, assembly and verification; the 11.6.1 monolithic total also includes the cross-version comparison below.

**Effect of the upgrade.** CLI 11.6.1 renders the monolithic fixture 7.0x faster than 11.3.3 (layout 8.5x), about the same as the offset-walk patch, so the patch is unnecessary once a consumer upgrades. Partitioning still helps on top of the upgrade: the spliced spine and assembled units are equivalent to the 11.6.1 monolithic render and need less renderer time.

**Cross-version comparison (diagnostic).** 11.6.1 against 11.3.3 unpatched: the same page count, text on every page and logical anchor pages. The findings are a crop box 0.001 pt narrower on every page (419.527 against 419.528 pt), and a strip a few pixel rows high that differs in the sampled rasters of two pages (the table of contents and one index page). Upgrading a consumer therefore needs its own fresh proof; it is not output-identical.

**File size.** The 11.6.1 PDF is 15.0 MB against 4.8 MB, because it stores no objects in compressed object streams (11.3.3 stores 99,204). Rewriting it with `qpdf --object-streams=generate` gives 4.2 MB. The assembled 11.6.1 PDF, written by the harness, is 4.0 MB.

## Partitioned layouts with the unpatched renderer

| Pages | Run | Monolithic (s) | Single-pass spine (s) | Reconciled, 2 passes (s) | Spliced (s) |
| ---: | --- | ---: | ---: | ---: | ---: |
| 509 (8 ch.) | [50046378077](https://github.com/blackwell-systems/bibliomatics/actions/runs/50046378077) | 71 | 28 (chapter) | 28 + 29 (chapter) | |
| 515 (48 ch.) | [50058700782](https://github.com/blackwell-systems/bibliomatics/actions/runs/50058700782) | 44 | 16 (chapter) | 16 + 16 (chapter) | 16 + 2 |
| 2,013 (8 ch.) | [50048461474](https://github.com/blackwell-systems/bibliomatics/actions/runs/50048461474) | 640 | 145 (chapter) | 145 + 145 (chapter) | |
| 2,021 (48 ch.) | [50051765980](https://github.com/blackwell-systems/bibliomatics/actions/runs/50051765980) | 770 | 128 (chapter) | 130 + 131 (chapter) | |

**Equivalence:**
- Reconciled and spliced layouts are equivalent except for destination names.
- The single-pass spine differs only in the folio of renderer-inserted recto blanks.
- With the opt-in unnumbered-blank design (`--blank-folios none`), the single pass is equivalent in light ([50058043111](https://github.com/blackwell-systems/bibliomatics/actions/runs/50058043111)) and dark ([50058066900](https://github.com/blackwell-systems/bibliomatics/actions/runs/50058066900)) themes.
- In the dark theme, reconciled ([50058089659](https://github.com/blackwell-systems/bibliomatics/actions/runs/50058089659)) and spliced ([50059688397](https://github.com/blackwell-systems/bibliomatics/actions/runs/50059688397)) layouts are also equivalent.

## Independent units

**Unassembled timing** at 2,013 pages, 8 chapters, part split ([50044739246](https://github.com/blackwell-systems/bibliomatics/actions/runs/50044739246)):
- monolithic: 826 s;
- one worker: 230 s;
- two workers: 133 s;
- three workers: 153 s (contention on four cores).

**Assembled into one PDF** (`units-assembled`), 29 pages: equivalent with every edition rule, including destination names, for the pipelined schedule with one and two workers and the two-pass schedule with two workers. This held in light ([50064673802](https://github.com/blackwell-systems/bibliomatics/actions/runs/50064673802)) and dark ([50065310565](https://github.com/blackwell-systems/bibliomatics/actions/runs/50065310565)) themes. At 2,013 pages, 8 chapters, part split (every schedule equivalent under every edition rule):

| Renderer | Run | Monolithic (s) | Pipelined, 1 worker (s) | Pipelined, 2 workers (s) | Two-pass, 2 workers (s) | Merge (s) |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| unpatched | [50065337760](https://github.com/blackwell-systems/bibliomatics/actions/runs/50065337760) | 872 | 270 | 223 | 300 | 4.6 |
| patched | [50067046489](https://github.com/blackwell-systems/bibliomatics/actions/runs/50067046489) | 96 | 59 | 57 | 73 | 3.3 |

## Fixture designs (PL0 controls)

**`--page-labels front-roman`:**
- front pages print lower-roman folios without incrementing the page counter;
- the blank before the body is unnumbered;
- the body starts at 1 on physical page 3.

The control passes in light ([50073318479](https://github.com/blackwell-systems/bibliomatics/actions/runs/50073318479)) and dark ([50074073071](https://github.com/blackwell-systems/bibliomatics/actions/runs/50074073071)). The configuration control is equivalent. Spine layouts refuse this design because Core continues the page counter across spine items assuming every page increments.

**`--footnotes paged`:**
- each note floats to its reference's page;
- the converter's note numbers are kept.

The control passes, and the reconciled and spliced spines are equivalent, in light ([50070132570](https://github.com/blackwell-systems/bibliomatics/actions/runs/50070132570)) and dark ([50074100147](https://github.com/blackwell-systems/bibliomatics/actions/runs/50074100147)).

**Both designs:** all three assembled schedules are equivalent under every edition rule in light ([50073346526](https://github.com/blackwell-systems/bibliomatics/actions/runs/50073346526)) and dark ([50074127486](https://github.com/blackwell-systems/bibliomatics/actions/runs/50074127486)).

## Incremental units (PL3)

`--layout units-assembled --unit-cache DIR --edit CASE` reuses each unit render through single-output `render-cache`. A unit's key binds its materialized inputs, the toolchain and its incoming layout state (start page, parity, label, counter and the printed pages it shows), and reuse needs an exact key match. The `incremental` experiment renders a cold cache, then applies each synthetic edit and compares the incremental result with a clean monolithic render of the same edited fixture. Every case below is equivalent under every edition rule, with no fallback and a recorded reason for every re-render. "Units" is unit render wall time plus assembly.

At 2,021 pages, 48 chapters, CLI 11.6.1, part split, before the fixes below ([50215333318](https://github.com/blackwell-systems/bibliomatics/actions/runs/50215333318)):

| Edit | Units re-rendered | Units (s) | Monolithic (s) |
| --- | --- | ---: | ---: |
| none | 0 of 14 | 0.7 | 120 |
| same-length word change | 1 | 6.4 | 139 |
| one extra page (absorbed by a blank) | 1 | 6.6 | 147 |
| index occurrence moved | 1 plus index | 8.2 | 129 |
| two extra pages | 8 | 24.9 | 120 |
| one added index term | 7 | 35.3 | 130 |
| shared style rule | 14 | 75.8 | 136 |
| empty cache | 14 | 66.0 | 120 |
| four damaged cache entries | exactly those 4 | 20.6 | |

**Fixes, measured at 515 pages, 48 chapters, CLI 11.6.1** (monolithic about 19 to 23 s per run; [50217139249](https://github.com/blackwell-systems/bibliomatics/actions/runs/50217139249), [50217153385](https://github.com/blackwell-systems/bibliomatics/actions/runs/50217153385), [50217167672](https://github.com/blackwell-systems/bibliomatics/actions/runs/50217167672)):

- **Folio overlay** (`--unit-folios overlay`): units render without folios, and one cached folio sheet is applied with `qpdf --overlay`, so a start-page shift no longer re-renders later units. Two extra pages: 8 units in 21.3 s before, 3 units in 10.1 s after.
- **Stable index anchors** (`--stable-index-ids`, section plus ordinal): an added term re-renders its own unit and the index only, 7 units in 27.1 s before, 2 units in 9.9 s after.
- **Shared browser** (`--unit-browser shared`): no gain; the browser connects in about 0.15 s. The per-unit floor is about 2.2 s of tool startup plus slightly slower layout per page in small documents.
- **Chapter split** (62 units): equivalent, but local edits barely change (9 to 10 s) because of the per-unit floor, and an empty cache doubles to 115 s.
- **Tagging:** assembly rebuilds one structure tree, with page, annotation and parent-tree references remapped, and fails closed on mixed tagged and untagged units. A gate requires every page's marked content and every annotation to resolve to a reachable element, and the same element counts as the control for headings, tables, figures, lists, code and asides. In overlay mode the folios are artifacts, so the assembled PDF has exactly one /Aside per page fewer than the control (whose renderer tags margin boxes as /Aside); the gate expects exactly that difference. Passes at 29 and 515 pages ([50220682210](https://github.com/blackwell-systems/bibliomatics/actions/runs/50220682210), [50222435388](https://github.com/blackwell-systems/bibliomatics/actions/runs/50222435388)).
- **Process ownership:** a run owns its whole process tree and stops it by ancestry; interrupt and timeout runs are gated to leave no process behind.

With folio overlay, stable anchors, the folio sheet and contents probe overlapping the bodies, and two unit workers, at 515 pages ([50222435388](https://github.com/blackwell-systems/bibliomatics/actions/runs/50222435388); tagged and equivalent in every case):

| Edit | Units (s) | Monolithic (s) |
| --- | ---: | ---: |
| same-length word change | 6.1 | 15.1 |
| one extra page | 6.0 | 14.8 |
| index occurrence moved | 8.2 | 13.9 |
| two extra pages | 8.7 | 13.8 |
| one added index term | 8.2 | 14.9 |
| shared style rule | 34.2 | 14.9 |
| empty cache | 36.3 | 18.5 |

Every local edit is now 1.6 to 2.5x faster than monolithic at this size; an empty cache and a shared style change still take about twice as long, because each unit render has a fixed cost of about 2.6 s (0.74 s process start, 0.6 s CLI setup, about 1 s viewer). Three workers were only marginally faster than two ([50222447491](https://github.com/blackwell-systems/bibliomatics/actions/runs/50222447491)). Chapter split with three workers is equivalent and tagged but slower than part split (local edits 6.8 to 9.8 s, empty cache 93.8 s with 62 units; [50222459864](https://github.com/blackwell-systems/bibliomatics/actions/runs/50222459864)), so units should stay large enough that the fixed cost is small. A local edit spends about 2.7 s rendering and 3.4 s assembling (about 1.7 s of it the folio overlay). Parallel unit parsing, a single integrity check and a cached artifact-marked folio sheet gave no gain beyond runner noise. Final run at 52a878d ([50223614068](https://github.com/blackwell-systems/bibliomatics/actions/runs/50223614068), same configuration):

| Edit | Units re-rendered | Units (s) | Monolithic (s) |
| --- | --- | ---: | ---: |
| same-length word change | 1 | 6.6 | 16.2 |
| one extra page | 1 | 6.6 | 16.2 |
| index occurrence moved | 1 plus index | 9.0 | 16.2 |
| two extra pages | 1 plus contents and index | 9.6 | 16.2 |
| one added index term | 1 plus index | 8.9 | 16.2 |
| shared style rule | all | 38.9 | 16.2 |
| empty cache | all plus folio sheet | 41.6 | 17.3 |

**Full scale with every fix** (2,021 pages, 48 chapters, part split, folio overlay, stable index anchors, two workers; [50224504873](https://github.com/blackwell-systems/bibliomatics/actions/runs/50224504873)). Every case is equivalent, tagged and without fallback; every edit beats a monolithic render, and so do an empty cache and a shared style change:

| Edit | Units re-rendered | Units (s) | Monolithic (s) |
| --- | --- | ---: | ---: |
| none | 0 of 14 | under 1 | 158 |
| same-length word change | 1 | 8 | 155 |
| one extra page | 1 | 8 | 148 |
| index occurrence moved | 2 | 11 | 153 |
| two extra pages | 3 | 12 | 149 |
| one added index term | 2 | 11 | 150 |
| shared style rule | 14 | 105 | 155 |
| empty cache | 14 | 110 | 158 |
| four damaged cache entries | exactly those 4 | 20 | |

**PL2 stress cases** (`stress` experiment): chapters print the pages of neighbouring chapters across unit boundaries, and digit probes wrap when a page number gains a digit. Overlay reconciliation re-renders every page-printing unit until no unit changes its own length or anchors, bounded by `--max-iterations` (default 4); a repeated state refuses at once and an unconverged run falls back to a recorded monolithic render. A first run found a sub-pixel glyph shift after generated page references ("(p. 9)"), because the renderer shapes a `target-counter` inside its own span while the units printed literal text; units now reproduce that span structure ([50228938506](https://github.com/blackwell-systems/bibliomatics/actions/runs/50228938506) passes at 29 pages). At 515 pages, 48 chapters, with every chapter printing its neighbours' pages ([50239154038](https://github.com/blackwell-systems/bibliomatics/actions/runs/50239154038); every case equivalent, tagged, no leftover processes):

| Case | Units re-rendered | Rounds (units changed) | Units (s) | Monolithic (s) |
| --- | --- | --- | ---: | ---: |
| page count change | 8 of 14 | 2 (1, 0) | 17.2 | 14.7 |
| forward and backward targets moved | 2 of 14 | 2 (2, 0) | 8.9 | 14.7 |
| digit-width transition (8 numbers, probe unit 44 to 46 pages) | 14 of 14 | 3 (1, 1, 0) | 48.5 | 14.9 |
| same, `--max-iterations 1` | refused, recorded fallback, equivalent | | | |

**Finding:** once body units print other units' page numbers, an early length change re-renders every unit that prints a shifted number, so reuse pays off only for target moves that keep lengths and for units before the edit; at this size such edits lose to a monolithic render. A consumer whose body cross-references print page numbers gains less from PL3 than one whose references are labels. Fixed-width page-number slots remain a possible explicit design constraint, never a silent formatting change.

**Remaining limits.** Running several unit builds in one long-lived process could save up to about 1.3 s per unit, but the CLI's process-wide logger and cleanup state make concurrent builds in one process unsafe, so it was not attempted. Stable index anchors require the consumer's converter to name occurrence anchors from an edit-stable section ID plus a section-local ordinal. Recto/verso parity never crosses a unit boundary in the fixture (every unit starts recto); per-side unit identity would be needed otherwise. A shared style change still invalidates every unit; a color-only change could route to the PL4 path.

## One layout, several appearances (PL4)

`geometry.py` lays the book out once with CLI 11.6.1 and prints it once per appearance. A digest-pinned in-memory hook prints the primary appearance, applies a paint-only transform to the laid-out pages (colors, theme image sources, page and margin-box paint), fingerprints the geometry, prints again and runs the CLI's own PDF post-processing on each print. A static contract refuses themes whose layout-affecting styles differ (the `wide` theme), and a deliberate geometry change is refused by the browser fingerprint. Each derived PDF is compared with a separate render of the same theme on the same runner: edition comparison, logical anchors, a full-page color raster of every page and an object-by-object comparison of the PDF.

| Pages | Run | Separate light and dark (s) | One layout, two prints (s) | Saving | Raster pages differing |
| ---: | --- | ---: | ---: | ---: | ---: |
| 509 | [50211466889](https://github.com/blackwell-systems/bibliomatics/actions/runs/50211466889) (median of 3) | 24.8 | 16.9 | 32% | 0 of 509 |
| 2,021 (48 ch., theme images) | [50212215638](https://github.com/blackwell-systems/bibliomatics/actions/runs/50212215638) (median of 2) | 221.9 | 154.6 | 30% | 0 of 2,021 |

**Five appearances** (light, dark and three synthetic color-only themes; production mode without the deliberate geometry probe; median of 3; every derived PDF equivalent in both directions):

| Pages | Run | Five separate renders (s) | One layout, five prints (s) | Saving |
| ---: | --- | ---: | ---: | ---: |
| 509 | [50221392208](https://github.com/blackwell-systems/bibliomatics/actions/runs/50221392208), light primary | 57.5 | 23.3 | 59% |
| 509 | same, dark primary | 62.5 | 25.2 | 60% |
| 509 | [50222999949](https://github.com/blackwell-systems/bibliomatics/actions/runs/50222999949), light primary, 2 lanes | 63.1 | 21.5 | 66% |
| 509 | same, dark primary, 2 lanes | 62.4 | 21.1 | 66% |

Custom-property themes with PNG theme images pass in both directions ([50221401242](https://github.com/blackwell-systems/bibliomatics/actions/runs/50221401242)). A **lane** (`--lanes N`) is an extra tab that lays the same publication out again from the CLI's URL; it prints a share of the appearances only if its geometry fingerprint equals the primary layout's exactly, which held in every sample. The lane rows come from a different runner than the one-lane rows. A separate one-lane run ([50223881669](https://github.com/blackwell-systems/bibliomatics/actions/runs/50223881669)) saved 63% but landed on a slower runner (18.4 s per separate render against 12.6 s), so `--compare-lanes` now renders and verifies both lane counts inside one job; that comparison is in progress.

**Five appearances at full scale** ([50227158079](https://github.com/blackwell-systems/bibliomatics/actions/runs/50227158079), 2,021 pages, 48 chapters, theme images, production, median of 2): five separate renders take 726.7 s; one layout with five prints takes 264.3 s with one lane (64% saving) and 249.6 s with two lanes (66%). All five derived PDFs in both lane variants are equivalent to their separate renders (0 of 10,105 raster pages differ). Layout (about 115 s) is paid once; five prints take about 130 s, so printing is now the larger share. A second lane adds only 2 points for twice the layout memory, so one lane is the default.

**With units** (`geometry_units.py`): each unit's final render prints every appearance, and each appearance is assembled from its own unit PDFs. At 109 pages both appearances are equivalent to their monolithic controls and to plain-unit assembly ([50228294271](https://github.com/blackwell-systems/bibliomatics/actions/runs/50228294271)); re-rendering one changed unit for two appearances costs 3.2 s against 5.8 s for one plain render per appearance, and each extra appearance adds only its print (under 0.1 s per unit) plus one whole-book assembly. Derived appearances reuse the primary assembly's recorded rewrite (destinations, links, outline, structure tree) when their joined unit PDFs have the same object graph, otherwise assemble in full: 0.23 s against 0.33 s per appearance at 109 pages, equivalent to the full assembly ([50239457531](https://github.com/blackwell-systems/bibliomatics/actions/runs/50239457531)). Caching derived unit PDFs needs multi-output cache entries; see the [productization design](../../../../docs/architecture/geometry-reuse-design.md).

**Printing** ([50221397142](https://github.com/blackwell-systems/bibliomatics/actions/runs/50221397142), [50223003206](https://github.com/blackwell-systems/bibliomatics/actions/runs/50223003206), 509 pages): a full print takes about 2.1 s and a one-page range about 1.0 to 1.1 s, so about half of each print is a fixed whole-document print relayout and paint. Tagging adds about 0.56 s (27%) per print; untagged output is acceptable only for drafts. Concurrent page ranges in one tab do not overlap, while two tabs print concurrently at the cost of one. A serialized clone of the laid-out DOM is never exact: the browser rounds fractional inline lengths when it serializes styles, which moves boxes by 1/64 px, so lanes lay out instead of cloning. Printing with print media already emulated gives identical output but is no faster (2.3 to 2.5 s against 2.1 s; [50223886318](https://github.com/blackwell-systems/bibliomatics/actions/runs/50223886318)). A draft-only untagged mode (`--untagged-draft`) exists and is labeled as such in its reports; release output stays tagged.

At 2,021 pages one print takes about 21.5 s, and the transform and fingerprints about 4 s per derived appearance, against roughly 100 s of layout paid once. In object-by-object comparison only dates, the file identifier and the browser's structure node IDs differ, and these also differ between two independent renders of one theme. Five appearances, custom-property themes and PNG or JPEG theme images pass at 29 pages ([50216575246](https://github.com/blackwell-systems/bibliomatics/actions/runs/50216575246), [50216578494](https://github.com/blackwell-systems/bibliomatics/actions/runs/50216578494)); five appearances at 509 pages follow.

## Open controls

- PL2 stress cases pass at 29 and 515 pages; a real oscillating layout was not constructed (cycle refusal is unit-tested with a fake).
- Most repetitions are single samples (PL4 timings use medians).
