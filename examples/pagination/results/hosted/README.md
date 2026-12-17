# Hosted sequential pagination baseline

At 2,013 pages the layout interval consumed **95.3–96.8% of render time**
in all four runs. Profile layout first. A browser teardown delay seen on the
local smoke fixture did not recur at comparable magnitude on these runners.

## Measurements

All runs used [the same revision](https://github.com/blackwell-systems/bibliomatics/commit/ebfaef57a5633f990a38f7a5a05d5f3098ad975b)
and the [synthetic benchmark](../../README.md) with caching disabled.
The first value in each pair is the initial run. The second is a forced
repeat on the same runner. Total time includes conversion and verification,
plus edition comparison on repeats. Setup and the separate cross-theme job
are excluded. Scale links open the workflow run. Theme links open the original
report with per-stage timings, disk samples and identities.

| Scale | Theme | Pages | Render (s) | Layout (s) | Total (s) | Max sampled render RSS (MiB) |
| ---: | --- | ---: | ---: | ---: | ---: | ---: |
| [16](https://github.com/blackwell-systems/bibliomatics/actions/runs/50031285744) | [light](16-light.json) | 29 | 5.03 / 5.43 | 2.74 / 2.30 | 5.88 / 6.48 | 1256 |
| [16](https://github.com/blackwell-systems/bibliomatics/actions/runs/50031285744) | [dark](16-dark.json) | 29 | 4.79 / 5.08 | 2.29 / 2.76 | 5.84 / 6.13 | 1344 |
| [16](https://github.com/blackwell-systems/bibliomatics/actions/runs/50031285744) | [wide](16-wide.json) | 27 | 4.42 | 2.52 | 5.26 | 1258 |
| [100](https://github.com/blackwell-systems/bibliomatics/actions/runs/50031948371) | [light](100-light.json) | 109 | 8.66 / 6.82 | 4.75 / 4.53 | 9.70 / 8.27 | 1462 |
| [100](https://github.com/blackwell-systems/bibliomatics/actions/runs/50031948371) | [dark](100-dark.json) | 109 | 7.13 / 6.95 | 4.59 / 4.63 | 8.38 / 8.41 | 1456 |
| [500](https://github.com/blackwell-systems/bibliomatics/actions/runs/50032464578) | [light](500-light.json) | 509 | 44.68 / 45.65 | 38.71 / 40.70 | 47.36 / 49.76 | 1768 |
| [500](https://github.com/blackwell-systems/bibliomatics/actions/runs/50032464578) | [dark](500-dark.json) | 509 | 52.54 / 54.42 | 47.74 / 49.61 | 55.25 / 58.57 | 1763 |
| [1000](https://github.com/blackwell-systems/bibliomatics/actions/runs/50033275188) | [light](1000-light.json) | 1007 | 177.09 / 172.87 | 165.16 / 164.02 | 182.44 / 181.29 | 2295 |
| [1000](https://github.com/blackwell-systems/bibliomatics/actions/runs/50033275188) | [dark](1000-dark.json) | 1007 | 198.14 / 195.81 | 187.50 / 186.44 | 204.19 / 205.16 | 2360 |
| [2000](https://github.com/blackwell-systems/bibliomatics/actions/runs/50034910512) | [light](2000-light.json) | 2013 | 636.46 / 667.93 | 612.44 / 636.64 | 646.61 / 686.77 | 3990 |
| [2000](https://github.com/blackwell-systems/bibliomatics/actions/runs/50034910512) | [dark](2000-dark.json) | 2013 | 628.63 / 595.71 | 606.45 / 576.66 | 638.56 / 613.67 | 3976 |

All five workflow runs passed. The 20 light and dark PDFs passed repeat and
cross-theme comparisons at their respective scales. The 27-page A4 control
passed individual preflight and correctly failed comparison against the 29-page
light reference. All 21 downloaded PDFs passed a separate qpdf check. Each
PDF digest matched its run and preflight reports, and each preflight matched
all 16 numeric index entries. The comparison reports identified the checked
PDFs by SHA-256. The workflow retains its larger artifacts for seven days.

## Interpretation

The runners used four cores and Ubuntu image 20261129.29.1 with Chrome for
Testing 152.0.7977.75. Browser, fonts, renderer, lockfile and toolkit digests
or versions agreed. Kernel and available physical memory varied across some
jobs. Light and dark ran on separate machines. Timing differences cannot be
attributed to palette alone. The sample size is two renders per theme and scale.

CLI progress markers are sampled about every 200 ms. A zero interval can mean
two events appeared in the same sample. Layout includes resource loading, style
processing and reflow. The RSS sample sums resident pages and can double-count
shared mappings. CPU time comes from wait4 and omits work by descendants that
escape child accounting. In particular the low reported CPU percentages at
large scales do not establish that the browser was idle or that additional
workers would fit. Measure whole-job CPU before making a concurrency decision.

Next, instrument browser layout and compare the same content as one document
and multiple explicit spine items. Keep page-side, running head, link and index
checks independent of timings. These measurements establish a sequential
baseline only. Page-label resets, true paged footnotes and visual equivalence
remain open. No parallel speedup has been demonstrated.
