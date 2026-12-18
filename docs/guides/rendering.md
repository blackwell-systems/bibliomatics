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

## Several appearances from one layout (preview)

`bibliomatics appearances` renders N appearances of one edition, for example
reading themes that differ only in color, from one layout. It lays the
primary appearance out once in the renderer's viewer, prints it, then changes
only the paint of the laid-out pages for each other appearance and prints
again. Each derived PDF is meant to be the same PDF a separate render of that
appearance would produce. An appearance that cannot share the layout is
rendered separately by the same command, never derived. The design and its
evidence are in [geometry reuse](../architecture/geometry-reuse-design.md).

Requirements: Node, a pinned Vivliostyle CLI installation of a supported
version (currently CLI 11.6.1 with Core 2.47.2 only), a trusted Chromium
browser, and Poppler for the edition comparison gate. `bibliomatics` never
installs or changes the renderer.

Configuration (trusted operator input; relative paths are resolved against
the file's directory):

```json
{
  "schema_version": 1,
  "renderer": {"dir": "node_modules", "browser": "/path/to/chrome", "node": "node"},
  "port": 14571,
  "primary": "light",
  "appearances": [
    {"name": "light", "entry": "build/light/book.html", "output": "build/book-light.pdf"},
    {"name": "dark", "entry": "build/dark/book.html", "output": "build/book-dark.pdf"}
  ],
  "lanes": 1,
  "mode": "release",
  "cli_args": ["--size", "A5"],
  "verify": {"preflight_manifest": "build/pdf-checks.json"}
}
```

Each entry is the converted HTML a separate render of that appearance would
consume, in its own directory with its own stylesheets and images. Every
render, derived or separate, runs `node <cli.js> build <entry file name>
--port PORT --executable-browser BROWSER --timeout SECONDS [cli_args] -o
OUTPUT` in the entry's directory, so compare outputs only with separate
renders made the same way on the same port (the renderer encodes the port in
named destinations).

The static contract (`appearances check`, no browser) accepts an appearance
only when:

* the linked stylesheets are equal after root custom properties are
  substituted and paint is removed. Paint is a color-valued paint property,
  a color-valued root custom property, or the color token of a `background`,
  `border`, `outline`, `column-rule` or `text-decoration` shorthand;
* the converted HTML is equal except for image `src` values, which must map
  consistently to relative paths of images with the same intrinsic size (SVG
  width, height and viewBox; PNG pixel size and density; JPEG pixel size
  without EXIF). Theme images need distinct file names; a file whose content
  differs under the same name is refused;
* every primary color maps to exactly one derived color and is not also used
  by paint that stays the same, by an inline `style` attribute or by a color
  attribute;
* page paint is limited to `@page` background and color.

Anything else is a refusal with a reason: other `@page` selectors,
margin-box paint, scoped custom properties, `@import`, background images,
`srcset`, remote resources and unknown constructs.

`appearances render` then:

1. resolves the renderer against a compiled table of supported CLI versions
   and the digest of the build chunk the embedded loader rewrites in memory.
   An unknown version or digest renders every appearance separately;
2. writes the embedded hook and loader to a new private scratch directory
   and runs the primary render once with the hook preloaded. Before each
   derived print the hook requires the laid-out geometry fingerprint to equal
   the primary's, no primary-only color to remain and every theme image to
   load; afterwards it restores the primary appearance and checks it;
3. renders every refused appearance separately (or fails with
   `--no-fallback`);
4. runs the gates: `pdf-verify` on every output when a preflight manifest is
   configured, and `pdf-compare --mode edition` of every derived output
   against the primary output;
5. publishes the outputs and writes the manifest: each output's SHA-256,
   whether it was the primary, derived or rendered separately, any refusal
   reason and every gate result. A gate not run is reported as `not-run`,
   never as passed.

The in-browser and edition gates prove shared geometry and text, not that
every color is right. Periodically (for example on release builds) render
one appearance separately and compare it with its derived output in full
(edition, a raster of every page and an object comparison); the
[acceptance workflow](../../.github/workflows/appearances-acceptance.yml)
does this on a synthetic fixture.

`lanes` (1 to 4, default 1) lays the publication out again in further tabs,
in parallel, and shares the derived prints among tabs whose layout has the
primary's exact fingerprint. It trades CPU and memory for wall time.

`mode: draft-untagged` prints without a structure tree, which is faster and
smaller. Outputs must end in `-draft.pdf`, the manifest marks them as drafts
and `--release` refuses the mode. Never distribute draft output.

Limits: the in-memory rewrite of the Vivliostyle CLI (AGPL-3.0) must be
reviewed for licensing before any release that includes this command. Only
the monolithic path is supported; incremental units and cache integration
beyond running the command under `render-cache` are research.
