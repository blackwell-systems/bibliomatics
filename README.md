<h1 align="center">
  <img src="assets/branding/bibliomatics.png" alt="Bibliomatics" width="780">
</h1>

<p align="center">
  <a href="https://github.com/blackwell-systems"><img src="https://raw.githubusercontent.com/blackwell-systems/blackwell-docs-theme/main/badge-trademark.svg" alt="Blackwell Systems"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/core-Go_standard_library-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go standard library"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0-333?style=for-the-badge" alt="License"></a>
</p>

**Build technical books the way you build software: with tests, dependency checks and evidence you can check.**

A book that renders cleanly is not necessarily correct. Its code examples may no longer run, a cross-reference may point at a section that moved, a concept may be used before it is explained, or an API may have changed since the chapter was written. Bibliomatics checks these things the way CI checks code, and records exactly what it verified.

It can:

- parse the manuscript and check its structure, includes and cross-references;
- run the code examples and compare their output with what the book prints;
- track which APIs and concepts the book covers, and whether concepts appear in teaching order;
- check rendered PDFs: pages, fonts, links, bookmarks and printed index page numbers, comparing page ranges in parallel and reusing verified results when the inputs are unchanged;
- bind verified claims and reviews to the exact section content, examples and figures they covered, so an edit makes only what it touched stale;
- seal the results in a receipt tied to the exact inputs, so you can see when they go stale;
- render and verify a large book faster, with every shortcut proven against an ordinary whole-book render; see [fast, and provably exact](#fast-and-provably-exact).

Authors, CI pipelines and AI agents read the same results through the command line, a local browser workbench (Studio) or an optional read-only MCP adapter. Bibliomatics is a single Go binary with no third-party dependencies, and it runs on your own machine. It works with the editor, Git repository and renderer you already use; nothing moves into a special service. AsciiDoc is the supported manuscript format.

Bibliomatics grew out of writing technical books and is used to produce a Go standard library reference planned at roughly 1,500 to 2,000 pages. [Treating a Technical Book Like a Software System](https://blog.blackwell-systems.com/posts/bibliomatics-publication-engineering/) tells the story behind it.

[Quickstart](#quickstart) · [Fast, and provably exact](#fast-and-provably-exact) · [Adopt an existing book](#adopt-an-existing-book) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md)

## Fast, and provably exact

A long book in several reading themes takes a long time to render, and longer to check. Bibliomatics cuts both with three techniques:

- **Incremental units.** The book is laid out in parts. After an edit, only the parts it changed are laid out again, page numbers are reconciled across the whole book, and the parts are assembled into one tagged PDF.
- **Several themes from one layout.** Themes that differ only in color are laid out once and printed once per theme.
- **Parallel, reusable and targeted verification.** Page comparisons run in parallel ranges. Verified results are reused when nothing they depend on changed. During development, only the pages an edit could have changed are compared.

**The guarantee.** Each shortcut is proven, with zero tolerance, to produce the book an ordinary whole-book render produces. Themes are compared object by object (only timestamps and internal structure IDs may differ) and on the pixels of every page. Units are compared on text, structure tree, bookmarks, every link destination's page and position, and sampled and blank page rasters. Whatever a shortcut cannot prove safe, such as CSS outside its contract, it refuses, and the book renders the ordinary way. These proofs run on synthetic test books in CI; see the [rendering guide](docs/guides/rendering.md).

On a synthetic 2,021-page test book (GitHub-hosted runners; each row compares runs on one runner):

| Task | Ordinary render | With Bibliomatics |
| --- | ---: | ---: |
| Whole book, empty cache, with units ([run](https://github.com/blackwell-systems/bibliomatics/actions/runs/50264300062)) | 160.9 s | 75.6 s |
| One edit that adds a page: 3 of 14 parts re-rendered (same run) | 165.6 s | 37.3 s |
| Five reading themes, from one layout ([run](https://github.com/blackwell-systems/bibliomatics/actions/runs/50342045501)) | 884.1 s | 524.9 s |
| Visual check of every page against a reference (same run) | 216.2 s | 21.1 s |

The units run predates the exact structure and link-destination gates, which now pass at up to 515 pages; the 2,021-page confirmation under them is in progress. The ordinary renders use the same pinned Vivliostyle release, so the gains come from Bibliomatics, not from a renderer upgrade.

**What the checks have caught.** Each of these was caught before it could reach a published PDF, and is now detected or compensated for, with a check that fails if the behavior changes again:

- theme colors leaking into list markers, because the renderer keeps marker colors in its own format (every derived PDF is now scanned for leftover placeholder colors);
- a viewer status attribute, still set when a short part was printed, becoming an extra level in the PDF structure tree (prints wait until the viewer settles, and structure must match exactly);
- the browser's page offset, which grows in powers of two along a long document, moving some link destinations by one pixel when a part is printed on its own (assembly applies the browser's rule, checks it on every part, and a separate gate checks it on every reference render);
- a contents entry that links into an isolated index part, which stopped the build because that page number was unknown (the last part is now measured whenever another part links into it, and a test book covers it).

These rendering features are verified on synthetic test books in CI.

## What it answers

| Stage | Question | Command |
| --- | --- | --- |
| Setup | Is my Docker and parser setup usable? | `doctor` |
| Structure | Do includes, anchors and cross-references resolve? | `check` |
| | Which cross-references point at sections I have not written yet? | `references` |
| Examples | Do my code examples still run and match their recorded output? | `check --run-examples` |
| Knowledge | Are concepts introduced before they are needed? | `concepts` |
| | Which APIs have I covered, and which are missing or excluded? | `inventory`, `coverage` |
| Claims and reviews | Which claims still need verification, and which verified claims and recorded reviews still match the content they covered? | `check --release`, `claims status`, `reviews status` |
| | Which sections are ready, and what blocks each one? | `inspect --operation section-readiness` |
| Rendering | Can I print several reading themes from one layout, or re-render only what an edit changed, and still get the PDFs a separate render would produce? | `appearances`, `units` |
| | Can I run my renders as one batch that reuses unchanged outputs and starts heavy renders only when memory allows? | `render-cache --plan` |
| Rendered output | Are PDF pages, fonts, links and printed index page numbers correct? | `pdf-verify` |
| | Do reading themes, editions or rebuilds differ? | `pdf-review`, `pdf-compare`, `visual` |
| Evidence | What was verified, for which inputs and toolchain, and is it still current? | `evidence run`, `evidence verify`, `quality` |
| | Can I browse or query all of that? | `serve` (Studio), `inspect` |

Every command has `--help`, and `bibliomatics commands` emits a machine-readable catalog. The [CLI reference](docs/reference/cli.md) covers the rest, including `parse`, `document`, `lint`, `dependencies`, `index`, and the claim and review commands that record and bind verification.

## Writers and independent verifiers

Bibliomatics keeps writing and verification separable, whether the participants are people, CI or AI agents:

- **Verify an exact commit.** A writer integrates a change and names the commit to verify. A verifier checks it out in a clean worktree, builds the pinned toolkit and reproduces the same checks, so the result describes that commit, not a branch that has since moved.
- **Treat registry edits as transactions.** `claims promote`, `claims reopen` and `claims bind` accept `--dry-run`, which prints the change without writing. The real commands edit only the claims they target, write atomically and refuse the request when a row would become invalid or a dependency cannot be resolved.
- **Re-verify what changed.** Because claims and reviews are bound to section content, a correction makes only the sections it touched stale. Review effort follows the size of a change rather than the size of the book.
- **Keep approval human.** Bindings and review records state what was checked against which content. They do not promote, accept or approve anything.

## See it

Studio, the local read-only workbench, on the author's Go standard library reference: a real manuscript in progress, shown with the author's permission.

<table>
  <tr>
    <td width="50%"><a href="assets/screenshots/book/overview.png"><img src="assets/screenshots/book/overview.png" alt="Studio overview of the Go standard library reference: 491 sections, 5,290 parser nodes and 356 includes, with current evidence"></a><br><sub>Overview of a sealed run: 491 sections from 356 included files</sub></td>
    <td width="50%" rowspan="3" valign="top"><a href="assets/screenshots/book/atlas.png"><img src="assets/screenshots/book/atlas.png" alt="Knowledge Atlas of the book's concepts in four layers, showing all 18 recorded prerequisite relationships such as go-concurrency to go-goroutine to go-channel to go-happens-before"></a><br><sub>Knowledge Atlas: concepts arranged by recorded prerequisites, so teaching order can be checked</sub></td>
  </tr>
  <tr>
    <td><a href="assets/screenshots/book/quality.png"><img src="assets/screenshots/book/quality.png" alt="Studio quality view: manuscript, examples, structure and indexes pass; API coverage incomplete; PDF stages not run"></a><br><sub>Quality: every stage reported, including what has not run</sub></td>
  </tr>
  <tr>
    <td><a href="assets/screenshots/book/coverage.png"><img src="assets/screenshots/book/coverage.png" alt="Studio API coverage view listing bufio declarations with drafted status, documenting section and fingerprint"></a><br><sub>API coverage: each declaration's status and where it is documented</sub></td>
  </tr>
  <tr>
    <td valign="top"><a href="assets/screenshots/book/section-readiness.png"><img src="assets/screenshots/book/section-readiness.png" alt="Studio section readiness for the section Deadlines and time budgets: 516 sections and 1,312 recorded blockers in the book; this section has three drafted context APIs and one pending reference to pkg-time, each with an Open button"></a><br><sub>Section readiness: one section's recorded facts and the blockers left before release, each one click from its source</sub></td>
    <td valign="top"><a href="assets/screenshots/book/references.png"><img src="assets/screenshots/book/references.png" alt="Studio cross-references view: 165 resolved, 163 pending and 0 unresolved targets, with pending references grouped by the planned chapter that owns them"></a><br><sub>Cross-references: resolved, pending and unresolved targets, with pending ones grouped by the planned chapter that will own them</sub></td>
  </tr>
</table>

These are real captures, not mockups; [provenance.json](assets/screenshots/book/provenance.json) records the capture, toolkit commits and image hashes. Counts differ between captures because they come from separate sealed runs of a manuscript in progress; provenance.json records each run's receipt. CI also captures Studio on the public synthetic [publishing example](examples/acceptance/README.md); see [demonstrations](docs/guides/demonstrations.md).

<a href="assets/screenshots/rendering/themes.png"><img src="assets/screenshots/rendering/themes.png" alt="The top of one page of a synthetic acceptance fixture in five reading themes, light, dark, sepia, ember and frost, each showing the same heading, links, step diagram, code listing, table and note in the same positions with different colors"></a>
<sub>A synthetic acceptance fixture, not a real book: the top of the same page in five reading themes (light, dark, sepia, ember, frost), all printed from one layout by the `appearances` command. The sepia and frost test themes tint only the text area, not the whole page. In that acceptance run each theme had no raster difference from a separate render of the theme. [provenance.json](assets/screenshots/rendering/provenance.json) records the run, artifact and hashes.</sub>

## Requirements

| Capability | Needs |
| --- | --- |
| Build the CLI | Go 1.27.4 (the CI reference toolchain) and Git |
| Manuscript checks | Docker, or a compatible engine such as Colima, plus a local Asciidoctor image (built below) |
| Example execution | The runtimes your examples use (Go, Python, Node.js, Rust and others) |
| PDF checks | Poppler; qpdf for internal-link checks |
| Rendering | Your own renderer command, which `render-cache` runs unchanged; Bibliomatics checks its output and does not replace it |
| Rendering previews (`appearances`, `units`) | A Vivliostyle installation you install yourself (CLI 11.6.1, Viewer and Core 2.47.2) and Poppler. The default `appearances` path also needs Node and a Chromium browser; the opt-in renderer driver needs Chrome for Testing 152.0.7977.75 or 159.0.8154.112; `units render` also needs qpdf |
| Studio | A browser and a sealed verification run |

Linux is the reference host. macOS works with a local Docker engine, but Docker must be able to see the parser's scratch directory (see [known limits](#known-limits)). See [installation](docs/getting-started/installation.md) for platform details.

## Quickstart

No version has been released yet, so build from a clean checkout and pin an exact commit when you adopt it. The [install options](#install) arrive with the first release.

```bash
git clone https://github.com/blackwell-systems/bibliomatics.git
cd bibliomatics
mkdir -p build
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
```

**1. Check the host.** `doctor` reports Docker CLI, engine, context and credential-helper problems before they turn into confusing parser failures.

```bash
./build/bibliomatics doctor
```

**2. Build the parser image.**

```bash
docker build -t booktool-parser:local - <<'DOCKERFILE'
FROM ruby:3.3-slim
RUN gem install asciidoctor -v 2.0.23 --no-document
DOCKERFILE
./build/bibliomatics doctor --parser-image booktool-parser:local
```

The second `doctor` run also probes whether Docker can see the parser's scratch directory.

**3. Verify the sample book.** The [minimal technical book](examples/quickstart/) has a manuscript, a tagged Go listing, golden output and editorial registries.

```bash
./build/bibliomatics check \
  --root examples/quickstart \
  --run-examples --release \
  --report build/quickstart/diagnostics.json
```

This follows includes, verifies cross-references and concept declarations, runs the example and compares its output. It exits nonzero on blocking findings.

**4. Summarize the results.**

```bash
./build/bibliomatics quality \
  --build-dir build/quickstart \
  --json build/quickstart/quality.json \
  --html build/quickstart/quality.html
```

Open `build/quickstart/quality.html`. Stages without a supplied report show as `not-run`, never as passed.

**5. Open Studio.**

```bash
bash examples/quickstart/studio.sh
```

The script needs a clean checkout. It seals a fresh verification run, verifies its receipt and starts Studio on a loopback port. Open the private URL it prints; stop it with Ctrl+C. See the [Studio guide](docs/guides/studio.md) for reusing an existing run.

Next: [the full quickstart](docs/getting-started/quickstart.md) adds real parsing, generated indexes and a deliberate failure. The [public publishing example](examples/acceptance/README.md) shows a complete multi-chapter pipeline with light and dark PDFs and numeric print indexes. The quickstart and that example both run in CI.

## Install

No version has been released yet; build from source as in the quickstart. Install options (Homebrew, Scoop, an install script, `.deb` and `.rpm` packages and a container image) will be published with the first release; see the [release policy](docs/reference/releases.md). Manuscript checks need the parser image in either case: build it as in quickstart step 2 and pass it as `--parser-image`.

## Adopt an existing book

Bibliomatics works with the tools you already have, so you can adopt it one stage at a time.

1. **Pin it.** Record the toolkit commit, for example in a lock file, and build the binary from that commit with the flags above. Pin the parser image and example toolchains too.
2. **Wrap it.** Call the binary from your own Makefile or scripts, so the routine path is one command for authors and CI. On macOS, set `BIBLIOMATICS_PARSER_TMPDIR` to a directory under your home or project.
3. **Start with structure.** Copy the [sample configuration](examples/quickstart/bookcheck.json) and run `check`. For an existing book, start from a reviewed baseline of current findings instead of disabling rules.
4. **Add examples.** Link printed listings to tagged source files and enable `check --run-examples`.
5. **Add knowledge.** Declare concept prerequisites and reconcile API coverage, as far as your book needs them. Run `lint` on each snapshot.
6. **Record claims and reviews.** Add claims as `pending`, record verified ones with `claims promote` so they are bound to the content they were checked against, and use `claims status` and `reviews status` to see what an edit made stale; see [editorial records](docs/guides/editorial-records.md).
7. **Seal and render.** Record a trusted verification plan, seal runs into receipts, and add PDF and print-index checks for the editions you build.

See the [adoption guide](docs/getting-started/adoption.md), [configuration reference](docs/reference/configuration.md) and [troubleshooting](docs/getting-started/troubleshooting.md).

## What a passing result means

- A passing check is evidence about the inputs supplied and the rules implemented. It is not proof of factual accuracy, complete API coverage, accessibility or approved layout.
- Checks that did not run are reported as `not-run`. Missing evidence never becomes a pass.
- A receipt records exact inputs and toolchain identity. If any of them changes, the receipt is stale until you verify again.
- Bibliomatics cannot judge whether an explanation is clear, whether a definition helps a beginner, or whether an example covers the failures readers actually hit. Those still need human review.
- Publication approval stays with the author and editor. Bibliomatics has no approval API.
- Example and renderer commands execute trusted code. Do not use Bibliomatics as a sandbox for untrusted projects.

## Interfaces

- **CLI:** the primary interface, for people, CI and agents with shell access. Agents can use `bibliomatics commands` to discover operations and `bibliomatics inspect --envelope` to get structured evidence. See [agent workflows](docs/guides/agent-workflows.md).
- **Studio:** a local, read-only browser workbench covering sections, search, concept relationships, coverage, diagnostics, readiness and receipt-bound page previews. It never reruns verification or serves arbitrary files. See the [Studio guide](docs/guides/studio.md).
- **MCP:** an optional adapter, built separately, that gives MCP clients bounded read-only inspection of one configured workspace. It cannot edit, run jobs or approve anything. See the [MCP adapter](mcp/README.md).

All three use the same shared inspection services and report the same evidence.

## Known limits

- **Format:** AsciiDoc is the only implemented manuscript format.
- **Docker scratch mounts:** parsing needs Docker. If Docker cannot see the default temporary directory, which is common on macOS, set `BIBLIOMATICS_PARSER_TMPDIR`; `doctor --parser-image` detects this.
- **Strict PDF preflight:** `pdf-verify` refuses a PDF when Poppler reports diagnostics. Renderers that name destinations after a long preview URL can exceed the PDF name limit of 127 bytes; set `tolerate_long_names` in the manifest to accept exactly that warning, or keep anchors and preview paths short.
- **Freshness scope:** claim and review freshness covers a section's own content, the figures it shows (through `derived_assets` rules) and the examples it includes. It does not cover nested child sections, shared document attributes, configuration or toolchain versions. With `example_scope: directory`, only files directly in an example's directories count, so a fixture under a subdirectory such as `testdata/` is not part of the binding unless it is registered as one of the example's sources. Sections without explicit anchors get title-derived IDs, which change when the title does.
- **Large registries:** registry files have no toolkit size limit. GitHub's Contents API returns no inline content above 1 MiB, so remote workflows should fetch registries with the raw media type, the blobs API or `git show`, and verify the Git blob SHA. See [large registries](docs/guides/editorial-records.md#large-registries-and-remote-access).
- **Fit:** the payoff grows with length and revision churn. For a short piece, the cost of stable identifiers, registries and executable examples may outweigh the benefit.
- **Optional tools:** individual PDF checks need their tools installed, for example qpdf for internal links.
- **Rendering previews (experimental):** `appearances`, the renderer driver and `units` are verified only on synthetic fixtures. The driver is proved only for Vivliostyle Viewer and Core 2.47.2 with Chrome for Testing 152.0.7977.75 or 159.0.8154.112. Each refuses CSS it cannot prove safe (for example system colors, `light-dark()`, page-label resets or undeclared running strings): `appearances` then renders that appearance separately, or fails with `--no-fallback`; `units render` refuses the build, and falls back to one monolithic render only when page references do not converge. On those fixtures a units build equals its monolithic render in text, sampled and blank-page rasters, structure tree, bookmarks and destination views. `units render` fails, with no automatic fallback, on a named destination on the page whose end reaches 2^21 CSS px into the printed book, or any later page (about page 2,638 of an A5 edition onwards), because the browser's destination offset is not a per-page constant there. It also fails on a destination from 2^20 px (about page 1,320 of an A5 edition) whose top lies exactly on a half pixel, because which way the browser rounds it is not yet known. Every other destination in the recorded runs is reproduced. Renders are memory heavy: lanes, browsers and plan workers default to 1, and memory-aware admission of renders is opt-in (`memory_sensitive`); `visual` and the appearances gates run two at a time by default, starting the second only at normal host memory pressure. Targeted verification of the pages a units build changed (`units pages`, `visual --pages`) is for development only and never counts as release evidence. The driver loads your installed Vivliostyle viewer unmodified and does its PDF post-processing in Go; the default `appearances` path rewrites part of the Vivliostyle CLI in memory. Bibliomatics does not bundle Vivliostyle; you install it yourself. See [rendering](docs/guides/rendering.md) and the [renderer driver design](docs/architecture/renderer-driver-design.md).
- **Linux-only operator features:** controlled parser jobs, and the optional persistence providers they use, are experimental and Linux-only. Normal verification does not need them.

## Project status

**Pre-release.** No stable release has been published.

| Tier | Includes |
| --- | --- |
| Accepted core | Native CLI, semantic checks, example execution, concepts, coverage, indexes, PDF checks, receipts and quality reports; CI-verified on public fixtures |
| Previews | Studio and the read-only MCP adapter |
| Experimental | Controlled Linux parser jobs, durable job persistence (SQLite, PostgreSQL, AWS) and internal evidence-bound authoring; not needed for normal use |
| Experimental: rendering | `appearances`, the renderer driver, `units render` and `render-cache --plan` scheduling; verified only on synthetic fixtures (where units output equals the monolithic render exactly) |

See the [roadmap](ROADMAP.md) for exact scope and outstanding gates, the [release policy](docs/reference/releases.md) and the [security boundaries](docs/architecture/security.md).

## Documentation

| Start here | Purpose |
| --- | --- |
| [Documentation home](docs/README.md) | All guides, by task |
| [Quickstart](docs/getting-started/quickstart.md) and [adoption](docs/getting-started/adoption.md) | First verified book, then your own |
| [CLI](docs/reference/cli.md) and [configuration](docs/reference/configuration.md) | Commands, registries, policies, inputs and outputs |
| [Evidence](docs/concepts/evidence.md) and [quality reports](docs/guides/quality.md) | Receipts, freshness and summaries |
| [Editorial records](docs/guides/editorial-records.md) | Claims, findings, review records that stay current, and source lint |
| [PDF verification](docs/guides/pdf-verification.md) and [print indexes](docs/guides/print-index.md) | Rendered-output checks, including multi-theme review |
| [Rendering](docs/guides/rendering.md) and [renderer maintenance](docs/guides/renderer-maintenance.md) | Render cache and batch plans, several appearances from one layout, incremental units, and supporting new Vivliostyle and Chrome releases |
| [Publication engineering](docs/concepts/publication-engineering.md) | Why the toolkit exists, its principles and architecture |
| [Treating a Technical Book Like a Software System](https://blog.blackwell-systems.com/posts/bibliomatics-publication-engineering/) | The story behind the toolkit, from the books that shaped it |

Contributors: [CONTRIBUTING](CONTRIBUTING.md), [architecture](docs/architecture/README.md), [handoff](HANDOFF.md), [changelog](CHANGELOG.md).

How rendering shortcuts are checked: the [rendering and verification pipeline](docs/architecture/architecture.md#rendering-and-verification-pipeline) diagrams show where each one fails closed and where it is compared with an independent render.

## License

[Apache License, Version 2.0](LICENSE). Public examples and tests use self-contained synthetic manuscripts.
