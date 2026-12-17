# Render cache and visual comparisons

The toolkit provides independent commands rather than mandating a renderer.

Render cache example:

    bibliomatics render-cache --root . --input book/chapter.adoc --input book/style --output build/chapter.pdf --identity 'renderer=v1;fonts=v1;os=linux' -- renderer book/chapter.adoc -o '{output}'

The command must create a single nonempty file at the placeholder path. The cache fingerprints all declared input file contents, argv and the supplied toolchain identity. A corrupt artifact or changed input triggers a rebuild. Failed rendering preserves an existing artifact. Inputs must not include the output directory. Use --force for full release verification. Consumers must declare all inputs, including fonts, lockfiles, cross-reference context, renderer settings, generated figures and other relevant dependencies. The cache does not infer external dependencies or establish renderer determinism. On Linux/macOS it uses advisory workspace and output locks; other platforms use conservative exclusive workspace ownership.

Visual comparison example (requires Poppler pdftoppm):

    bibliomatics visual --reference approved.pdf --candidate candidate.pdf --dpi 96 --report build/visual.json

Comparison checks page count, dimensions and per-page RGB pixel change fraction, rasterized at the same DPI. A pixel is changed if any channel differs by more than --channel-threshold. Each page must satisfy --allowed-changed-fraction (0–1); defaults are exact comparison. Keep approved baselines under review, not automatically regenerated on CI failure. Use a consistent renderer, font and Poppler environment; do not interpret a match as proof of layout quality or accessibility. A visual change can be intentional; inspect it and explicitly approve a replacement baseline. Missing baselines must not be called a successful regression comparison.

## Optional render inputs

Repeat `--optional-input PATH` for explicitly optional, root-relative regular files. A missing optional file has a distinct fingerprint from a present file, and creation, deletion or modification invalidates a previous cache entry. Missing required inputs still fail. Optional directories, symlinks and conflicting required/optional declarations are rejected.

Use `bibliomatics dependencies --entry PATH --manifest` to distinguish required and currently absent optional inputs. Recompute the manifest before rendering, and add the renderer, styles, fonts and other explicit inputs separately. Avoid declaring the same file both through a required directory and as an optional input. The dependency manifest does not discover every renderer input.

## PDF preflight

Use [bibliomatics pdf-verify](pdf-verification.md) on rendered PDFs before visual comparison. Its checks concern actual page count, extractable text and geometry, declared named destinations and optional font policies. Neither this preflight nor pixel comparison proves all hyperlinks resolve or that figures and listings are unclipped.

## Edition consistency and repeat-build verification

```bash
bibliomatics pdf-compare --mode edition --reference build/light.pdf \
  --candidate build/dark.pdf --report build/edition-comparison.json

bibliomatics pdf-compare --mode bytes --reference build/first.pdf \
  --candidate build/second.pdf --report build/reproducibility.json
```

Both modes require Poppler (pdfinfo and pdftotext) and two distinct trusted PDF files; the same file or hard-linked alias is rejected. Both record file SHA-256, crop-box dimensions, per-page word counts and normalized extracted-text digests, and named-destination page maps. Input fingerprints are checked again after extraction.

Edition mode is intended for matching-pagination themes, not abridged or repaginated editions. It requires nonempty extracted text somewhere in each PDF, identical page counts, dimensions, per-page normalized extracted word order and named-destination mappings. Whitespace is normalized, not spelling, case or punctuation. Image-only changes, font/appearance differences, link annotation changes and wholly unextractable content are not detected by this comparison; retain separate preflight and visual gates.

Bytes mode requires identical file digests, not merely equal extracted text or pixel appearance. PDF metadata, object ordering and compression differences can therefore cause a valid repeat build to fail this strict check. No normalization or rewriting is performed. For a reproducibility test, independently render the same inputs and pinned toolchain twice with the cache disabled, ideally in fresh output directories, then compare the results. The checker cannot establish that two files were independently rendered; copied outputs are not reproducibility evidence.

The quality dashboard reads edition-comparison.json (edition mode) and reproducibility.json (bytes mode). Neither is a visual baseline or a release approval. The reports contain digests rather than extracted prose, but destination names may disclose manuscript details.


## Trusted batch plans (candidate)

Use one existing render-cache invocation to prepare shared files once and render
multiple outputs. The plan is trusted operator configuration, never manuscript
content. Each stage produces one nonempty regular file at its output placeholder;
dependencies automatically contribute their exact output files to the consumer's
fingerprint. An output may be an executable, parsed document, logical index,
diagram bundle or PDF. Use ordinary build tools to supply commands and identity.

Example plan, with synthetic commands (replace the executable and arguments with
your own):

    {
      "schema_version": 1,
      "stages": [
        {"id":"prepare","inputs":["book.adoc"],"output":"build/prepared",
         "command":["cp","book.adoc","{output}"],"identity":"cp=v1"},
        {"id":"light","depends_on":["prepare"],"output":"build/light",
         "command":["cp","build/prepared","{output}"],"identity":"theme=light;cp=v1"},
        {"id":"dark","depends_on":["prepare"],"output":"build/dark",
         "command":["cp","build/prepared","{output}"],"identity":"theme=dark;cp=v1"}
      ]
    }

Save as a root-relative JSON file, then run:

    bibliomatics render-cache --root . --plan build-plan.json --workers 2

The JSON report on stdout lists stages in plan order with elapsed milliseconds
and rendered, cache-hit, failed, blocked or cancelled status. Command output goes
to stderr and may interleave. Workers form a continuous pool: a stage starts as
soon as a worker is free and all of its dependencies have rendered or hit the
cache, in plan order among ready stages, so one slow stage does not hold back
other ready work. A failed stage blocks dependents but not independent
stages. Repeating the invocation rechecks fingerprints and output digests and
reuses valid artifacts. Force mode reruns all stages. The default worker count
is one; the range is 1–16. Use one writer invocation per workspace, keep the plan
and source snapshot immutable, and isolate all command scratch files. The plan
rejects duplicate IDs, forward dependencies, overlapping outputs/cache sidecars
and undeclared generated-input overlaps before running any command. Broad input
directories containing generated outputs must be split into explicit inputs.
On Linux/macOS, advisory locks exclude other cache writers during a batch; standalone invocations use shared workspace ownership and exclusive output locks. The reserved .bibliomatics-render-locks directory contains persistent lock files; do not remove it while any writer may be active. Other platforms use an exclusive directory marker and require manual recovery after a hard interruption. Optional timeout_seconds (0–86400, zero means no stage deadline) bounds a stage. Cancellation kills the renderer process group on Linux/macOS and bounds inherited pipe waits; detached descendants and hard manager termination require separate supervision. Automatic discovery of renderer dependencies and host-wide resource admission remain outside this contract.

This is an artifact preparation/rendering mechanism, not an evidence or release
gate. Run all existing PDF checks, theme comparisons, index checks and independent
review on the actual artifacts. A cache hit is not verification. Do not share
page-bound index outputs between repaginated editions. A real consumer benchmark
and full release integration are still required.
