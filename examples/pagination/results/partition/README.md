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

## Open controls

- The named PL2 stress cases are not yet exercised: a changed page count, a moved target and a digit-width transition.
- Repetitions are single samples.
- The assembled PDF is untagged where the control is tagged.
