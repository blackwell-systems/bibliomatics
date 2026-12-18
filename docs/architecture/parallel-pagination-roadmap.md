# Parallel and incremental pagination research roadmap

Status: approved research direction, not implemented or accepted runtime capability. Tracking [#51](https://github.com/blackwell-systems/bibliomatics/issues/51). Practical shared preparation, trusted batch caching and bounded build scheduling remain in [#49](https://github.com/blackwell-systems/bibliomatics/issues/49); multi-theme output review remains in [#33](https://github.com/blackwell-systems/bibliomatics/issues/33).

## Mission and scope

Large continuously paginated technical publications can contain thousands of pages and several reading themes. Repeated full pagination after localized edits or palette changes may dominate iteration cost. Investigate whether independent layout units, incremental reconciliation and reuse of geometry can reduce that cost while delivering one coherent, searchable, navigable PDF per requested edition.

Bibliomatics remains a renderer-independent publication verification toolkit. This is a bounded opt-in investigation under the [product scope and complexity budget](product-scope.md), justified by large-publication rendering cost. Do not replace the native semantic parser, require a new renderer or browser fork for ordinary use, introduce distributed execution, or change editorial authority. Keep production publication schedules independent of research success. Only public synthetic or appropriately licensed fixture material may be committed here; private consumer measurements and artifacts remain in their own authorized workspaces.

## Starting point: what the current engine does

A reproducible initial research baseline is Vivliostyle CLI 11.3.3 with Viewer 2.45.1. Pin exact commits, package and browser identities in each experiment; a version label alone is insufficient.

- [CLI PDF output](https://github.com/vivliostyle/vivliostyle-cli/blob/v11.3.3/src/output/pdf.ts) waits for viewer typesetting completion before invoking browser PDF generation. Separate those phases when profiling.
- [Core publication traversal](https://github.com/vivliostyle/vivliostyle.js/blob/v2.45.1/packages/core/src/vivliostyle/epub.ts#L3352) advances through publication spine items in order.
- [Core page layout](https://github.com/vivliostyle/vivliostyle.js/blob/v2.45.1/packages/core/src/vivliostyle/ops.ts#L3087) accepts preceding layout position; flow, counters and deferred references can affect following pages. The core already has logic for explicit spine start pages and subsequent counter corrections.

These are source observations, not profiles. Browser renderer processes and native rasterization may already use parallel resources. Establish where time is actually spent before attempting a fork. Independent PDFs can already run concurrently through the separate build workstream; this study concerns work **within** a logical publication render and across equivalent layout variants.

## Research questions

1. Can independent publication units be laid out concurrently under a declared boundary contract, and assembled without semantic or navigational loss?
2. Can page offsets, parity, counters and page-dependent references converge with only affected units being laid out again?
3. Can an unchanged unit be reused after a localized manuscript edit, despite shifts in the following units' global page numbers?
4. Can themes with identical layout-affecting inputs reuse a geometric layout or paginated DOM and independently produce correct appearances?
5. Which measured bottlenecks justify changes upstream or an isolated renderer fork rather than orchestration around existing interfaces?

Treat every answer as an empirical result with explicit supported scope, not a promise of arbitrary CSS equivalence.

## PL0 — Reproducible baseline and profiling (first priority)

Build a redistributable synthetic technical publication generator or fixture extending the existing public acceptance examples. Include multiple parts/chapters, recto starts, blank pages, chapter/section counters, running heads, page-number resets, long tables and listings, diagrams with fixed and intrinsic sizes, footnotes, forward/backward links, TOC and numeric subject/API-style indexes. Include intentional negative cases. Generate small fast controls and scalable workloads around 100, 500, 1,000 and 2,000 pages; record **actual** page counts. Use multiple themes, including a geometry-changing negative control.

Measure clean sequential and warmed-but-forced independent runs on a fixed host and toolchain. Separate preparation, source conversion, asset load, browser startup, stylesheet processing, typesetting/reflow, PDF export, finalization and verification as far as observable. Record elapsed and CPU time, process-tree peak memory (not only parent RSS), CPU utilization, peak scratch/disk use, output size, page count and trace/progress data. Capture repetitions and variability, host/core/RAM limits and exact commands; keep cache-disabled and cache-hit timing distinct.

**Exit:** runnable public fixture, machine-readable benchmark reports, independent sequential reference artifacts and a measured bottleneck breakdown. Select the next experiment by measured leverage. No throughput claim or engine change is required to pass PL0.

## PL1 — Partitioned layout using unmodified tools

Begin with a strictly bounded publication profile using explicit part or chapter boundaries, not arbitrary page ranges. Compare native multi-spine input and separately rendered units with the monolithic sequential reference. Use stable logical anchor identifiers and isolated browser profiles, server ports, temporary paths and assets. Investigate explicit start-page/counter configuration supported by the pinned renderer; do not infer compatibility from the existence of an option.

Produce per-unit manifests with source and toolchain identity, actual length, local anchors and page coordinates, incoming/outgoing boundary state, page labels, required dependencies and any unsupported features. Measure one, two and three workers before increasing concurrency. Prefer coarse units and one parallelism dimension at a time; balance large and small units without exceeding host limits.

**Exit:** independent units successfully render, and a small assembled fixture passes same-theme sequential-reference checks. Record incompatibilities and retain a monolithic fallback. No concatenation-only PDF is sufficient.

## PL2 — Global pagination reconciliation

Define an explicit boundary contract. Separate physical ordinal, printed page label, page-side parity and named CSS counters. Account for recto/verso blanks, numbering resets, inherited counters, named pages, running strings/heads, page groups, deferred floats, footnotes, cross-unit content and style context. A boundary is reusable only when the relevant incoming state is known and equivalent, or the profile provably resets it.

Candidate algorithm:

1. Layout eligible units using declared or provisional boundary inputs, retaining actual page lengths, anchors and state.
2. Compute physical prefix offsets, page-side constraints, counter transfers and a global destination map. Build global TOC/index obligations from logical identities, not guessed page numbers.
3. Resolve cross-unit references and page-dependent generated content, identify affected units, and rerender them with corrected state. Changes to digit widths, line wraps, blanks or index length can invalidate downstream or earlier units.
4. Compare ordered state/destination/length signatures across passes; stop only when the supported boundary contract and all required references are consistent. Bound iterations, detect cycles, refuse incomplete/ambiguous state and fall back to the clean sequential reference.

Investigate fixed-width page-number slots only as an explicit compatible design constraint, never a silent formatting modification. Assembly must reconstruct or preserve document-level outlines, name trees, annotations (including cross-unit link targets and destination coordinates), page labels, metadata and any required tagging/accessibility/reading order. PDF page merging alone does not establish these properties.

**Exit:** positive convergence tests, negative/cycle/unsupported-state cases, exact physical lookup and link verification on actual PDFs, and independent same-theme comparison. Document the supported CSS subset and unsupported features.

## PL3 — Incremental layout and restart

Use [#49](https://github.com/blackwell-systems/bibliomatics/issues/49) for orchestration and artifact identity rather than introducing a competing generic cache. A partition identity binds consumed source, assets, fonts, resolved styles, renderer/browser/toolchain, relevant configuration, incoming layout state, reference obligations and supported contract/schema version. A cached unit with changed incoming state is not necessarily reusable. Separate reusable geometry from page labels, absolute references and final assembled artifacts.

Exercise localized edits that preserve length, add/remove pages, change recto parity, move anchors, affect a forward reference, change shared styles/assets/fonts and alter the index. Recompute the affected dependency closure and demonstrate clean-reference equivalence. Test missing, corrupted, stale and interrupted output; atomically publish only complete verified artifacts. Keep independent receipt/approval semantics and forced full reproduction.

**Exit:** measured reuse and invalidation behavior, correct offset propagation, recovery tests and independently verified edited PDFs. Report cases where full rerender remains necessary.

## PL4 — One geometry, multiple appearances

Treat geometry reuse as a distinct research hypothesis, not a claim that themes are automatically interchangeable. Establish an explicit allowed paint/asset variation contract. Compare resolved layout-affecting CSS and generated content, page masters, font metrics, image intrinsic sizes, display/visibility behavior, borders, spacing, writing direction, clipping and all relevant pseudo-elements. Include theme-specific SVGs with proven equal dimensions and distinct appearance.

Investigate in order: shared preparation/HTML, isolated theme styling, reusable paginated DOM or layout representation, then separate paint/PDF export. Test whether the pinned engine actually avoids pagination on a theme switch; inspect traces rather than relying on elapsed time alone. A theme that changes geometry, visibility, contents or reference widths must be independently paginated.

Compare actual page counts, normalized text/geometry, anchor positions, label/index values and links across themes where the contract requires equality. For visual correctness compare each optimized theme to its own independently rendered same-theme control. Recheck contrast, clipping, theme-specific diagrams and extraction; expected palette differences are not a visual regression.

**Exit:** supported theme contract, rejection of deliberate geometry changes, measured cost of layout versus appearance/export, and independently verified PDFs. If geometry reuse cannot be made correct with reasonable complexity, retain separate pagination.

## PL5 — Upstream optimization or isolated renderer fork

Only proceed after measured PL0 bottlenecks and PL1–PL4 experiments show a clear limitation in the existing renderer. Prefer upstream contributions or a small instrumentation/adapter patch to a long-lived fork. Candidate investigations:

- CLI: phase instrumentation, browser lifecycle and output orchestration.
- Core: explicit serializable layout-boundary state, isolated workers per eligible spine/partition, deterministic reconciliation and separation of layout from paint where feasible.
- Chromium/browser: use existing profiling and printing capabilities; browser engine modification is a last resort, not an initial deliverable.

Do not blindly parallelize stateful DOM/layout loops or share mutable formatting state across workers. Prove worker isolation, cancellation, bounded memory and deterministic results. Renderer code, dependencies and distribution remain separate from the standard-library-only Apache-licensed Bibliomatics core. The examined upstream [CLI](https://github.com/vivliostyle/vivliostyle-cli) and [Core](https://github.com/vivliostyle/vivliostyle.js) use AGPL licensing; confirm exact pinned license terms, notices and corresponding-source obligations before modifying or distributing. Keep a patch ledger, upstream compatibility matrix, security update plan and explicit rollback. No fork or package release is authorized merely by adding this roadmap.

**Exit:** documented evidence-backed go/no-go decision. If proceeding, an isolated reproducible prototype and independent regression tests against the upstream control; no production adoption until PL6.

## PL6 — Acceptance and downstream adoption

Use existing [PDF verification](../guides/pdf-verification.md), edition comparisons, raster comparison, source/dependency receipts and independent review. Extend verifiers only for demonstrated missing checks, never to accommodate wrong output. Required tests include ordered content and extractable text, page geometry/labels, fonts, outlines, named and physical destinations, every internal link and numeric print-index obligation, expected external links, relevant metadata and accessibility, clipped/overflowing content and intentional blanks. Capture actual artifacts and results; a gate not run or unsupported is not a PASS. Compare optimized same-theme output to an independent clean sequential control; distinguish edition equivalence from strict byte reproducibility.

Benchmark clean sequential, cold optimized, warm cache, independent forced repeat, one-part edit, shared-input edit, theme-only change, interrupted/resumed builds and resource-limited cases. Compare total end-to-end time, CPU, memory, disk and cost including reconciliation and verification, not just a selected fast phase. Report distributions and failures. Amdahl's law gives an ideal bound, not a target: speedup = 1 / ((1 - p) + p / n) for parallelizable fraction p and n workers before overhead; measure p and actual synchronization/reflow overhead. Do not extrapolate small fixtures to thousands of pages without evidence.

An opt-in consumer trial must use its authorized private workspace, same pinned baseline and required independent gates. Adoption requires meaningful measured benefit, explicit scope/maintenance review, preserved sequential fallback, versioned compatibility and maintainer approval. No publication acceptance, hosted dispatch or release authorization is inferred.

## Sequencing and decisions

| Phase | State | Decision/gate |
| --- | --- | --- |
| PL0 | [Hosted baseline measured](../../examples/pagination/results/hosted/README.md); exact progress markers, whole-tree CPU and blank-page rasters added; page-label reset and paged footnote controls measured in light and dark | Public fixture and instrumented baseline |
| PL1 | Exit met on the synthetic fixture: spine items and independent units render; [results](../../examples/pagination/results/partition/README.md) | Existing renderer first |
| PL2 | Harness prototypes equivalent through 2,021 pages (reconciled and spliced spines, assembled units); stress cases (page count, moved targets, digit transitions, bounded non-convergence) equivalent at 29 and 515 pages; printed cross-unit page numbers limit reuse | Bounded reconciliation and valid assembly |
| PL3 | Measured on the synthetic fixture: exact-key unit reuse, folio overlay and stable index anchors, equivalent through 2,021 pages; tagged assembly; every local edit 12 to 19x faster than monolithic at 2,021 pages (8 to 12 s against about 150 s), and an empty cache faster too; [results](../../examples/pagination/results/partition/README.md#incremental-units-pl3) | Dependency-correct incremental reuse |
| PL4 | Measured on the synthetic fixture: one layout printed per appearance, equivalent per theme through 2,021 pages, 64% saving for five appearances at 2,021 pages (726.7 s to 264.3 s); [design note](geometry-reuse-design.md); [results](../../examples/pagination/results/partition/README.md#one-layout-several-appearances-pl4) | Geometry/appearance equivalence or separate render |
| PL5 | Root cause fixed upstream in Core 2.46.0; the research patch is superseded by upgrading (see below) | Smallest justified upstream change/fork; explicit decision |
| PL6 | Planned | Independent correctness, benchmark and opt-in adoption |

PL4 profiling may run alongside PL1–PL3 once PL0 establishes the baseline. PL5 is conditional, not a prerequisite for useful earlier work. Each checkpoint records exact source revisions, commands, artifacts, successful and failed gates, remaining limitations and rollback. Stop or narrow the experiment if the maintenance burden outweighs measured benefit. The existing sequential renderer and accepted publication pipeline remain available throughout.

## Findings to date and patch ledger

**Root cause.** A CPU profile of the monolithic render showed the cost that grows with document length. `getFirstInFlowElementAtOrAfter` (Core 2.45.1 `ops.ts:1280`) finds a page's first block with a TreeWalker that descends into every earlier element, so page layout is quadratic in document length. Partitioning hid this by keeping each document short.

**Upstream fix.** Vivliostyle fixed the same search in Core and Viewer 2.46.0 ([vivliostyle.js #2217](https://github.com/vivliostyle/vivliostyle.js/pull/2217), 2026-11-03), included in CLI 11.5.0 and later. On the same runner at 2,021 pages, CLI 11.6.1 (Core 2.47.2) renders the monolithic fixture in 116 s against 814 s for 11.3.3, and the spliced spine and assembled units remain equivalent on it ([results](../../examples/pagination/results/partition/README.md#renderer-upgrade-cli-1161)). Its output is not identical to 11.3.3 (sub-point crop box and small raster differences), so a consumer upgrade needs a fresh proof. Lesson: check upstream release notes before profiling a pinned dependency.

**The patch.** The research patch `offset-walk` (`examples/pagination/renderer_patch.py`) rejects whole subtrees that end before the target offset. It made a 2,021-page monolithic render 5.9x faster (layout 7.8x), with output equivalent under every edition rule. See the [results](../../examples/pagination/results/partition/README.md).

Patch ledger:

- **License.** Vivliostyle CLI 11.3.3, Core 2.45.1 and Viewer 2.45.1 declare AGPL-3.0 in their package metadata. The patch is applied only to the isolated research installation under `examples/pagination/node_modules`. It is not distributed or used by the Bibliomatics core, and its full text is recorded in the repository.
- **Identity.** It applies only when the viewer bundle digest equals the pinned release (`fcc36dd4…`). The patched digest (`50d1e726…`) is recorded in every report.
- **Rollback.** Reinstall the locked packages (`npm ci`), or omit `renderer_patch.py`. Nothing else depends on the patch.
- **Compatibility.** It is verified only for Core and Viewer 2.45.1. Any renderer upgrade refuses to patch until the patch is re-derived from the new source and re-verified with `test_offset_walk.mjs` and the `patch` experiment.
- **Upstream.** Already fixed upstream (Core 2.46.0); no submission is needed. The patch remains only as a research control for 11.3.3.
- **Security updates.** A renderer security release takes precedence. The patch is then dropped or re-derived; it is never applied to an unverified bundle.
- **Production use.** Not recommended: upgrade to CLI 11.5.0 or later instead.

## Next steps

1. **PL4 productized (v1, monolithic path):** `bibliomatics appearances check|render` per the [design note](geometry-reuse-design.md); hosted acceptance passes at 29, 109 and 515 pages against independent separate renders ([50242632848](https://github.com/blackwell-systems/bibliomatics/actions/runs/50242632848): 41.1 s against 73.8 s for five appearances). `verify --manifest`, lanes and draft are covered by acceptance, and the 2,021-page acceptance passes ([50243690508](https://github.com/blackwell-systems/bibliomatics/actions/runs/50243690508): five themes in 406.3 s against 725.2 s for separate renders, every derived theme 0 of 2,021 raster pages differing). The AGPL review of the in-memory hook is required before any release.
2. **Own renderer driver first** (maintainer decision): a driver around the unmodified Vivliostyle viewer with a persistent browser, replacing the in-memory CLI rewrite used by `appearances` (removing the AGPL derivative-work question) and the per-render CLI startup that dominates PL3's per-unit cost. Design: [renderer-driver-design.md](renderer-driver-design.md), approved. **D0 passes at 29 pages** ([50247444857](https://github.com/blackwell-systems/bibliomatics/actions/runs/50247444857)): the driver PDF equals the CLI PDF under edition, logical, full raster and semantic object comparison, with only three masks (dates, structure node IDs, and sub-1e-4 real precision from the CLI's single-precision rewrite); 1.5 s against 2.5 s for the CLI. D0 also passes at 109 and 515 pages ([50247660616](https://github.com/blackwell-systems/bibliomatics/actions/runs/50247660616), [50247664070](https://github.com/blackwell-systems/bibliomatics/actions/runs/50247664070)). The driver now reproduces the CLI's real-number formatting and whole-file save, so only dates and structure node IDs are masked (9cba468). **D2 passes at 29 pages** ([50251466609](https://github.com/blackwell-systems/bibliomatics/actions/runs/50251466609)): five themes covering scoped custom properties, text-stroke, color-mix, color-scheme, a numeric paint role and a colliding palette, derived from one sentinel layout, are equivalent to their CLI separate renders (4.2 s against about 17 s). Real-world theme patterns now proven end to end in the roles fixture: `color-mix()` over colour-role custom properties in a shared stylesheet (evaluated statically in Go, 01a9b15), margin-box and `@page` paint, `./` image paths and code text containing `data=` (1c01c4e). The driver also supports Chrome for Testing 159.0.8154.112, proven equivalent to the CLI on 159 at 29, 109 and 515 pages (fda66e4; [50257711233](https://github.com/blackwell-systems/bibliomatics/actions/runs/50257711233)). The role contract also reconciles differences that cannot change output: stylesheet structure compared by CSS tokens, custom properties nothing consumes ignored and reported, `@page { background-color }` absent in one appearance materialized as `transparent` when that is exact, and declaration names read past comments (88f7545, 68f1533); proved at 29, 109 and 515 pages on Chrome 152 and 159 ([50261603960](https://github.com/blackwell-systems/bibliomatics/actions/runs/50261603960), [50261612602](https://github.com/blackwell-systems/bibliomatics/actions/runs/50261612602), [50265026298](https://github.com/blackwell-systems/bibliomatics/actions/runs/50265026298)). A macOS-only launch difference (the driver added `about:blank` where puppeteer omits it because the CLI passes `-AppleLanguages (en)` on darwin) is fixed by mirroring puppeteer's rule exactly (2642ff6); a macOS job is being added to the driver spike. Maintenance procedure for new Vivliostyle and Chrome releases: [renderer maintenance](../guides/renderer-maintenance.md). It also covers a role-based appearance transform: real theme stylesheets were found to use patterns the value-based v1 contract refuses (custom properties set on scoped selectors, paint inside `-webkit-text-stroke`, `color-mix()` colors, `color-scheme` declarations, and palettes where one theme reuses a value for roles another separates, which makes value-to-value mapping impossible from any primary). The proposed fix lays out once with a synthetic sentinel palette, one unique color per paint role, and derives every appearance, the primary included, by mapping sentinels to each theme's resolved values, with color functions evaluated statically and anything inexact refused.
3. **PL3 on the driver:** `bibliomatics units check|render|verify` (research preview, opt-in) passes acceptance at 29, 109 and 515 pages against CLI monolithic controls ([50250901227](https://github.com/blackwell-systems/bibliomatics/actions/runs/50250901227), [50251257555](https://github.com/blackwell-systems/bibliomatics/actions/runs/50251257555), [50251268638](https://github.com/blackwell-systems/bibliomatics/actions/runs/50251268638)); at 515 pages a page-adding edit takes 10.6 s against 20.7 s, while an empty cache (30.8 s) still loses, about 10 s of it the folio sheet. Since then: one browser with concurrent tabs, a chunked folio sheet and per-document cache entries make a cold build at 515 pages 14.95 s against 16.33 s for the CLI and a page-adding edit 5.96 s against 13.72 s ([50256206270](https://github.com/blackwell-systems/bibliomatics/actions/runs/50256206270)); an unchanged edition is reused in 0.80 s (63f3a90); per-unit re-render reasons are recorded and gated (2539c3c). Contract extensions for real-world books: folios suppressed on blank and named pages through a per-page map (3be41a5), `@page :first` margin suppression (1f7950f), running strings with several setters and book-wide counters computed by a static cascade (a5f8775); an index boundary with `break-before: page` rendered for its start side (54ca722). All five extensions pass at 29, 109 and 515 pages ([50261514383](https://github.com/blackwell-systems/bibliomatics/actions/runs/50261514383)): at 515 pages a cold build is 17.7 s against 19.2 s for the CLI and edits on every design 7.2 to 7.6 s against 16.7 to 19.3 s; a browser pool (0be659b) does not pay on a 4-vCPU runner, so the default stays one browser. **Units with appearances** (design approved, 4f00732 onward): one sentinel layout per unit printed per appearance, per-appearance assembly with the PL4 reuse fast path, acceptance in progress. Concurrent tabs measured about 20 to 40% slower per render than separate browsers; the tabs do not share a renderer, so the cause is shared browser-level work.
4. **PL2 at 2,023 pages passes** ([50246700427](https://github.com/blackwell-systems/bibliomatics/actions/runs/50246700427)): every stress case equivalent, including a 665-page edit that widens 106 page numbers (3 rounds) and the bounded fallback; and an explicit fixed-width page-number slot design option for consumers that print cross-unit page numbers.
5. **Upgrade consumers.** A consumer moving to CLI 11.5.0 or later re-proves its editions, then adopts parse reuse, batch themes, PL4 and PL3 as each is proven.
6. **Memory-aware worker admission (#49, done).** Keep multiple render workers as an option, admitted by available memory, with a stable port per output so destination names stay comparable.

The existing sequential renderer and accepted publication pipeline remain available throughout. No release or production pin change is implied.
