# Parallel pagination handoff for issue #51

## Next task

Choose among the next steps in the [roadmap](parallel-pagination-roadmap.md#next-steps):

- PL3 at full scale with folio overlay, stable index anchors and tagged assembly;
- PL4 with five appearances and cheaper printing;
- the PL2 stress cases;
- repeated samples and tagging of assembled PDFs.

The quadratic layout cost is fixed upstream (Core 2.46.0, CLI 11.5.0 and later); measure new work on CLI 11.6.1 (`--renderer 11.6.1`) as well as the 11.3.3 baseline.

Keep the standard publishing path available throughout.

Read [agent guidance](../../AGENTS.md), the [PL0 to PL6 roadmap](parallel-pagination-roadmap.md), the [measurements](../../examples/pagination/results/partition/README.md) and the latest comments on [#51](https://github.com/blackwell-systems/bibliomatics/issues/51). Integrate directly on main. All renders and measurements run on GitHub Actions, through the manual `pagination-baseline` workflow; local work is limited to editing and the offline tests. Keep fixtures and reports public-safe and synthetic.

The maintainer authorized:
- hosted dispatch for this research;
- the research-only renderer patch, under the ledger in the roadmap.

The maintainer has not authorized:
- a release or production pin change;
- a distributed renderer fork;
- an upstream submission (no longer needed: the fix is upstream).

## What is verified (2026-12-17)

- **Measurement.** Progress markers are timestamped on arrival, exit time comes from a blocking wait, and Linux records whole-tree CPU as a lower bound. Raster sampling covers every page without extracted text.
- **PL1.** Spine items (part or chapter split, from one conversion) and independent units render on the unpatched renderer. The one-entry configuration control is equivalent to the monolithic render.
- **PL2 spines.** The reconciled (two-pass) and spliced (one pass plus a stand-in blank render) spines are equivalent to the monolithic render through 2,021 pages in light, and through 515 pages in dark, except for destination names.
- **PL2 assembly.** Assembled units are equivalent under every edition rule, including names, at 29 pages in light and dark.
- **Renderer patch.** `offset-walk` (`renderer_patch.py`, checked by `test_offset_walk.mjs`) is equivalent to the unpatched renderer under every edition rule at 515 and 2,021 pages. At 2,021 pages it reduces the monolithic render from 816 s to 139 s. With the patch, the spliced spine is no faster than the monolithic render at that size.
- **Upgrade.** CLI 11.6.1 renders 2,021 pages in 116 s against 814 s for 11.3.3 on one runner; its spliced spine and assembled units are equivalent to its monolithic render. Its output differs slightly from 11.3.3 ([results](../../examples/pagination/results/partition/README.md#renderer-upgrade-cli-1161)).
- **Assembled units at full scale.** Equivalent at 2,013 pages: 223 s against 872 s unpatched, 59 s against 96 s patched.
- **PL0 controls.** Front-matter roman labels and paged footnotes pass in light and dark.
- **Profiling.** `--profile-cpu` and the `profile` experiment produce mapped CPU profiles of layout.

**Still open:**
- the named PL2 stress cases;
- PL3 and PL4 at full scale with their fixes (see the [measurements](../../examples/pagination/results/partition/README.md));
- repeated samples;
- tagging of assembled PDFs.

## Historical PL0 notes

The [hosted baseline](../../examples/pagination/results/hosted/README.md) records five workflow runs and eleven original JSON reports at revision `ebfaef57a5633f990a38f7a5a05d5f3098ad975b`. At 2,013 pages the layout interval was 95.3 to 96.8% of render time.

## Reproduce the control

Use the [benchmark prerequisites](../../examples/pagination/README.md) and
[workflow](../../.github/workflows/pagination-baseline.yml) for exact tool installation.
The hosted jobs used Ubuntu 24.04, Go 1.27.4, Node 22.23.5, Asciidoctor 2.0.23,
Vivliostyle CLI 11.3.3, Viewer and Core 2.45.1, and Chrome for Testing 152.0.7977.75.
Use the pagination lockfile. The publishing acceptance example has its own versions.

Run in a clean checkout with an absolute browser path in `CHROME` and a free
five-digit port. Record the actual Git SHA and use a new directory for every run.

```sh
set -eu
git status --short
git rev-parse HEAD
npm --prefix examples/pagination ci --ignore-scripts --no-audit --no-fund
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
python3 -m unittest discover -s examples/pagination
work=$(mktemp -d "$PWD/build/pl0.XXXXXXXX")
python3 examples/pagination/benchmark.py --browser "$CHROME" --out "$work/light" \
  --scale 16 --theme light --repetitions 2 --port 14571
jq -e '.passed and (.runs | length == 2) and all(.runs[]; .passed)' "$work/light/report.json"
```

Inspect each run's PDF, targets, preflight and digest. Check the second run's
`parity.json`. Use the same port across sequential controls because Vivliostyle
encodes it in destination names. The [workflow](../../.github/workflows/pagination-baseline.yml)
also shows the exact negative geometry and cross-theme checks. An exit status
alone cannot demonstrate the expected reason for a negative result.

## Work order and decision points

Original PL0 and PL1 plan, kept for reference. Items 1 to 4 are largely done (see above). Item 5 was measured for unassembled units only.

1. **Close measurement gaps.** In [profile_run.py](../../examples/pagination/profile_run.py)
   retain the existing timestamps and add whole-job CPU accounting where available.
   The current wait4 totals can omit browser descendants. A zero interval may mean
   two markers arrived within one 200 ms poll. Separate resource loading, styles
   and reflow where observable. Add controls for page-label resets, running heads,
   actual paged footnotes and raster comparisons. Report unsupported cases.
2. **Compare three layouts on one host.** Keep the existing monolithic control.
   Extend [fixture.py](../../examples/pagination/fixture.py) using its four sectors
   and eight instruments. Try a native multi-spine publication first, then four
   independently rendered units with one worker. Preserve stable anchors,
   forward and backward references, captions, the TOC and all 16 index entries.
   Compare the same theme, source, toolchain and fonts. Include all conversion,
   reconciliation, assembly and verification costs.
3. **Record each boundary.** Capture input digests, actual page count, physical
   start, printed labels, recto blanks, incoming and outgoing counters, running
   strings, deferred content, anchor coordinates and cross-unit obligations.
   Exercise a changed page count, an inserted blank, a moved target and a
   digit-width transition. Reject ambiguous or cyclic reconciliation. Preserve
   the sequential fallback and record the smallest failing fixture.
4. **Prove equivalence before scaling.** Use [benchmark.py](../../examples/pagination/benchmark.py)
   and the [PDF verification guide](../guides/pdf-verification.md). Check ordered
   text, page geometry, labels, outlines, destinations, every link, numeric
   references, embedded fonts, blanks and representative raster pages. A simple
   PDF concatenation loses publication state. A faster invalid output fails.
5. **Then measure concurrency.** Compare one, two and three workers with separate
   browser profiles, ports, scratch directories and output paths. Verify logical
   anchors and physical targets despite port changes. Keep one parallelism
   dimension active. Measure memory, CPU, disk, failure isolation and cancellation.
   Stop increasing worker count when resources or correctness regress.

Use [#49](https://github.com/blackwell-systems/bibliomatics/issues/49) for generic
build scheduling and caching, and [#33](https://github.com/blackwell-systems/bibliomatics/issues/33)
for multi-theme review. Leave incremental reuse and shared geometry to PL3 and PL4.
Before handoff, run the [contributor checks](../../CONTRIBUTING.md), Python fixture
tests and workflow lint. Record exact revisions, commands, reports, failures,
missing checks and the decision on the next experiment in [HANDOFF](../../HANDOFF.md).
