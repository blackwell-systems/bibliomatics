# Render batch benchmark

This public synthetic benchmark runs six actual PDFs using the existing acceptance
manuscript, Asciidoctor, native parser and index generator, and Vivliostyle. Two
shared preparation stages feed the six jobs. It runs a cold sequential batch,
a warm three-worker batch, a forced three-worker batch and a theme-only edit.
Every PDF is extracted from its cached artifact and checked with the native PDF
verifier, including numeric print-index destinations. Independent cold and
parallel renders are compared for edition parity and visual equivalence.

The existing publishing acceptance CI installs the tools and calls:

    bash examples/render-batch/benchmark.sh build/bibliomatics examples/acceptance/node_modules/.bin/vivliostyle build/render-batch-benchmark

Reports include per-stage durations, GNU time measurements and a summary. They
are small-fixture measurements, not a speed prediction for large books.
The fixture uses separate scratch directories and explicit per-job server ports
on an exclusively owned Linux CI host. It does not claim arbitrary renderer
isolation, host-wide resource quotas or independent release acceptance.

## Multi-theme pagination batch

`pagination-batch.py` schedules the PL0 pagination fixture (see `../pagination`)
with `render-cache --plan`: one shared conversion stage and one render stage per
theme (light, dark and an A4 geometry), each in its own scratch directory on a
stable port. It runs these scenarios:

- **Cold sequential:** every stage renders.
- **Warm:** every stage is a cache hit.
- **Forced parallel** with two and three workers.
- **Single-theme edit:** only that theme renders.
- **Shared-input edit:** the conversion and every theme render.
- **Interrupt and resume:** a forced rebuild is stopped once its first theme is republished. The resume reuses completed stages and renders the rest.

Every PDF passes native preflight with every print-index entry. Forced parallel
and resumed PDFs must match the clean sequential PDF of the same theme under
the native edition comparison. The workflow's `batch` experiment runs it at a
chosen scale, optionally with the research renderer patch. Timings are
single-host samples, not consumer predictions.
