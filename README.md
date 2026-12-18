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
- check rendered PDFs: pages, fonts, links and printed index page numbers;
- bind verified claims and reviews to the exact section content, examples and figures they covered, so an edit makes only what it touched stale;
- seal the results in a receipt tied to the exact inputs, so you can see when they go stale.

Authors, CI pipelines and AI agents read the same results through the command line, a local browser workbench (Studio) or an optional read-only MCP adapter. Bibliomatics is a single Go binary with no third-party dependencies, and it runs on your own machine. It works with the editor, Git repository and renderer you already use; nothing moves into a special service. AsciiDoc is the supported manuscript format.

Bibliomatics grew out of writing technical books and is used to produce a Go standard library reference planned at roughly 1,500 to 2,000 pages. [Treating a Technical Book Like a Software System](https://blog.blackwell-systems.com/posts/bibliomatics-publication-engineering/) tells the story behind it.

[Quickstart](#quickstart) · [Adopt an existing book](#adopt-an-existing-book) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md)

## What it answers

| Stage | Question | Command |
| --- | --- | --- |
| Setup | Is my Docker and parser setup usable? | `doctor` |
| Structure | Do includes, anchors and cross-references resolve? | `check` |
| | What does the parsed manuscript actually contain? | `parse`, `document` |
| | Which cross-references point at sections I have not written yet? | `references` |
| | Will inline AsciiDoc render the code I wrote, or rewrite `<=`, `...` and `--`? | `lint` |
| | Which entries does a changed file affect? | `dependencies` |
| Examples | Do my code examples still run and match their recorded output? | `check --run-examples` |
| Knowledge | Are concepts introduced before they are needed? | `concepts` |
| | Which APIs have I covered, and which are missing or excluded? | `inventory`, `coverage` |
| | Can I generate the glossary and subject and API indexes? | `index` |
| Claims and reviews | Which technical claims still need verification? | `check --release` with a claims registry |
| | Are my claim and finding registries valid before I commit? | `document --claims --findings` |
| | Can I record a claim as verified, or reopen it, without touching other rows? | `claims promote`, `claims reopen` |
| | Which verified claims still match the content and tests they were verified against? | `claims bind`, `claims status` |
| | Which recorded reviews still apply after I edit the text? | `reviews fingerprint`, `reviews status`, `reviews dependencies` |
| | Which sections are ready, and what blocks each one? | `inspect --operation section-readiness` |
| Rendering | Can I run my renders as one batch that reuses unchanged outputs, respects dependencies and starts heavy renders only when memory allows? | `render-cache --plan` |
| | Can I render several reading themes from one layout instead of laying the book out once per theme? | `appearances check`, `appearances render`, `appearances verify` |
| | After an edit, can I lay out only the parts of the book that changed and still get one complete PDF? | `units check`, `units render`, `units verify` |
| Rendered output | Are PDF pages, fonts, destinations and printed index page numbers correct? | `pdf-verify` |
| | Does one entry render consistently across reading themes, with clean links and no leaked IDs? | `pdf-review` |
| | Do editions or rebuilds differ in content or pixels? | `pdf-compare`, `visual` |
| Evidence | What was verified, for which inputs and toolchain, and is it still current? | `evidence run`, `evidence verify`, `quality` |
| | Can I browse or query all of that? | `serve` (Studio), `inspect` |

Every command has `--help`. `bibliomatics commands` emits a machine-readable catalog. See the [CLI reference](docs/reference/cli.md).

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

The renderer driver loads your installed Vivliostyle viewer unmodified in Chrome for Testing and does the PDF post-processing in its own Go code. Bibliomatics does not bundle Vivliostyle, and on the driver path it does not modify it. The default `appearances` path instead rewrites part of the Vivliostyle CLI build in memory. A licensing review of both paths is pending; see the licensing section of the [renderer driver design](docs/architecture/renderer-driver-design.md).

Linux is the reference host. macOS works with a local Docker engine, but Docker must be able to see the parser's scratch directory (see [known limits](#known-limits)). See [installation](docs/getting-started/installation.md) for platform details.

## Quickstart

No version has been released yet, so build from a clean checkout and pin an exact commit when you adopt it. The [install options](#install-after-the-first-release) below apply once a release exists.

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

## Install (after the first release)

Once a version is released, install it with any of:

| Platform | Command |
| --- | --- |
| macOS or Linux (Homebrew) | `brew install blackwell-systems/tap/bibliomatics` |
| macOS or Linux (script) | `curl -fsSL https://raw.githubusercontent.com/blackwell-systems/bibliomatics/main/install.sh \| sh` |
| Windows (Scoop) | `scoop bucket add blackwell-systems https://github.com/blackwell-systems/scoop-bucket` then `scoop install bibliomatics` |
| Debian, Ubuntu, Fedora, RHEL | the `.deb` or `.rpm` from the [releases page](https://github.com/blackwell-systems/bibliomatics/releases) |
| Container | `docker pull ghcr.io/blackwell-systems/bibliomatics` (CLI with Poppler and qpdf) |
| Go | `go install github.com/blackwell-systems/bibliomatics/cmd/bibliomatics@latest` |

Manuscript checks also need the parser image: `docker pull ghcr.io/blackwell-systems/bibliomatics-parser` and pass it as `--parser-image`, or build it locally as in quickstart step 2. Every released binary is byte-identical to the one that passed the full verification suite. See [releases](docs/reference/releases.md).

## Adopt an existing book

Bibliomatics works with the tools you already have, so you can adopt it one stage at a time.

1. **Pin it.** Record the toolkit commit, for example in a lock file, and build the binary from that commit with the flags above. Pin the parser image and example toolchains too.
2. **Wrap it.** Call the binary from your own Makefile or scripts, so the routine path is one command for authors and CI. On macOS, set `BIBLIOMATICS_PARSER_TMPDIR` to a directory under your home or project.
3. **Start with structure.** Copy the [sample configuration](examples/quickstart/bookcheck.json) and run `check`. For an existing book, start from a reviewed baseline of current findings instead of disabling rules.
4. **Add examples.** Link printed listings to tagged source files and enable `check --run-examples`.
5. **Add knowledge.** Declare concept prerequisites and reconcile API coverage, as far as your book needs them. Run `lint` on each snapshot.
6. **Record claims and reviews.** Add technical claims as `pending` and run `document --claims --findings` before each commit. When a claim has been checked, record it with `claims promote`, preview with `--dry-run` first, and pass the snapshot so the claim is bound to the content it was verified against. Bind existing verified claims once with `claims bind` at the revision you state was verified; revisions are commit IDs of 7 to 64 lowercase hexadecimal characters. After edits, `claims status` and `reviews status` show which claims and reviews are stale. Give reviewed sections explicit anchors. See [editorial records](docs/guides/editorial-records.md).
7. **Seal and render.** Record a trusted verification plan, seal runs into receipts, and add PDF and print-index checks for the editions you build.

See the [adoption guide](docs/getting-started/adoption.md), [configuration reference](docs/reference/configuration.md) and [troubleshooting](docs/getting-started/troubleshooting.md).

## What a passing result means

- A passing check is evidence about the inputs supplied and the rules implemented. It is not proof of factual accuracy, complete API coverage, accessibility or approved layout.
- Checks that did not run are reported as `not-run`. Missing evidence never becomes a pass.
- A receipt records exact inputs and toolchain identity. If any of them changes, the receipt is stale until you verify again.
- Bibliomatics cannot judge whether an explanation is clear, whether a definition helps a beginner, or whether an example covers the failures readers actually hit. Those still need human review.
- Publication approval stays with the author and editor. Bibliomatics has no approval API.
- Example and renderer commands execute trusted code. Do not use Bibliomatics as a sandbox for untrusted projects.

## Writers and independent verifiers

Bibliomatics keeps writing and verification separable, whether the participants are people, CI or AI agents:

- **Verify an exact commit.** A writer integrates a change and names the commit to verify. A verifier checks it out in a clean worktree, builds the pinned toolkit and reproduces the same checks, so the result describes that commit, not a branch that has since moved.
- **Treat registry edits as transactions.** `claims promote`, `claims reopen` and `claims bind` accept `--dry-run`, which prints the change without writing. The real commands edit only the claims they target, write atomically and refuse the request when a row would become invalid or a dependency cannot be resolved.
- **Re-verify what changed.** Because claims and reviews are bound to section content, a correction makes only the sections it touched stale. Review effort follows the size of a change rather than the size of the book.
- **Keep approval human.** Bindings and review records state what was checked against which content. They do not promote, accept or approve anything.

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
- **Renderer driver:** a research preview proved only for Vivliostyle Viewer and Core 2.47.2 with Chrome for Testing 152.0.7977.75 or 159.0.8154.112. In `appearances` it also needs release mode and no `cli_args`; any other combination falls back to separate CLI renders, recorded as `driver_refused`, or fails with `--no-fallback`. Its PDFs match the CLI's in text, anchors and every page's raster, but not byte for byte. See [renderer maintenance](docs/guides/renderer-maintenance.md).
- **Appearances:** an appearance is derived from the shared layout only when it differs in paint. The default contract maps each primary color to exactly one other color. With the driver, `derive: "roles"` also accepts scoped custom properties, text-stroke and shadow colors, `color-mix()` in sRGB, `@page` and margin-box paint and `color-scheme`, but refuses system colors, `light-dark()`, other color spaces, relative colors, form controls and any difference that is not a paint value. A refused appearance is rendered separately. A role-derived PDF that prints a sentinel color is refused at render and at verify. See [several appearances from one layout](docs/guides/rendering.md#several-appearances-from-one-layout-preview).
- **Incremental units:** `units render` is a research preview, not accepted for real editions. `units check` refuses part boundaries that are not forced recto breaks, page-label resets and other changes to the page counter, undeclared running strings and counters, running elements, style elements, page-number content in undeclared forms and index anchors that are not section-local. `units render` also refuses a unit whose stylesheets would match the page-number markup it inserts differently. With appearances, any role refusal refuses the whole build. `units render` records the viewer and browser it used in its cache identity and manifest but does not check them against the driver's supported versions. See [incremental layout units](docs/guides/rendering.md#incremental-layout-units-contract-preview).
- **Render memory:** page layout uses a lot of memory. `render-cache --plan --workers`, `appearances` lanes and `units` browsers each default to 1, and `units render` runs two tabs in that browser unless `workers` says otherwise. Memory-aware admission applies only to plan classes marked `memory_sensitive` (or `render.memory_sensitive` in a units configuration) and fails a stage when the host's memory pressure cannot be read. See [batch plans](docs/guides/rendering.md#trusted-batch-plans-candidate).
- **Linux-only operator features:** controlled parser jobs, and the optional persistence providers they use, are experimental and Linux-only. Normal verification does not need them.

## Project status

**Pre-release.** No stable release has been published.

| Tier | Includes |
| --- | --- |
| Accepted core | Native CLI, semantic checks, example execution, concepts, coverage, indexes, PDF checks, receipts and quality reports; CI-verified on public fixtures |
| Previews | Studio and the read-only MCP adapter |
| Experimental | Controlled Linux parser jobs, durable job persistence (SQLite, PostgreSQL, AWS) and internal evidence-bound authoring; not needed for normal use |
| Experimental: large-publication rendering | `render-cache --plan` scheduling (candidate), `appearances` (preview), the renderer driver and `derive: "roles"` (research previews) and `units render` (research preview, not accepted for real editions); verified only on synthetic fixtures, with a licensing review pending before any release that includes them |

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

## License

[Apache License, Version 2.0](LICENSE). Public examples and tests use self-contained synthetic manuscripts.
