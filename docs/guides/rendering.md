# Render cache and visual comparisons

The toolkit provides independent commands rather than mandating a renderer.

Render cache example:

    bibliomatics render-cache --root . --input book/chapter.adoc --input book/style --output build/chapter.pdf --identity 'renderer=v1;fonts=v1;os=linux' -- renderer book/chapter.adoc -o '{output}'

The command must create a single nonempty file at the placeholder path. The cache fingerprints all declared input file contents, argv and the supplied toolchain identity. A corrupt artifact or changed input triggers a rebuild. Failed rendering preserves an existing artifact. Inputs must not include the output directory. Use --force for full release verification. Consumers must declare all inputs, including fonts, lockfiles, cross-reference context, renderer settings, generated figures and other relevant dependencies. The cache does not infer external dependencies or establish renderer determinism. On Linux/macOS it uses advisory workspace and output locks; other platforms use conservative exclusive workspace ownership.

Visual comparison example (requires Poppler pdftoppm):

    bibliomatics visual --reference approved.pdf --candidate candidate.pdf --dpi 96 --report build/visual.json

Comparison checks page count, dimensions and per-page RGB pixel change fraction, rasterized at the same DPI. A pixel is changed if any channel differs by more than --channel-threshold. Each page must satisfy --allowed-changed-fraction (0–1); defaults are exact comparison. By default (`--method ranges`) pages are rasterized 32 at a time as uncompressed PPM and compared byte by byte, so scratch space stays bounded; `--method legacy` rasterizes each whole PDF to PNG first. Both give the same report. The ranges method compares up to `--workers` ranges at once (default 2); a second or later range starts only when host memory pressure is at or below `--memory-admit-at` (`normal`, the default, or `warning`), never at critical pressure, and without a pressure signal ranges run one at a time. The report is the same for any number of workers. During development,
`--pages LIST` (such as `5-12,40`, or the JSON file `units pages` writes)
compares only those pages: each checked page's entry equals its entry in a
full report, and the report says `"scope": "targeted"`, lists
`checked_pages` and counts `unchecked_pages`. A targeted report is never
evidence for a release or an approval: the quality summary fails a visual
baseline given one, and any other consumer must require `"scope": "full"`
(a report without a scope, written before scopes existed, is full). Keep approved baselines under review, not automatically regenerated on CI failure. Use a consistent renderer, font and Poppler environment; do not interpret a match as proof of layout quality or accessibility. A visual change can be intentional; inspect it and explicitly approve a replacement baseline. Missing baselines must not be called a successful regression comparison.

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

Edition mode is intended for matching-pagination themes, not abridged or repaginated editions. It requires nonempty extracted text somewhere in each PDF, identical page counts, dimensions, per-page normalized extracted word order and named-destination mappings. It also requires qpdf and compares the outline (bookmarks: every entry's title, nesting, order and target page and view, rule `outline`) and the catalog entries that shape reading (presence of `/Outlines`, `/PageLabels`, named destinations in the name tree or `/Dests`, and the values of `/ViewerPreferences` and `/Lang`, rule `catalog`); a candidate that lost its bookmarks fails. Whitespace is normalized, not spelling, case or punctuation. Image-only changes, font/appearance differences, link annotation changes and wholly unextractable content are not detected by this comparison; retain separate preflight and visual gates.

Bytes mode requires identical file digests, not merely equal extracted text or pixel appearance. PDF metadata, object ordering and compression differences can therefore cause a valid repeat build to fail this strict check. No normalization or rewriting is performed. For a reproducibility test, independently render the same inputs and pinned toolchain twice with the cache disabled, ideally in fresh output directories, then compare the results. The checker cannot establish that two files were independently rendered; copied outputs are not reproducibility evidence.

The quality dashboard reads edition-comparison.json (edition mode) and reproducibility.json (bytes mode). Neither is a visual baseline or a release approval. The reports contain digests rather than extracted prose, but destination names may disclose manuscript details.


### Verification receipts

`visual`, `pdf-compare` and `pdf-verify` accept `--receipts DIR`. A check's
result is stored there under a key made from the check, every parameter
after defaults (a visual comparison's resolution, thresholds and method; a
comparison's mode; a preflight's whole manifest), the SHA-256 of each input
PDF, the SHA-256 of the running `bibliomatics` executable and the versions
of the Poppler and qpdf programs the check runs. A later run with the same
key reuses the result and prints `reused receipt <key>` on standard error;
its report and exit status are exactly those of the stored run. Any changed
input, parameter, rebuild or program version is a new key, so a result is
never reused across them. Each receipt carries its key and the SHA-256 of
its result, both verified on every read; a receipt that fails is reported
and the check runs again. `--fresh` runs the check even when a receipt
exists, for proofs that must be fresh.

`visual` and `pdf-compare --mode edition` also accept `--reference-cache
DIR`, for comparisons against a reference that rarely changes (an approved
proof). `visual` keeps each reference page's size and raster SHA-256 at the
comparison's resolution: a candidate page with the same size and digest is
identical, with no changed pixels at any threshold, so only ranges with a
differing or unknown page rasterize the reference. `pdf-compare` keeps the
reference's edition snapshot (text, destinations, outline and catalog).
Entries are keyed by the reference's SHA-256, the resolution or snapshot
format, the rasterizer or extractor versions and the running executable,
and verified on every read; a failure is reported and the reference is read
again. Reports are the same with and without the cache.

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
and rendered, cache-hit, failed, aborted, blocked or cancelled status. Command
output goes to stderr and may interleave. Workers form a continuous pool: a
stage starts as soon as a worker is free and its dependencies, class limit and
memory admission allow it, in plan order among ready stages, so one slow stage
does not hold back other ready work. Repeating the invocation rechecks
fingerprints and output digests and reuses valid artifacts. Force mode reruns
all stages. The default worker count is one; the range is 1–16. Use one writer
invocation per workspace, keep the plan and source snapshot immutable, and
isolate all command scratch files. Broad input directories containing
generated outputs must be split into explicit inputs.

Everything below is validated before any command runs; a refused plan runs
nothing.

**Dependencies.** `depends_on` may name any stage, earlier or later in the
plan. Unknown, repeated and self dependencies and cycles are refused (the
error names the cycle). A dependency's exact output is part of the dependent's
fingerprint. A failed, aborted or blocked stage blocks its dependents,
transitively; each blocked stage names the dependency that did not complete.
Independent stages still run.

**Resource classes.** A stage may name a `class` declared under `classes`
with a `limit` (1–16) of stages of that class running at once; repeated
`--class-limit NAME=N` overrides a declared limit. `--workers` remains the
total limit. For example, a consumer can run one heavy render at a time while
light audits of earlier outputs run alongside:

    {
      "schema_version": 1,
      "classes": {"heavy": {"limit": 1, "memory_sensitive": true}, "light": {"limit": 2}},
      "memory": {"admission_timeout_seconds": 1800, "abort_after_seconds": 120},
      "ports": {"first": 14600, "last": 14699},
      "stages": [
        {"id":"pdf-light","class":"heavy","inputs":["build/book.html"],"output":"build/light.pdf",
         "command":["render-tool","--port","{port}","-o","{output}"],"identity":"renderer=v1"},
        {"id":"audit-light","class":"light","depends_on":["pdf-light"],"output":"build/light-audit.json",
         "command":["audit-tool","build/light.pdf","{output}"],"identity":"audit=v1"}
      ]
    }

An undeclared class, a declared class no stage uses and a limit outside 1–16
are refused. Classes and limits are scheduling only: they are not part of any
cache key.

**Memory-aware admission.** A stage of a class marked `memory_sensitive`
starts only when host memory pressure is at most `admit_at`: `normal` (the
default) or `warning`, which also starts stages at warning pressure but
still waits at critical. macOS commonly reports warning pressure under
ordinary desktop load, with swap to spare, so a default build on a busy Mac
may wait for the whole admission timeout; `admit_at: "warning"` (or
`render.memory_admit_at` for `units render`) admits it there. A wait is
never silent: the batch logs the number of waiting stages, the pressure,
the elapsed time and when it gives up when the wait starts and every 30
seconds, and one line when each stage is admitted or gives up. On macOS the level is
`kern.memorystatus_vm_pressure_level`; on Linux it is pressure stall
information (`/proc/pressure/memory`: critical when the full 10-second
average reaches 10%, warning when the partial average does), or without it
`MemAvailable` as a share of `MemTotal` (critical below 5%, warning below
15%). Pressure is sampled every `poll_ms` (default 1000). A stage waits at
most `admission_timeout_seconds` (default 1800) and then fails; its wait is
recorded as `admission_wait_ms`. An unavailable signal is never taken as
normal: the stage fails with the reason. With `abort_after_seconds`, pressure
at or above `abort_level` (`warning` or `critical`, default `critical`) that
lasts that long aborts every running memory-sensitive stage (status
`aborted`, nothing published, no automatic retry). On a constrained host,
sustained warning pressure may already warrant `abort_level: "warning"`. The
stage timeout, when set, starts when the stage starts, not during its
admission wait.

**Process ownership.** Every command leads its own process group, recorded
as `process_group`. Cancellation, a timeout and an abort send SIGTERM to the
group, so a renderer can close the browser it launched, and SIGKILL after a
ten-second grace. When a command exits, any group member still running is
stopped (`group_stopped`). A process that calls setsid leaves the group, and
browser launchers commonly detach the browser this way. While a stage runs,
its descendant tree is therefore sampled about once a second (`ps -axo
pid=,ppid=,lstart=`) and every descendant is recorded with its start time
(`descendants_recorded`), so a browser that later leaves the group or is
reparented is still known. When the stage ends, including on cancellation
or abort, recorded descendants still alive with the same PID and start time
(so a reused PID is never signalled) get SIGTERM, the grace period and then
SIGKILL (`descendants_stopped`); any still alive afterwards are listed in
`survivors`. A descendant that both starts and leaves the tree within one
sampling interval can escape the record. On Linux the batch is also a child
subreaper: a detached process is reparented to it when its launcher exits
and is stopped after the stage ends (`orphans_stopped`); orphans are stopped
whichever stage started them, so a stage must not leave processes for later
stages. A per-stage browser user-data directory (for example under the
stage's scratch directory) additionally lets an outside supervisor attribute
a browser. `process_ownership` in the report names what this host can reach:
`group+subreaper` (Linux), `group` (macOS, with descendant records) or
`command`.

**Stable ports.** A `{port}` placeholder in a command takes a port from the
inclusive `ports` range, chosen from the output path's FNV-1a hash with
upward probing in sorted output order, so an output keeps its port across
runs, worker counts and stage order as long as the set of outputs using ports
is unchanged. Renderer destination names that embed the port therefore stay
comparable. The resolved port is part of the stage's command and fingerprint
and is reported as `port`. The range must lie within 1024–65535 and hold every
stage that uses a port; the batch does not check that the ports are free.

On Linux/macOS, advisory locks exclude other cache writers during a batch;
standalone invocations use shared workspace ownership and exclusive output
locks. A batch locks the workspace root directory itself and creates no file
there. A standalone render keeps a persistent `<output>.cache.lock` file
beside the output's `.cache.json` metadata, so rendering adds nothing at the
workspace root and a clean-worktree check sees only the output directory;
do not remove a lock file while any writer may be active. Builds before this
change kept those lock files in a `.bibliomatics-render-locks` directory at
the root. That name stays reserved, nothing creates it any more, and if it
exists a render also takes the output's lock in it, so writers from older
and newer builds still exclude each other; delete it once no older writer
can run. Other platforms use `.bibliomatics-render-locks` as an exclusive
workspace marker that is removed when the writer ends, require manual
recovery after a hard interruption, have no process groups and report
`process_ownership` as `command`. Optional `timeout_seconds` (0–86400, zero means no stage deadline)
bounds a stage. Automatic discovery of renderer dependencies remains outside
this contract.

This is an artifact preparation/rendering mechanism, not an evidence or release
gate. Run all existing PDF checks, theme comparisons, index checks and independent
review on the actual artifacts. A cache hit is not verification. Do not share
page-bound index outputs between repaginated editions. A real consumer benchmark
and full release integration are still required.

## Incremental layout units (contract preview)

[Incremental layout units](../architecture/incremental-units-design.md)
rebuild one edition from separately rendered parts, so an edit renders only
the parts it changes. The static contract runs without a browser:

    bibliomatics units check --config units.json --report build/units-contract.json

with a trusted configuration (relative paths resolve against its directory):

    {
      "schema_version": 1,
      "entry": "build/book.html",
      "split": {"by": "part", "isolate_index": true},
      "running_strings": [
        {"name": "chapter", "setters": [".sect1 > h2", "#content > h1.sect0"]},
        {"name": "part", "from": "h1"}
      ],
      "page_references": [".pageref a::after"],
      "local_counters": ["station"],
      "book_counters": ["chapter"]
    }

`check` reads the converted edition and every stylesheet it links, without a
browser, and refuses anything it cannot verify:

- **Boundaries.** Units start at every part heading (`h1.sect0`), after
  front matter; with `isolate_index` the print index is the last unit. Each
  boundary element's cascaded `break-before` must be `right` (or `recto`);
  the print index may instead start after `page`, on either side: the unit
  before it then ends on a page break, and `units render` renders the index
  for its actual start side (a verso start behind a lead page that assembly
  drops), so a change of side renders the index again (`start parity`). The
  cascade is evaluated on the converted edition's element tree for type,
  universal, ID, class and attribute selectors (`[a]`, `=`, `~=`, `|=`, `^=`,
  `$=`, `*=`, with an optional `i` flag), `:root`, `:first-child`,
  `:last-child`, `:only-child`, `:nth-child(An+B)`, `:not()`, `:is()`,
  `:where()` and `:has()` (with a relative selector list), joined by
  descendant, child, next-sibling or subsequent-sibling combinators, with
  specificity, `!important`, order and `@media print`, `all` or `screen`;
  any other selector or at-rule that sets `break-before` is refused.
- **Page references.** Generated content that prints a link target's page
  must be exactly `target-counter(attr(href url), page)` on the contents
  (`#toc a::after`), the print index (`.tbk-index-page::after`) or a declared
  `page_references` selector, which must be a selector the units cascade
  evaluates, ending in `::after`. `target-counters`, `target-text` and
  `counter(page)` outside a margin box are refused.
- **Folios.** One margin box of the base `@page` rule prints exactly
  `counter(page)`. A page selector may only suppress it (`content: none`),
  for example on `:blank` pages or on named pages such as a cover or a part
  opener; those pages still advance the page counter. `units render` lets the
  renderer evaluate that cascade in every unit, records which pages carry the
  folio box and stamps folios on exactly those pages. Any other folio value
  on a page selector, `:nth()` selectors that suppress it and any
  `counter-reset`, `counter-increment` or `counter-set` of the page counter
  are refused, so page-label resets are not supported. A bare `@page :first`
  rule may only suppress margin boxes (`content: none`, for example no
  running head on the edition's first page); every unit but the first
  restores those boxes on its own first page to the value of the last
  `@page :right` (else `@page`) rule, as on that page in the whole edition.
- **Cross-unit state.** Every named string (`string-set`, `string()`) must be
  declared in `running_strings` and set only by its declared setters (`from`,
  an element type, and `setters`, selectors), with literals and
  `content(text)` only. Margin boxes may print no counter but the folio.
  Body counters must be declared in `local_counters`, asserting that each is
  reset inside every unit, or in `book_counters`: counters that run across
  the edition, reset only on `html`, `:root` or `body` and never printed with
  `counters()`. Running elements are refused. Every `string-set` rule (when
  strings are declared) and every `counter-reset`, `counter-increment` and
  `counter-set` rule (when book counters are) must use an evaluable selector,
  including rules whose value is `none` or names only other counters: such a
  rule wins the cascade on the elements it matches and switches the declared
  string or book counter off there (for example a preface excluded from the
  chapter count). A rule that matches no element changes nothing. This is
  required because `units render`
  computes their values at every unit boundary from the converted edition
  (the cascade over elements and their `::before` and `::after`, skipping
  `display: none` subtrees). It starts each unit from those values: the
  strings as a literal `string-set` on the unit's first element (unless that
  element, or its first heading, sets them itself) and the book counters as a
  `counter-reset` on its body.
- **Anchors.** Index occurrence anchors must be section-local (convert with
  `:tbk-index-anchors: section`, see [print index](print-index.md)); every
  fragment link must reach an element with that ID that is not a void element;
  IDs must be unique. With a `render` section, every link target's PDF
  destination name (`viv-id-` and the escaped document URL on `render.port`
  and the anchor) must fit the 127-byte PDF name limit; the refusal names the
  prefix length and the room left for an anchor.
- **Styles.** Style elements are refused (convert with linked stylesheets);
  inline style attributes that set generated content, counters, strings,
  named pages or left/right breaks are refused.
- **Document end.** The edition must be standalone HTML with every element
  inside `<body>`: content after `</body>` or `</html>` (only whitespace and
  comments may follow) is refused, because units split the edition inside
  its body.

It exits 0 when the edition can be built from units, 1 when it cannot (the
report lists every refusal and the planned units) and 2 on a usage or input
error.

**Research preview: `units render` and `units verify`.** With a `render`
section (`viewer_lib`, `browser`, `output`, `cache`, `port`, optional
`workers`, `browsers`, `max_iterations`, `fallback` `monolithic` or `none`,
`memory_sensitive`, `memory_admit_at`, `timeout_seconds`, `assembly_workers`, `check_scope`), `render` builds the edition on the
renderer driver: units are rendered without folios through the render cache
(one server and `browsers` browsers, default 1, launched only when a unit
must render, with up to `workers` concurrent tabs as a `tabs` class under
the #49 scheduler, each in the browser with the fewest running; the manifest
records peak tabs and the browsers' sampled memory),
page-printing units are reconciled to a fixed point (bounded, refused on a
cycle, with a recorded fallback), the units are assembled with one merged
structure tree, a folio sheet (rendered in cached 128-page chunks that start
their own page counters, alongside the first reconciliation round, or whole
when the edition has `:first` or `:nth()` page rules) is overlaid as
artifacts, every folio
and the structure are checked, and a manifest is written. `verify` re-checks
the manifest without rendering. Each unit renders as a single document (the
CLI's `--single-doc`), so a front unit whose contents link to other units
does not load them. A passing build records in the cache directory
(`units-state.json`) what each unit was rendered from; the next build lists,
for every unit it renders again, the reasons against that record (`no
previous build`, `new unit`, `toolchain`, `shared inputs`, `content` or
`page numbers`) and reports any rendered unit nothing explains as
`unexplained`. The record is advisory: the render cache alone decides what
renders. Page numbers that the contents, the print index or a declared
page reference print are materialized in the renderer's own shape (the
`::after` text and a span for the number) so that the tag tree matches a
monolithic render; a unit whose stylesheets would match that markup
differently (for example `a > :last-child`) is refused at render time.
Every declared form is evaluated on the converted edition (the links its
selector matches are marked before the edition is split), and every unit
that prints such a number, in any part, takes part in reconciliation with
the global page of its target. When the edition's style sheets select on
`href` values (for example `li:has(> a[href="#x"])` in the contents),
every `href` is also kept as `data-tbk-href` and unit renders are served
those style sheets with the selectors on `data-tbk-href`, so rules match as
in the edition although cross-unit links are rewritten (`href_selectors`
in the manifest gates). The rewrite walks the style sheets as CSS tokens
and changes only attribute selectors on `href` in selector preludes (any
operator and flag, nested in `:is()`, `:where()`, `:not()` or `:has()`,
inside `@media`, `@supports` and similar blocks); declarations such as
`attr(href)` keep the rewritten `href`. `units check` refuses a style sheet
whose `href` selectors it cannot evaluate (`href-selectors`). The document outline is built from the renderer's
own table of contents, read from one extra cached render of the front
unit's text with its links made local again in the viewer's book mode, and
points to the edition's destinations. Every output must contain the
renderer's unresolved page reference text (`??`) no more often than the
edition's own text (`placeholders`, also in `units verify`).
Every rendered document has its own cache entry named by its
digest, so an intermediate reconciliation round does not evict a unit's final
render; a passing build then removes the unit, probe and folio entries it did
not use (`cache_pruned`), so the cache holds one build. Each unit render
also records the top of every destination target on its page; assembly
writes each named destination's view top as the edition prints it (the
renderer's per-page offset depends on the page's index in the printed
document, so a unit printed alone can snap a target one CSS px higher),
after checking that the same rule reproduces the unit render's own top,
and fails closed on a destination without a measured target (see
[destination views](../architecture/incremental-units-design.md#destination-views-the-renderers-page-offset)).
**Limit:** `units render` refuses a named destination on the page whose
end reaches 2^21 CSS px into the printed document, or any later page, with
page origins measured on the paper height in px rounded up to a whole px
(an A5 edition: page index 2,637 on, about the 2,638th page), because the
renderer's destination offset is not a per-page constant there. It also
refuses a destination from 2^20 px (A5: page index 1,319 on) whose top lies
exactly on a half pixel, because the renderer rounds some up and some down.
The build
fails with the reason (no automatic monolithic fallback); render such an
edition as one document.
The manifest's assembly report records the destinations checked and
adjusted. Beside each unit
render, a facts record (`.facts.json`: page count and named-destination
pages) is keyed by the PDF's SHA-256, the qpdf version and its schema;
reconciliation reads an unchanged unit from it instead of from the PDF, and
derives it again on any mismatch (`unit_facts` in the manifest counts
both). Assembly likewise keeps each unit render's qpdf object graph beside
it (`.graph.json`, keyed by the PDF's SHA-256, the qpdf version, its schema
and the `bibliomatics` executable's SHA-256) and reads an unchanged unit
from it; the assembly report's `unit_graphs` counts reused and read
graphs, and a passing build prunes records of renders it no longer uses.
**Draft check scope.** `render.check_scope` `changed` (default `full`) is
for draft builds: against the previous passing build, the folio-position
and marked-content checks run only on the pages whose raster can differ
(the pages `units pages` targets) and the placeholder check only on the
pages of units whose print changed, while the PDF check, the whole
structure and parent trees, every page's annotations and, with
appearances, the sentinel scan still run in full. With no previous passing
build every page is checked. A check whose selection is more than 25% of
the output's pages runs on every page instead, because the scoped check
would not be faster (the scoped structure check reads the file twice); the
output's `check_scopes` entry lists it in `full_checks` with the reason.
The manifest records `check_scope` and, per
output, `check_scopes` (the pages checked); `units verify`, and so review
and release, refuse a manifest whose checks were scoped. `both` runs the
full and the scoped checks and records whether they agree (`agreed`), for
acceptance. When nothing the
output depends on changed since the last passing build (the unit render
identity and shared inputs, the configuration, the converted edition, the
output path, the `bibliomatics` executable and qpdf) and the output and every
recorded unit and folio render are unchanged, the build reuses that output
and manifest without rendering or assembling (`reused`). The shared inputs
are the linked style sheets, the local sources of the edition's start tags
and every local resource the sheets reference (`url()` in any rule,
`@font-face` sources, `image-set()` and `@import`ed sheets, recursively,
each resolved against its sheet; `data:` URIs skipped); a missing resource
counts as absent, so adding it later is a change. A source or reference
names its file without any query or fragment. One that is not followed
(another scheme, a root-relative path or one outside the book root), in a
sheet or a start tag's `src`, is recorded in the manifest's `unresolved_resources` and in every unit
render's identity. This decision is
taken first, before the unit contract check and the split, from the inputs
alone; the manifest then records `seconds.reuse_early`. When any input cannot
be read or anything differs, the full path runs and decides again. With an
`appearances` section (`derive: "roles"`, `primary`, and `appearances` of
`name`, `entry`, `output`; the primary's entry is the configuration's entry
and `render.output` is not used), the PL4 role contract runs once on the
whole editions and every unit is laid out once under the role sentinels and
printed once per appearance; each appearance is assembled from its own unit
prints with its own folio sheet, and every assembled output must pass the
same printed sentinel colour scan as the appearances command
(`sentinel_scan`, also in `units verify`). Derived appearances start
assembling as soon as the primary's assembly exists, while the primary is
checked; up to `assembly_workers` appearances (default the CPU count, at
most 4) are assembled and checked at once, and with `memory_sensitive` a
second or later concurrent one starts only at or below `memory_admit_at`
pressure (logged while it waits). The manifest records the total time
renders and assemblies waited for admission
(`memory_admission_wait_seconds`). Each output's checks (qpdf `--check`, folio positions, structure
and, with appearances, the sentinel scan) run at the same time and every
outcome is recorded; any failure fails the build and no appearance is
published (see [units with
appearances](../architecture/incremental-units-design.md#units-with-appearances-design)).
Hidden working files (`.bibliomatics-unit*`)
are written next to the entry and removed afterwards. Not accepted: use the
monolithic render for real editions until the acceptance on Actions passes.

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
  "renderer": {"dir": "node_modules", "browser": "/path/to/chrome", "node": "node", "driver": "cli"},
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
  differs under the same name is refused. Sources are compared as cleaned
  paths, so `./images/a.svg` is `images/a.svg`; one image may not be a theme
  image in one place and unchanged in another. Only real tags count: text
  that looks like an attribute, such as `data="ok"` in a code listing, is
  text;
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
   against the primary output. Gates of different appearances run
   concurrently, up to `--gate-workers N` at once (default 2; each gate is
   PDF tool processes, never a browser). The first gate always starts; a
   second or later one starts only when host memory pressure is at or below
   `--memory-admit-at` (`normal`, the default, or `warning`), never at
   critical pressure, and without a pressure signal gates run one at a time.
   A failed gate does not stop the others, and the results are recorded in
   the same order whatever the scheduling, so the manifest's gates and
   failures equal those of a run with `--gate-workers 1`. The manifest
   records the scheduling as `gate_run` (workers, threshold, the most gates
   that ran at once and the total admission wait) and the gates' wall time
   as `timings.gates`;
5. publishes the outputs once every gate has ended, and writes the
   manifest: each output's SHA-256, whether it was the primary, derived or
   rendered separately, any refusal reason and every gate result. A gate not
   run is reported as `not-run`, never as passed. A failed gate keeps the
   outputs (the manifest does not pass and `verify` refuses it); a render
   interrupted while its gates run publishes nothing (it removes the
   outputs it produced, before they replace any earlier ones) and records
   each gate that could not start as failed.

`appearances verify --config ... --manifest ...` re-checks a manifest
without rendering, failing closed: every listed output must exist with its
recorded SHA-256 and size, every gate must have passed (a `not-run`
preflight is accepted only when no preflight manifest is configured), every
derived output needs a passed edition comparison against the primary, and
the manifest must name the current configuration (by digest), renderer
table entry and embedded hook and loader. Run it after a render-cache hit,
where the cache output is the manifest, and before publishing; `--release`
refuses a draft manifest.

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

`renderer.driver: "driver"` (research preview, off by default) renders every
appearance separately with the [renderer driver](../architecture/renderer-driver-design.md)
instead of the CLI: one persistent Chrome for Testing browser lays out each
appearance with the unmodified Vivliostyle viewer and `bibliomatics` prints
and post-processes it, with no Node or CLI process per render. It supports
only viewer and core 2.47.2 with Chrome for Testing 152.0.7977.75 or
159.0.8154.112 (the builds its equivalence with CLI 11.6.1 on the same
browser was proved on; the manifest records which), release mode and no `cli_args`;
anything else falls back to the CLI path, recorded as `driver_refused` in the
manifest (or fails with `--no-fallback`). Its PDFs match the CLI's in
edition, anchors, real numbers and every page's raster; they differ in
creation dates, structure node IDs, object order, cross-reference layout and
file size (the driver rewrites the whole file, as the CLI's output is, but
not byte for byte).

On Linux and macOS the driver's browser runs in its own process group, so a
signal sent to the `bibliomatics` process group (a terminal interrupt, or a
scheduler stopping a stage) does not reach the browser directly.
`appearances render` and `units render` stop it on an interrupt or SIGTERM
by cancelling the render, which kills the browser's whole group, helpers
included; a browser that does not exit within 10 seconds of closing is
killed the same way. If `bibliomatics` is killed outright (SIGKILL), Linux
kills the browser with it (a parent-death signal); on macOS the browser is
expected to exit when its DevTools pipe closes, and a render-cache batch
still records and stops every descendant of a stage.

With the driver, `derive: "roles"` (research preview) derives appearances
whose stylesheets have the same rules and differ only in paint values,
including root and scoped custom properties, colors inside
`-webkit-text-stroke`, shadows and `color-mix(in srgb ...)` (also of other
color custom properties through `var()`), `@page` and margin-box paint,
`color-scheme` and numeric custom properties used only by `opacity` or SVG
`stroke-width`.
It lays the publication out once with a sentinel value in every paint role
(served in place of the primary's stylesheets, never written to disk) and
prints every appearance, the primary included, after replacing each
sentinel with that appearance's value. A `color-mix()` is not a role: it
may be written once, for example in a shared base stylesheet, over color
custom properties each theme defines. The browser evaluates it after the
sentinels are replaced; the static check also evaluates it in Go with the
sentinels and with every appearance's values (reported as `mixes`) and
refuses a mix outside `srgb` or `srgb-linear`, of a color it cannot
evaluate, or whose sentinel value cannot be told from a sentinel or a
content color. Stylesheets are compared by CSS tokens, so whitespace CSS
ignores never counts. A custom property that nothing references (no
`var()` or other mention in any stylesheet or the HTML) is left out of the
comparison, whatever its value and wherever it is declared, and reported as
`ignored`. A page background rule, `@page { background-color: <color> }`,
present in some appearances only is added to the others with its initial
value `transparent` (reported as `materialized`), unless they paint the
page background in another `@page` rule or the value is not a color
literal; then the refusal asks for the same rule in every appearance. Any
other difference names the first statement without a counterpart. It refuses system colors,
`light-dark()`, color spaces other than sRGB, relative colors, `var()` inside
`rgb()` or `hsl()`, form controls and any difference that is not a paint
value. Sentinels are chosen more than one 8-bit step (in some channel) away
from every color the appearances use, literal or computed by `color-mix()`,
so no theme has to change its palette for them. Each print replaces
sentinel colors by value as well as by text, in inline styles, custom
properties (the renderer carries list marker colors in its own
`--viv-marker-color`) and style rules, and needs no sentinel left in any
element's or `::marker`, `::before`, `::after` or `::first-letter` box's
paint, every theme image swapped and the sentinel layout's geometry. The
in-page residue check has two modes (`residue` in the configuration). In
`narrow` (the default) it checks every inline value and style rule, by text
and by color value, plus the computed non-color paint of every element when
a role is numeric or a keyword; a sentinel color left only in a computed
style is then caught by the printed-PDF scan below, after printing: the
appearance is still refused, at the cost of one print. `full` also walks
the computed color paint of every element and of its pseudo-element boxes
before printing (about 17 s per appearance at 2,021 pages). The gate
detail records both counts. As a
last check every printed PDF is scanned for sentinel colors (page contents,
form XObjects, Type 3 glyphs, annotation appearances and shading colors);
a hit refuses the appearance, and a passed scan is recorded as the
`sentinel_scan` gate. `appearances verify` requires that gate and scans the
outputs again. Refused appearances are rendered separately by the driver
(or fail with `--no-fallback`). Each derived output's edition comparison with
the primary reads the primary's text once; the comparisons run concurrently
with the other gates under `--gate-workers` (`--compare-workers` is its
former name).

Supporting a new Vivliostyle or Chrome for Testing release, and what to do
on a security release, is described in
[renderer maintenance](renderer-maintenance.md).

Limits: `appearances` renders whole editions; building appearances from
incremental units is part of the `units` research preview (see [incremental layout
units](#incremental-layout-units-contract-preview)). Cache integration beyond
running the command under `render-cache` (with the manifest as the cached
output, re-checked by `verify`) is research.
