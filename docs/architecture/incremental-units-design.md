# Incremental layout units: rebuild one edition from cached parts (design)

**Status:** design approved; implemented as `bibliomatics units check` and,
as a research preview on the renderer driver, `units render` and `units verify`
(see [rendering](../guides/rendering.md)). Not accepted for real editions. The
research prototype is `examples/pagination/unitplan.py`,
`incremental.py`, `assemble.py`, `tagging.py`, `stableids.py`, `xrefs.py`,
`edits.py` and `processes.py` (PL2 and PL3 in the
[research roadmap](parallel-pagination-roadmap.md)); its measurements are in
the [partition results](../../examples/pagination/results/partition/README.md).

## Goal

A consumer's Makefile rebuilds one edition after an edit through one
supported `bibliomatics` command. Only the parts of the book whose layout
inputs changed are rendered again; the rest come from a cache. The command
assembles one tagged, navigable PDF that is the same edition a monolithic
render would produce, says what it reused and why, and refuses (or falls back
to the monolithic render, recorded) whenever it cannot prove that.

## Evidence the design rests on

Hosted runs on the synthetic fixture with CLI 11.6.1 (Core 2.47.2) and Chrome
for Testing 152.0.7977.75. Every incremental result was compared with a clean
monolithic render of the same edited fixture on the same runner and port:
native edition comparison, the same physical page for every logical anchor,
grayscale rasters of sampled pages and every blank page, native preflight
with every print-index entry, and a structure-tree check. All pass.

Full scale, 2,021 pages, 48 chapters, part split (14 units), folio overlay,
stable index anchors, two workers ([50224504873](https://github.com/blackwell-systems/bibliomatics/actions/runs/50224504873)):

| Edit | Units re-rendered | Units (s) | Monolithic (s) |
| --- | --- | ---: | ---: |
| none | 0 of 14 | under 1 | 158 |
| same-length word change | 1 | 8 | 155 |
| one extra page | 1 | 8 | 148 |
| index occurrence moved | 2 | 11 | 153 |
| two extra pages | 3 | 12 | 149 |
| one added index term | 2 | 11 | 150 |
| shared style rule | 14 | 105 | 155 |
| empty cache | 14 | 110 | 158 |
| four damaged cache entries | exactly those 4 | 20 | |

At 515 pages ([50223614068](https://github.com/blackwell-systems/bibliomatics/actions/runs/50223614068)) local edits take 6.6 to 9.6 s against a 16 s
monolithic render, but an empty cache (41.6 s) and a shared style change
(38.9 s) take more than twice as long.

**Measured limits that shape the design:**

* **Per-unit fixed cost about 2.6 s** (0.74 s process start, 0.6 s CLI setup,
  about 1 s viewer), whatever the unit's length. Units must stay large: a
  62-unit chapter split was no faster for edits (6.8 to 9.8 s at 515 pages)
  and doubled the empty-cache time ([50222459864](https://github.com/blackwell-systems/bibliomatics/actions/runs/50222459864)). A shared browser saved
  nothing (the connect is about 0.15 s).
* **Assembly costs about 3.4 s at 515 pages**, half of a small edit; the
  folio overlay is about 1.7 s of it.
* **Printed cross-unit page numbers limit reuse.** When body chapters print
  other units' page numbers, an early length change re-renders every unit
  that prints a shifted number: 8 of 14 units for two extra pages, all 14 and
  three reconciliation rounds for a page-number digit transition, slower than
  monolithic at 515 pages ([50239154038](https://github.com/blackwell-systems/bibliomatics/actions/runs/50239154038)). Moving a target without
  changing lengths re-renders only the units that hold or print it.
* **The incremental path pays off as books grow.** The monolithic render
  grows with page count; a local edit costs a few units plus assembly.

## Command surface

One new command with three verbs, mirroring `appearances`:

```sh
bibliomatics units check  --config units.json --report build/units-contract.json
bibliomatics units render --config units.json --manifest build/units.json
bibliomatics units verify --manifest build/units.json
```

* `check` runs the static unit contract on the converted edition (no
  browser): boundaries, converter requirements and the folio design. Exit 0
  when the edition can be built from units, 1 when it cannot (the report
  names every refusal), 2 on a usage or input error.
* `render` splits the converted edition into units, renders the units whose
  identity changed, reconciles page-printing units, assembles, applies the
  folios, runs the production gates and writes a manifest: the output PDF and
  its SHA-256, every unit with its identity, cache outcome and reasons, the
  reconciliation rounds, the gate results and any fallback.
* `verify` re-checks a manifest without rendering: the output digest, every
  cached unit it names, the gates it recorded, the configuration and toolchain
  identity. A missing or failed gate is reported as such, never as a pass.

The configuration is trusted operator input, like a render-cache plan:

```json
{
  "schema_version": 1,
  "renderer": {"dir": "node_modules", "cli": "11.6.1", "browser": "/path/to/chrome"},
  "entry": "build/book.html",
  "print_index_targets": "build/targets.json",
  "output": "build/book.pdf",
  "cache": "build/units-cache",
  "split": {"by": "part", "isolate_index": true},
  "running_strings": [{"name": "instrument", "from": "h2"}],
  "port": 14571,
  "workers": 2,
  "class": {"limit": 2, "memory_sensitive": true},
  "reconcile": {"max_iterations": 4},
  "fallback": "monolithic",
  "verify": {"manifest": "build/pdf-manifest.json", "monolithic": "periodic"}
}
```

**Alternative considered: render-cache plan entries.** Rejected as the
interface, kept as the engine. A unit's final inputs depend on the lengths of
other units and on reconciliation, so they cannot be written into a static
plan, and plan dependencies would key a unit on its predecessors' output
bytes, defeating reuse after a length-preserving edit (measured in PL3).
Instead `units render` builds one in-memory plan per reconciliation round and
runs it with the #49 scheduler (see below), so consumers get classes, memory
admission, process ownership, timeouts and stable ports unchanged.

## Declaring unit boundaries

Version 1 supports one boundary kind: **parts**. The converted HTML is cut
before every part heading (`h1.sect0` in Asciidoctor output), with the
front matter (title and contents) as the first unit and the print index
isolated as the last. Conversion runs once, on the unchanged manuscript, so
anchors, numbering, contents and index are identical to the monolithic
edition. Fragment links into another unit are rewritten to address that unit;
an anchor that only other units link to gets a hidden empty link in its own
unit so the renderer emits a destination for it. Those links sit on the
unit's end sentinel page (the last unit gets a trailing page of its own for
them), which assembly drops: the anchored element and the text around it
are untouched, so its destination keeps the edition's exact page and view
(a link inside a heading could raise the destination's top, and one inside
an empty anchor at a line break could move it to the previous page).

Every unit boundary must be a forced recto break in the edition's own CSS
(`break-before: right` on the part heading). The contract refuses an edition
where a boundary is not, because only then is a unit's layout independent of
where it starts and parity never crosses a boundary. Chapter split works and
is equivalent, but is not offered in version 1 because of the per-unit fixed
cost. A book whose boundaries may start on either side would need per-side
unit identity; refused until then.

Running heads that the renderer does not carry across documents are declared
(`running_strings`: the string name and the element that sets it); the value
current at each cut is applied to the next unit as a literal. Any other
cross-document state is refused.

## What the consumer's converter must provide

`units check` verifies each item on the converted output and refuses
anything it cannot verify:

1. **Edit-stable anchors.** Index occurrence anchors must be derived from an
   edit-stable section identity plus a section-local ordinal (the research
   transform names them `tbk-ix-<section>-<k>`), not from a document-wide
   counter. Otherwise one added term renames every later anchor and
   invalidates every later unit (7 units instead of 2 in the research
   fixture). Section IDs must be explicit or otherwise stable under unrelated
   edits. The bundled print-index extension would gain this as an option;
   consumers with their own converters implement the same rule.
2. **Link targets are elements with IDs**, not void elements, so a hidden
   link can be placed in them.
3. **Page-number generated content is declared and limited.** The contents
   and index use exactly `target-counter(attr(href url), page)` on known
   selectors. Body cross-references that print page numbers are allowed only
   in the declared form (for example `.pageref a::after { content: " (p. "
   target-counter(attr(href url), page) ")" }`). Units then carry the printed
   number as elements with the renderer's own structure (a pseudo-element span
   holding the text and a span for the number), because a literal number
   shaped with the surrounding text moves the glyphs after it by a fraction of
   a pixel. No other `target-counter`, `target-counters`, `target-text` or
   page-dependent content may remain.
4. **A folio design compatible with the overlay:** continuous decimal folios
   in one margin box on every page, blanks included, and no `@page :first`
   rules. Page-label resets (for example roman front matter) and unnumbered
   blanks are refused in version 1; both have working research designs for
   the inline-folio path but not yet for the overlay.

## Folio overlay and artifact tagging

Units are rendered with the folio margin box switched off and no page-counter
reset, so a unit's PDF depends only on its own content and is reused after
edits that only move it. A **folio sheet** (the edition's head and
stylesheet, one empty page per folio, transparent page and root backgrounds,
no running head) is rendered once at the next power of two of the page count
and cached, so a few added pages reuse it. Its marked content is turned into
`/Artifact` marked content before use (overlaid folios are pagination
artifacts, and the sheet's own structure tree is discarded), and `qpdf
--overlay` draws page `n` of the sheet over page `n` of the assembled book.
The folio of every page is then checked against its physical page. Overlaid
output passed every gate, including rasters of every blank page.

Theme note: the sheet carries paint (folio color), so with several
appearances there is one sheet per appearance (see below).

## Reconciliation, bounds and fallback

Units that print page numbers of targets in other units (the contents, the
index, and declared body cross-references) are reconciled to a fixed point:

1. Every other unit renders once, all at the same time; its length and local
   anchor pages are read from its PDF.
2. Each page-printing unit starts from a provisional length: its cached PDF,
   or a probe render with four-digit placeholder numbers alongside the
   bodies. The last unit (the isolated index, or the last part) starts no
   other unit, so it is probed only when another unit links to an anchor in
   it (for example a contents entry for the index heading); its anchors
   then count in every round like any other unit's.
3. Each round renders every page-printing unit with the global pages implied
   by the current lengths and anchors (reused when its printed numbers are
   unchanged) until no unit changes its own length or anchors.
4. The bound is `max_iterations` (default 4). A repeated state is a cycle and
   is refused at once.

A refused or unconverged reconciliation never produces a unit PDF. With
`fallback: monolithic` the command renders the edition monolithically and
records the reason in the manifest; with `fallback: none` the build fails.
The research harness exercised a bound of one round on a digit-width
transition: refused, recorded, and the fallback output was equivalent.

## Tagged assembly

Assembly concatenates the kept pages of every unit (dropping each unit's
trailing sentinel page) and rewrites document structure through qpdf's JSON
interface from standard-library Go:

* one destination dictionary named as the monolithic edition, every
  cross-unit link and outline entry pointing to it;
* one rebuilt structure tree: one `Document` element holding every unit's
  top-level elements in order; every element copied under a new object
  number with page and annotation references remapped; parent-tree keys
  offset, with page `/StructParents` and annotation `/StructParent` values
  offset to match; per-unit element IDs prefixed (each renderer document
  numbers its nodes from the start, and table header attributes refer to
  them); marked content of dropped pages removed; content directly under a
  unit's `Document` kept in an element of its own.

Mixed tagged and untagged units, streams in a structure tree, and role or
class maps that differ between units are refused. qpdf becomes a runtime
requirement of `units render` (Poppler already is for verification); its
version is part of the toolchain identity.

### Option: a parsed graph cache per unit PDF (design, not implemented)

**Problem.** A full assembly reads every unit PDF's object graph through
`qpdf --json` (without stream data) to merge structure trees and
destinations, even when the unit PDF is a cache hit that the previous build
already parsed. Measured on the 500-page fixture (14 units, a local
machine about 2.3 times faster than the hosted runner): one assembly takes
0.8 s, of which loading the 14 unit graphs is 0.29 s (qpdf JSON emission
plus Go decoding); the stage graph 0.10 s, the structure merge 0.08 s, the
rewrite and qpdf update 0.27 s. On the runner, a plain units grow at 500
pages spends 2.9 s of 7.1 s in assembly and its checks. The unit graphs are
the one part of that work whose input usually did not change (11 of 14
units are cache hits after a one-chapter edit). Derived appearances that
reuse the primary's assembly do not load unit graphs, so only the primary
(or a plain build) would gain.

**Design.** Beside each unit render-cache entry, store the parsed subset of
its graph that assembly uses: the qpdf JSON header, every object reachable
from the catalog's `/StructTreeRoot`, `/Dests` and `/Outlines`, the page
objects with their `/Annots` and `/StructParents` and the annotations' own
dictionaries, as `<pdf>.graph.json` with a schema version. Its key is the
PDF's SHA-256, the qpdf version (already part of the toolchain identity)
and the schema version; any mismatch, a missing or unreadable file, or a
page count that differs from the PDF's re-parses the PDF with qpdf and
rewrites the file. Writes are atomic (temporary file and rename), and the
cache prune keeps a graph file exactly when its PDF is kept. Nothing else
changes: the stage is still concatenated and read by qpdf, the rewrite is
still applied by qpdf, and every output check (qpdf `--check`, folios,
structure, sentinel scan) still reads the finished file, so a wrong cached
graph would fail the structure gate rather than reach an output.

**Expected gain and limits.** About 0.25 s locally (roughly 0.6 s on the
runner) per full assembly at 500 pages after a one-chapter edit, and
proportionally more at 2,000 pages; nothing on a cold build. Disk: about
half a megabyte per unit at 500 pages. It does not touch the structure
check of the output (the largest remaining step, about 1 s on the runner at
500 pages), which must read the file it checks.

**Before implementing.** Record the unit-graph load time per assembly in
the manifest and measure it at 500 and 2,000 pages on the hosted runner;
build the cache only if it is a material share of the grow build there.
Tests would cover a hit, a miss on a changed PDF digest or qpdf version, a
corrupted or truncated graph file (re-parsed, never trusted), a page count
mismatch, and pruning with the PDF.

## Cache identity

Each unit render is one single-output render-cache entry. Its key binds:

* the materialized unit inputs (unit HTML after the hidden target links,
  carried strings and printed numbers are applied, stylesheet, images,
  configuration);
* the toolchain: CLI, Core and viewer versions and bundle digest, lockfile,
  browser binary and version, fonts, Node, qpdf, and the unit contract
  version;
* the unit's fixed port (part of its command, so of its key);
* its incoming layout state: with the overlay only the page numbers it
  prints; never its start page.

A unit is reused only on an exact key match. A sidecar next to each cached
PDF records the identity components of the render that produced it, bound to
the PDF digest and the cache key. It never decides reuse; it explains every
outcome in the manifest (which component changed, or a missing, corrupted or
foreign entry) and provides provisional lengths, which are always re-derived
from the verified PDF. A reuse that contradicts the recorded identity fails
the build. The folio sheet and its artifact-marked form are cache entries of
their own, the latter bound to the sheet's digest and its own.

For the Makefile, `units render` runs under `render-cache` as one stage
whose single output is the manifest, with the configuration, converted
edition and toolchain identity as inputs, as `appearances` does. On a cache
hit, `units verify` re-checks every digest the manifest lists, so a missing or
altered output forces a render.

## Integration with render-cache scheduling

Each reconciliation round is an in-memory plan run with the #49 scheduler:

* unit renders form one resource class (`class.limit`, default 2; three
  workers were not faster than two on four cores), optionally memory
  sensitive, so they wait for normal host pressure and can be aborted after
  sustained pressure at the configured level;
* every unit command leads its own process group; cancellation, timeouts
  and aborts stop the group, every descendant recorded while the unit ran
  (by PID and start time, which reaches a browser the CLI detached on macOS),
  and on Linux any orphan;
* each unit's port is allocated stably from a declared range, so destination
  names in unit PDFs stay comparable across runs and workers;
* an aborted or failed unit fails the round; the build then fails or falls
  back as configured, and completed units stay cached for the next build.

## Interaction with appearances

Units and appearances compose; version 1 ships them separately:

* **Version 1:** `units render` builds one appearance. Several appearances
  are several configurations sharing nothing but the converted HTML.
* **Later, derived unit PDFs:** each unit render lays the unit out once and
  prints every derivable appearance (the PL4 hook). A unit then has one cache
  entry per appearance, bound to the primary unit PDF's digest and the
  appearance set digest, which is part of the unit identity, so a changed
  palette never reuses a stale derived PDF. A primary hit without a matching
  derived entry is a miss. This needs a multi-output cache entry or derived
  entries stored next to the primary; see [units with
  appearances](#units-with-appearances-design).
* **Assembly reuse:** appearances that share geometry by the PL4 contract
  have identical lengths, anchors and printed numbers, so reconciliation runs
  once and assembly runs once per appearance from the same plan. Each
  appearance gets its own folio sheet, derived from the primary sheet the
  same way.
* A shared style change that only changes paint could route to the PL4
  derived-appearance path instead of invalidating every unit; that needs the
  appearance contract to be applied between two versions of one theme.

## Production gates

Always, and fail closed:

1. The static unit contract (`units check`) on the converted edition.
2. Per unit: every exposed target has a destination, none is on the dropped
   sentinel page, the kept length is consistent, and a reused unit's length
   and anchors equal its recorded seed.
3. Assembly: every link, outline entry and destination resolves; `qpdf
   --check`; the folio of every page equals its physical page.
4. Structure: the catalog is marked, every page's marked content and every
   annotation resolves through the parent tree to a reachable element whose
   parent links back.
5. Native `pdf-verify` preflight against the consumer's manifest (fonts,
   links, print-index entries).

Periodically, and always before a release (`verify.monolithic`: `periodic`,
`release` or `always`): render the edition monolithically on the same host
and port and require edition comparison, the logical anchor comparison,
rasters of sampled and blank pages, and equal counts of headings, tables,
rows, cells, figures, lists, code and asides (the control has one more aside
per page, because overlaid folios are artifacts). This is the only gate that
compares the assembled book with the renderer's own monolithic layout; the
others prove internal consistency.

## Failure modes

| Failure | Behavior |
| --- | --- |
| Contract refusal (boundary, converter, folio design) | No unit render; fallback or failure as configured, reason in the manifest |
| Unknown renderer version | Refusal: the unit contract is verified per renderer version |
| Missing, corrupted, stale or foreign cache entry | That unit renders again; the manifest says why |
| Interrupted render | Nothing published for that unit (staging and rename); the next build reuses completed units |
| Reconciliation unconverged or cyclic | Refusal; fallback or failure, recorded |
| Reused unit disagrees with its recorded identity or seed | Build fails |
| Assembly, folio or structure gate fails | Build fails; the output stays but the manifest marks it failed |
| Memory admission timeout or abort | The round fails; completed units stay cached |
| Periodic monolithic comparison fails | Release refused; the manifest records the failing rules |

A refusal is never silent and never produces an assembled PDF that skipped a
gate.

## Option: fixed-width page-number slots (author design choice, not a default)

**Status:** an option for consumers whose body text prints cross-unit page
numbers. Not measured, not part of version 1, never applied by the tool on
its own.

**The problem it addresses.** When body units print other units' page numbers
("see page 93"), a page shift changes the printed text of every unit that
refers past the edit, so those units render again whatever the layout
design. A digit-width transition is worse: a wider number can change line
breaking, so the printing unit's own length changes, which moves later
targets and can change their numbers again. The stress fixture measured the
cost: an edit that pushed eight references from two to three digits
re-rendered all 14 units over three reconciliation rounds, 48.5 s against a
14.9 s monolithic render at 515 pages ([50239154038](https://github.com/blackwell-systems/bibliomatics/actions/runs/50239154038)).

**What a slot is.** The author gives every printed page reference a box of
fixed width that holds the largest page number the edition can have, for
example:

```css
.pageref a::after { content: " (p. " target-counter(attr(href url), page) ")"; }
.pageref .tbk-page-slot { display: inline-block; width: 4ch; white-space: nowrap;
                          text-align: right; font-variant-numeric: tabular-nums; }
```

with the number placed in the slot (in the renderer's own span structure, as
units already reproduce it). The slot's width, not the number's, takes part
in line breaking, so no printed value can change a line break, a page break
or a unit's length.

**How it bounds digit-width transitions.** With slots, a changed number
changes only the text inside a box of constant size:

* reconciliation needs one round: lengths and anchors cannot change, so the
  provisional lengths are final and no cycle is possible;
* only the units that print a changed number render again; units that merely
  follow them keep their cache entries, and the contents and index keep their
  lengths;
* a number with more digits than the slot is a contract violation detected
  before assembly (refusal, or the recorded monolithic fallback), never a
  silent overflow.

A further step, not designed here, would leave the slot empty in the unit
render and draw the numbers afterwards like the folios, so that a changed
number re-renders nothing; that needs the slot positions from the rendered
units and its own equivalence evidence.

**Why it must be an explicit author choice.** A slot is a visible
typographic change: short numbers sit in a padded box, references no longer
flow like ordinary text, and the reserved width must suit the largest page
the edition will ever have. Only the author can decide that this is
acceptable in their book's design, and it must be the same in the monolithic
edition so the two stay equivalent. The tool therefore never inserts, widens
or narrows slots; it only verifies them:

* the configuration declares each slotted reference with its digit count
  (for example `{"selector": ".pageref a::after", "slot_digits": 4}`);
* `units check` requires the declared rule to give the slot a width of at
  least that many `ch`, `white-space: nowrap`, an inline-block box and
  tabular digits (or a font whose digits share one advance), and refuses
  otherwise;
* `units render` refuses (or falls back) when a printed number has more
  digits than its slot, and records the widest number per slot in the
  manifest so the author can see the margin left.

Consumers who print references as labels ("see Instrument 9") need none of
this: label references do not depend on pages and never limit reuse.

## Units with appearances (design)

A consumer that edits often and publishes several reading themes needs both:
an edit renders only the changed units, and each changed unit is laid out
once and printed once per appearance (the PL4 roles path on the renderer
driver), instead of once per appearance. This section specifies that
combination; it replaces the "later, derived unit PDFs" bullet above.

**Configuration.** A units configuration may add an `appearances` section:

    "appearances": {
      "derive": "roles",
      "primary": "light",
      "appearances": [
        {"name": "light", "entry": "build/light/book.html", "output": "build/light.pdf"},
        {"name": "dark", "entry": "build/dark/book.html", "output": "build/dark.pdf"}
      ]
    }

The primary's entry is the configuration's `entry`. With `appearances`,
`render.output` is refused (each appearance names its output). Every entry
is a whole converted edition; by the PL4 contract they differ only in theme
image sources and in paint values of their stylesheets.

**Contracts, once per edition.** `units check` runs the unit contract on the
primary edition as today, and `appearance.CheckRoles` on all entries, primary
first, once per edition. Its role set (sentinel stylesheets by href, one
replacement list per appearance, theme images) is computed from whole
editions, never per unit: sentinel allocation depends on the colours in the
document it was computed from, so every unit must share one allocation. A
role refusal refuses the units build with appearances; version 1 has no
per-appearance fallback inside a units build (the consumer can still run one
units configuration per appearance).

**One split, one layout per unit.** The primary edition is split as today.
Units keep the edition's stylesheet hrefs, so the driver's overlay replaces
each edition stylesheet with its sentinel text for every unit render. The
unit sheets and the injected unit style that units render generates set no
paint (breaks, visibility, generated text and counters only), so the
sentinel palette covers every painted value. Each unit, probe and folio
sheet chunk renders as one driver `Set`: the layout once under the
sentinels, the page map from that layout, then one print per appearance with
its replacements and theme images. The in-browser gates (no sentinel
residue, every theme image swapped, geometry equal to the sentinel layout)
apply to every print; any refusal fails the build and names the unit and the
appearance.

**Cache identity: one entry, several outputs.** A unit's render-cache entry
is a set record (`<id>-<digest>.set.json`) that lists one PDF per appearance
(`<id>-<digest>.<appearance>.pdf`) with its SHA-256. The record is the cache
output; the per-appearance PDFs and the page map are written beside it by
the same render. The entry's identity adds the appearance set digest: the
sentinel sheets, every appearance's replacements and the digests of its
theme images. A hit requires the record and every listed PDF with its
digest; anything missing or different is a miss and renders again, so a
changed palette never reuses a stale print. The prune keeps every file a
used record lists.

**Reconcile once, assemble per appearance.** The geometry gate makes every
appearance of a unit share its pages, so lengths, anchors, page maps and
printed page numbers come from the primary appearance's PDF and
reconciliation runs once; units render also checks that every appearance's
page count equals the primary's. Assembly then runs once per appearance
from the same plan (starts, kept pages, stamped folio pages, destinations,
merged structure tree), each with that appearance's unit PDFs and its own
folio sheet (the folio sheet chunks are sets too, because folio paint
follows the theme). Appearances assemble concurrently up to `workers`. The
folio and structure gates run on every appearance's output.

**Edition reuse and verify.** The edition key adds the appearance set digest
and every entry; an unchanged edition reuses all outputs only when every
output still has its recorded digest. The manifest records, per appearance,
its output digest and gates, and per unit the digest of each appearance's
PDF; `units verify` re-checks all of them.

**Acceptance.** The five-theme synthetic fixture of the appearances
acceptance. For every appearance, its assembled PDF must pass the PL3 gates
against that appearance's own CLI monolithic render (preflight with the
print index, edition comparison including destination names, logical anchors
and rasters, tagging with the artifact folios), cold and after a grow edit,
at 16, 100 and 500 pages with 48 chapters, with no refusal.

**Structure observations (16 pages, five themes).** Every theme's separate
CLI render has the same structure tree. The units outputs match it in every
role except `/NonStruct`, the renderer's non-semantic grouping element:
units print materialized page numbers in the contents and the index as
plain text where the monolithic render generates them, which yields one
grouping fewer per printed page reference (36 fewer here), and the primary
appearance's print (the first print of each unit layout) has two groupings
more than the derived prints, an extra grouping level around the front
unit's title heading. That extra element is also why a derived theme's
concatenated prints have one object fewer than the primary's, so assembly
reuse falls back to the first derived theme's full assembly. Both are
resolved by the parity plan below (the acceptance now requires every role,
`/NonStruct` included, to equal the control's).

**Structure parity plan (planned, partly implemented).** The goal is exact
structure equality with a separate render, `/NonStruct` included, since a
consumer's adoption gate compares whole structure trees with only node IDs
masked:

1. Materialized page references take the renderer's own element shape: for
   every page-reference form (contents, print index, declared `.X a::after`
   forms) the generated `::after` becomes a wrapper with its literal text
   and a span for the number at the end of the link, the original rule gets
   `content: none`, and every `::after` rule of the edition is carried to the
   wrapper in source order and inside its enclosing at-rules, so the cascade
   result is the pseudo-element's. Each unit render checks in the browser
   that the inserted markup changes no selector match (rules matched with and
   without the markup on each affected link and its descendants; only the
   generated rules, or rules written for `::after`, may match the markup);
   otherwise the unit is refused. Implemented.
2. The extra grouping is traced to its cause and fixed there. Implemented:
   it was the viewer page's `body`, which the viewer marks `aria-busy` while
   its status reads loading. The viewer updates that status 100 ms after the
   last layout state change, so a print right after layout completes (the
   first print of a short unit) found `body` still busy, and the browser
   exposed it as one more grouping above the pages; a long document, a later
   print and the CLI (which polls once a second) did not. The driver now
   prints only once the body reports a settled status. Measured with a
   repeated-render probe (since removed): the grouping followed the busy
   body in every render, and no unit markup, browser context or concurrency
   setting changed it.
3. The acceptance requires `/NonStruct` equality, with no exemption, for
   units with and without appearances. Implemented: both pass at 16 and 500
   pages, cold and after edits, and every derived appearance now reuses the
   primary's assembly.

Measured on the five-theme fixture after step 1 (controls uploaded): every
role equals the control's except two differences, both now handled. Each
overlaid folio is an artifact where the monolithic render tags the folio
margin box as an `/Aside` with one `/NonStruct` (31 pages, 31 of each): this
is the documented exception, applied exactly, by identifying each control
folio subtree from its marked content showing the page number and requiring
one per overlaid folio. And each unit document wrapped its content in its own
top-level grouping where the edition has one: assembly now joins every later
unit's plain top-level grouping into the first unit's (`joined_wrappers`).
Assembly never removes any other grouping: the merge report records each
unit's top grouping chain (`tops`), so a render with an extra level fails
the exact gate instead of being hidden.

**Expected cost.** An edit lays out each changed unit once and prints it
once per appearance (about a fifth of a layout each, by the PL4
measurements), then runs assembly once per appearance. Assembly does not
share work across appearances in version 1; reusing one assembled structure
and swapping only page content streams per appearance is a later option.

## Destination views: the one-pixel snap (open, author decision)

**Status:** not fixed. The units acceptance compares every named
destination's page and view exactly, and a few destination tops differ from
the monolithic control by exactly one CSS px.

**Symptom.** Every difference seen so far is the same: same page, same left,
and a top 0.75 pt (one CSS px) higher in the units output than in the
control. Nothing else in a destination differs. Census on the synthetic
fixture, destinations compared over all cases of each run (measured runs
of 2026-12-18):

| Run | Destinations compared | Tops one CSS px higher |
| --- | ---: | ---: |
| units-driver 16 (all designs, three page geometries) | 2,907 | 13 (anchor-break design only) |
| units-driver 100 | 11,077 | 109 |
| units-driver 500 (incl. 170 x 240 mm design) | 11,583 | 444 (88 in the 170 x 240 mm design) |
| units-driver 2,021 pages (cold, noop, grow) | 759 | 72 |
| units-appearances 16, grow, five themes | 225 | 5 |
| units-appearances 100, grow, five themes | 1,265 | 10 |

The outline, logical and edition comparisons read the same destinations,
so at 2,021 pages they fail with it.

**Cause, as far as it is established.** The renderer records a
destination's top as a whole CSS px, and where that snap falls depends on
the page's index in the printed document as well as on the target's place
on its page: the same page content printed as the edition's page K and as a
unit render's page k < K can snap to adjacent pixels. A unit render's own
snap therefore cannot be copied when the target lies close to a pixel edge.

**What was tried.** With the diagnostic `render.measure_targets` (the
target's top t on its page, under the viewer's print rules), a rule of the
form top = B - 0.75 * floor(t + (K + 11) / 4096) reproduced every A5
control destination at 16 pages (every design) and 2,021 pages (cold and
grow builds), and every case at 100 and 500 pages except those below, with B
the top of the render's own document destination (the empty name) and the
text written by `driver.FormatReal` (the CLI's real formatter) from single
precision arithmetic; the appearances experiment matched at 16 and 100
pages. B and the text held in every case, including three other page
geometries. The per-page term did not:

* the `digits` control (station pages inserted early) has destinations at
  page indexes 201, 202 and 524, where the linear term is off: it needs a
  larger drift at 201 and a smaller one at 524;
* the 170 x 240 mm geometry at 500 pages needs a different per-page drift
  altogether (60 of its 504 tops mispredicted with the A5 constants).

**One function of the printed page index fits.** Each destination allows
a drift d in [n - t, n + 1 - t) at its page index, where n is its snapped
pixel. Taking every A5 control at its global page index and every unit
render at its own page index (counting every page the unit prints,
leading, blank and sentinel pages included), 76,732 rows over 332 indexes
admit one function d(index): no two rows conflict, controls and unit
renders alike. Where the rows pin it, d moves in steps of 1/64 px (64 of
the 1/4096 px steps): 0 up to index 20, then one or two steps at indexes
21 to 132, four or five at 169 to 272, seven or eight at 510 to 524,
thirty-two or thirty-three near 2,015. The linear term follows that
staircase on average, which is why it fits most documents and misses
where a document has destinations just past a step. So the snap depends on
the page's index in the printed document (and on the page geometry), not
on the document's content: the driver's monolithic render equals the
CLI's in every target top and destination, including 2,000 targets at
about 280 sub-pixel phases (origin probe, 16 to 500 pages). The fits
assume a target's top in a unit render equals its top in the monolithic
print; the probe has yet to confirm it on the `digits` control.

**Options.**

1. Destination probe print (recommended). After assembly, lay out a
   synthetic document with the edition's page geometry: one empty page
   container per edition page and, on each page K holding a destination,
   one empty marker per destination at its measured top. Print it once
   with the same print parameters, read the destination views Chrome
   writes and copy their tops into the assembly. It reproduces whatever
   function of the page index Chrome applies, without a formula. Cost: one
   print of empty pages per build. Fidelity check in the acceptance: on
   every control, the probe's tops equal the monolithic tops. Requires the
   target measurement in every unit render (it does not change printed
   output) and fails closed for a destination without a measured target.
2. Print each unit at its edition index: the unit render places its pages
   after K0 empty page containers and prints only its own pages. Cost: a
   unit's start page enters its print, so any edit that changes a unit's
   length re-renders every later unit (today only units whose page numbers
   change do); the driver prints in the session that lays out, so a
   re-print is a full unit render.
3. A tabulated or closed form for d(index): needs the staircase for every
   page geometry, which the data does not yet pin down; not recommended.
4. A gated tolerance: allow a destination top exactly 0.75 pt (one CSS px)
   higher than the monolithic one, same page and left, nothing else; the
   destinations, outline and logical gates record every such destination,
   and the edition comparison (driver work) needs the same allowance.
   Author decision; not implemented.
5. Keep the exact gate and today's output: units stay unadopted for
   editions with destinations near pixel edges.

Whether the current diagnostic (the viewer's print rules injected) and the
origin probe's measurement (screen media, right before the print, nothing
injected) give the same tops is not yet checked. The first hypothesis, a
per-page term of 793.701 px (the page container) less 793.70079 px (the
paper), is ruled out: no offset fits it at 2,021 pages. Synthetic repro:
the `anchor-break` units design at 16 pages (4 tops cold, 9 after the grow
edit). The measurement stays a diagnostic option (off by
default); nothing in assembly rewrites destination views yet.

## Research only

* Shared browser (`--browser-url`); no measured gain.
* Chapter split and finer units, until the per-unit fixed cost falls (for
  example several unit builds in one long-lived renderer process, which the
  CLI's process-wide logger and cleanup state currently make unsafe).
* The PL2 stress fixture (digit probes, wrapping page references), and
  fixed-width page-number slots until measured (see the option above).
* Page-label resets, unnumbered blanks and parity crossing unit boundaries
  with the overlay.
* Colour-only style changes through the PL4 path (derived unit PDFs for
  several appearances are specified above).

## Open questions

* Whether the folio overlay and assembly (about 3.4 s at 515 pages) should
  move into one pass over the unit PDFs, and whether qpdf is acceptable as a
  runtime dependency or a Go writer is preferred.
* Whether the bundled print-index extension should emit section-local
  occurrence anchors by default or behind an attribute.
* How often the periodic monolithic comparison must run for a consumer's
  confidence (every N builds, nightly, release only).
* Measured benefit on a real consumer, in its own private workspace, under
  PL6.
