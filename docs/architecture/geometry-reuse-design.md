# Geometry reuse: one layout, many appearances (design)

**Status:** implemented as `bibliomatics appearances check|render|verify`
(preview; see [rendering](../guides/rendering.md)). Not accepted for release;
the in-memory CLI hook needs a licensing review. The
research prototype (PL4 in the [research roadmap](parallel-pagination-roadmap.md))
used `examples/pagination/appearance.py` and `geometry.py` with a research
hook and loader that have since been removed; the shipped hook path is
`internal/appearance/assets`.

## Goal

A consumer's Makefile renders N appearances of one edition (for example five
reading themes that share page geometry) from one layout, through one supported
`bibliomatics` command, and gets the same PDFs it would get from N separate
renders, with verification evidence. Themes that cannot share the layout are
rendered separately by the same command, never derived.

## Evidence the design rests on

Every figure below is a hosted run on the synthetic fixture, CLI 11.6.1
(Core 2.47.2), Chrome for Testing 152.0.7977.75. Each derived PDF was compared
with an independent render of its own theme on the same runner and port. All
comparisons pass: edition comparison (exit 0), the logical anchor comparison,
a full-page color raster of every page (0 differing pages), and object-by-object
QDF comparison with only timestamps, the trailer identifier and structure node
identifiers masked (0 differing lines). File size, tagging, outline and named
destinations are equal.

| Run | Pages | Appearances | Separate | One layout | Saving |
| --- | ---: | --- | ---: | ---: | ---: |
| 50211466889 | 509 | 2, median of 3 | 24.8 s | 16.9 s | 32% |
| 50225279179 | 509 | 5, median of 3, 1 lane | 97.8 s | 36.0 s | 63% |
| 50225279179 | 509 | 5, median of 3, 2 lanes | 97.8 s | 33.0 s | 66% |

At 509 pages one print costs about 2 s, of which about 1 s is fixed whatever
the page range. A Chrome trace attributes print time mostly to whole-document
paint, print layout and style recalculation on the renderer main thread
(run 50223003206). Tagging adds about 27 to 34% to a print and makes the raw
PDF several times larger.

## Command surface

One new subcommand with two verbs:

```sh
bibliomatics appearances check --config appearances.json --report build/appearances-contract.json
bibliomatics appearances render --config appearances.json --manifest build/appearances.json
```

* `check` runs the static contract only (no browser). Exit 0 when every
  declared appearance may be derived, 1 when at least one must be rendered
  separately (the report names it and the reason), 2 on a usage or input error.
* `render` lays out the primary appearance once, prints every derivable
  appearance, renders refused appearances separately (unless
  `--no-fallback`), runs the production gates and writes a manifest that
  names every output PDF with its SHA-256, the appearance it shows, whether it
  was derived or rendered separately, and the gate results. A missing or
  failed gate is reported as such, never as a pass.

The configuration is trusted operator input, like a render-cache plan:

```json
{
  "schema_version": 1,
  "renderer": {"dir": "node_modules", "cli": "11.6.1", "browser": "/path/to/chrome"},
  "port": 14571,
  "primary": "light",
  "appearances": [
    {"name": "light", "entry": "build/light/book.html", "output": "build/book-light.pdf"},
    {"name": "dark", "entry": "build/dark/book.html", "output": "build/book-dark.pdf"}
  ],
  "lanes": 1,
  "mode": "release",
  "verify": {"manifest": "build/pdf-manifest.json", "sample_separate": "rotate"}
}
```

Each appearance names the converted HTML that a separate render of that
theme would consume, in its own directory with its own stylesheet and images.
That keeps the declaration identical to what the consumer already builds for
separate renders, and lets the contract compare exactly those inputs.

Alternative considered: a render-cache plan mode with one stage per
appearance. Rejected for the first version because the appearances share one
browser and one laid-out document, which a plan of independent single-output
stages cannot express without a stage that outputs a live layout.

## Shipping the hook and loader

The JavaScript hook and loader are embedded in the Go binary, as the Ruby
assets are (`internal/asciidoc/assets.go`), and written to a fresh scratch
directory with mode 0600 for each render. Their SHA-256 values are part of the
render identity and the manifest. Node and the Vivliostyle CLI come from the
consumer's pinned renderer installation; `bibliomatics` never installs or
modifies them.

The loader rewrites exactly three call sites of one CLI build chunk in memory
(the print call, the post-processing call and the start of the layout wait).
Supported renderers are a table compiled into the binary:

| CLI | Core | Build chunk | Chunk SHA-256 |
| --- | --- | --- | --- |
| 11.6.1 | 2.47.2 | `build-DWlNHY1h.js` | `a4f86995...34bb` |

The command reads the CLI version from the installation's `package.json`,
requires a table entry, and the loader refuses a different digest or any
rewrite anchor that does not occur exactly once. An unknown renderer is a
refusal: every appearance is rendered separately and the manifest says why.
Adding a renderer version means re-deriving the anchors, re-running the PL4
equivalence suite on that version, and adding one table row.

The Vivliostyle CLI is AGPL-3.0. The hook changes its behavior in memory in
the consumer's own process; nothing modified is distributed. Confirm the
licensing position before release.

## Static appearance contract

Implemented in Go with the standard library only (CSS tokenizing, `image`
decoders for PNG and JPEG configuration, SVG root attributes). Any construct the
contract does not understand is a refusal, never an assumption.

Two appearances share geometry when:

* their stylesheets are equal after root custom properties are substituted and
  every paint declaration is removed. Paint is a color-valued paint longhand, a
  color-valued root custom property, or the color token of a `background`,
  `border*`, `outline`, `column-rule` or `text-decoration` shorthand, whose
  other tokens remain layout;
* their converted HTML is equal except for image `src` values, which must map
  consistently, stay inside the publication, and point to images of equal
  intrinsic size (SVG width, height and viewBox; PNG pixel size and density;
  JPEG pixel size, refused with EXIF data);
* their print index targets (or other declared generated data) are equal.

The derived transform maps primary colors to derived colors by value, so a
primary color must map to exactly one derived color and must not also be used
by paint that stays the same. Page-context paint is limited to `@page`
background and color, which the renderer writes on the bleed box, the page box
and the margin boxes; without an `@page` color the page inherits the root
color. Scoped custom properties, `@page` selectors such as `:blank`,
margin-box paint, background images, gradients, filters, opacity and inline
SVG paint driven by CSS are refused until each has its own equivalence
evidence.

Theme images need no separate declaration: the HTML difference defines them,
and every pair is size-checked. A consumer may add an allowlist of path
patterns to reject unintended differences early.

## Production verification gates

Always, and fail closed:

1. Static contract per appearance.
2. In the browser, per derived print: geometry fingerprint (every element box,
   text run box and image natural size, relative to its page, under print
   media) equal to the primary's; no primary-only color left in the printed
   page; every theme image loaded. Per lane: the lane's own layout has the
   primary's fingerprint, and the undo log restores it.
3. Native `pdf-verify` preflight of every output against the consumer's
   manifest.
4. `pdf-compare --mode edition` of every derived output against the primary
   output. Appearances that share geometry must agree on page count, page
   size, extracted text and named destinations; this is cheap and catches a
   wrong page or text.

Periodically (for example on release builds, or one rotating appearance per
CI run, `sample_separate`): render that appearance separately on the same
runner and port, and require edition comparison, the logical comparison, a
full-page raster and the masked object comparison to pass against its
derived output. This is the only gate that checks paint completeness for
slots only the derived theme sets; the in-browser gates prove geometry.

The deliberate geometry-change probe stays a research and self-test option
(about 1 s per render at 509 pages).

## Cache identity and #49 integration

`appearances render` is a multi-output producer; the render cache is
single-output. The first version runs under `render-cache` with the manifest
as the single output:

* inputs: every appearance's HTML, stylesheets and images, the configuration,
  and any other declared renderer input;
* identity: renderer table entry, chunk digest, embedded hook and loader
  digests, browser and font identity, port, lanes and mode;
* output: the manifest. On a cache hit the command (or a following
  `bibliomatics appearances verify --manifest`) re-checks every listed PDF
  digest, so a missing or altered PDF forces a render.

For incremental layout units (PL3), each unit render prints every appearance.
That needs either a multi-output cache entry or derived unit PDFs stored next
to the cache, bound to the primary unit PDF's digest and the appearance set's
digest, with a primary hit and no matching derived entry treated as a miss.
The appearance set digest must be part of the unit identity, so a changed
palette never reuses stale derived PDFs. This is research: at 109 pages, cold
units with PL4 match their controls (run 50227437785) but are slower than a
monolithic render, so the case for units rests on the marginal cost of an
edit, which is still being measured.

## Failure modes and fallback

| Failure | Behavior |
| --- | --- |
| Unknown CLI version or chunk digest | Refuse derivation; render every appearance separately; manifest records the reason |
| Contract refusal for one appearance | That appearance is rendered separately; the others are derived |
| In-browser refusal (geometry, residue, image) | Same as a contract refusal, decided per appearance |
| Lane layout differs from the primary | The lane is closed and its appearances print in the primary tab |
| Restore check fails, hook or loader error | The whole render fails; with fallback enabled every appearance is rendered separately |
| Post-render gate fails | Nonzero exit; outputs stay but the manifest marks them failed |

A refusal is never silent and never produces a derived PDF. `--no-fallback`
turns every refusal into a failed build, for consumers who want to know.

## Lanes

`--lanes N` opens N-1 further tabs at the same viewer URL when layout starts.
Each lays the publication out again in parallel, and prints only if its
fingerprint equals the primary's. Lanes trade CPU and memory for wall time:
at 509 pages two lanes saved 8% (run 50225279179). A serialized clone of the
laid-out document is not exact, because inline lengths lose precision when
serialized (1/64 px shifts), so lanes always lay out. Default 1; recommend 2
only with at least four cores and enough memory for two layouts.

## Draft untagged mode

`--mode draft-untagged` prints without a structure tree. It is about a third
cheaper per print and produces much smaller files. Outputs carry a draft
marker in the manifest and a `-draft` file name suffix. The release profile
refuses it, and verification skips structure comparisons. It must never be
used for distributed output.

## Research only

* Print profiles, traces, cloned tabs and the paint inventory.
* The geometry-change probe outside an explicit self-test.
* Units with PL4 and any cache layout beyond the manifest output.
* Contract extensions listed as refused above.
* Any renderer version not in the table.

## Open questions

* Full-scale lane benefit (2,021 pages, five appearances) and units marginal
  cost after an edit.
* Whether the post-processing should move into the command (it currently runs
  in the CLI process through the hook) to support CLI versions where the
  post-processing call site changes.
* Licensing confirmation for the in-memory CLI rewrite.
