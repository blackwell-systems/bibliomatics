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

The harness samples CLI progress lines, process descendants and output-directory
size at roughly 200 ms intervals. Layout includes asset loading, CSS processing
and reflow. Export includes browser shutdown before PDF processing. Shutdown
after the success marker can include inherited pipes. These wall-clock boundaries
are approximate. User and system CPU are from wait4 for each command and its
waited children. RSS sums can double-count shared pages and miss short peaks or
detached descendants. The disk sample covers generated files inside each run
directory and excludes system temp, browser cache and dependency installation.
Zero samples means unavailable. Sampling overhead is material on short commands.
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

This is an initial PL0 baseline. Page numbering is continuous. Page-label resets,
true paged footnote placement, semantic checks on all running heads, independently
timed asset/CSS phases, and raster acceptance remain open.
The [hosted measurements](results/hosted/README.md) cover every scale through
2,013 actual pages. Never extrapolate throughput from the smoke fixture.
See the [research roadmap](../../docs/architecture/parallel-pagination-roadmap.md).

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
