# Parallel pagination handoff for issue #51

**Next task** — Find out whether splitting a single publication into four explicit
parts reduces layout cost with one worker while preserving the sequential PDF.
Start with a correctness control at scale 16. Use scale 500 for the first timing
comparison. Keep the standard publishing path available throughout.

Read [agent guidance](../../AGENTS.md), the [PL0–PL6 roadmap](parallel-pagination-roadmap.md)
and the latest comments on [#51](https://github.com/blackwell-systems/bibliomatics/issues/51).
Check current main and local changes before editing. The maintainer requested direct
integration on main without new branches. Keep all fixtures and reports public-safe
and synthetic. No private consumer material, production pin change, release,
renderer fork or additional hosted dispatch is authorized by this handoff.

## What is verified

The [hosted baseline](../../examples/pagination/results/hosted/README.md) contains
links to all five workflow runs and eleven original JSON reports. The measured
revision was `ebfaef57a5633f990a38f7a5a05d5f3098ad975b`. The evidence was committed
at `393d9d37d1f89461448f8ffc51c833ca3312550f`. The PDFs are temporary Actions
artifacts with seven-day retention. Regenerate independent controls if they expire.

- Nominal scales 16, 100, 500, 1,000 and 2,000 produced 29, 109, 509, 1,007 and
  2,013 pages. Light and dark each ran twice with caching disabled. All repeat
  and cross-theme edition comparisons passed. The 27-page A4 control passed
  preflight and correctly failed comparison with the 29-page light reference.
- At 2,013 pages rendering took 595.71–667.93 seconds. The measured layout
  interval consumed 95.3–96.8% of that time. Maximum sampled process-tree RSS
  was about 3.90 GiB. The interval includes asset loading, styles and reflow.
- Doubling the workload from 509 to 1,007 pages increased render time about
  fourfold. This motivates a one-worker partition test. It does not prove a
  complexity bound, a parallel speedup or safe worker capacity. Each theme ran
  on a separate hosted machine. The benchmark has no intra-document workers yet.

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
