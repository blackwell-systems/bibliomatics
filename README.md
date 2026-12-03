# Technical Book Toolkit

**Build technical books with the same engineering discipline as software.**

[![Release rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/blackwell-systems/technical-book-toolkit/actions/workflows/release.yml)
![Go standard library](https://img.shields.io/badge/Go-standard%20library-00ADD8?logo=go&logoColor=white)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
![Status](https://img.shields.io/badge/status-pre--release-lightgrey)

Technical Book Toolkit (**`booktool`**) is a native Go command-line application for maintaining technical publications as code. It connects manuscript structure, executable examples, editorial evidence, indexes, and rendering verification in a single, auditable workflow.

A book is more than a collection of prose files. Its code must run, references must resolve, prerequisites must appear in the right order, API coverage must be accounted for, and changes must not silently damage the rendered publication. The toolkit makes those obligations explicit and machine-checkable.

**[Start here](docs/README.md) · [Quickstart](#quickstart) · [Adopt an existing book](docs/adoption.md) · [Architecture](#architecture) · [Roadmap](ROADMAP.md)**

## Start here

- **Writing a book?** Run the [small example](docs/quickstart.md), then adapt its configuration to your own AsciiDoc manuscript.
- **Building a publishing pipeline?** Follow the [adoption guide](docs/adoption.md) and [real publishing example](examples/acceptance/README.md).
- **Inspecting existing verification evidence?** Try the [read-only inspection quickstart](docs/inspection-quickstart.md). No renderer is needed for this example.
- **Contributing or integrating agents?** Read [architecture](docs/architecture.md), [contributing](CONTRIBUTING.md) and the [MCP roadmap](docs/agent-roadmap.md). The optional [MCP adapter](mcp/README.md) and [Studio workbench](docs/studio.md) are verified read-only development previews. The [controlled parser operation manager](docs/controlled-verification.md) has passed internal Linux execution and recovery tests; the Linux [operator CLI](docs/operator-jobs.md) is a verified preview. None is released.

## Why booktool?

| Publishing problem | Engineering approach |
| --- | --- |
| Printed code drifts from working examples | Include tagged source files; execute registered examples against expected output. |
| References and definitions break during editing | Validate anchors, cross-references, concept prerequisites and registries. |
| Editorial requirements are scattered across notes | Track claims, evidence, review findings and explicit coverage dispositions in versioned data. |
| A small change triggers expensive rendering | Discover declared dependencies and cache render outputs by input content and toolchain identity. |
| Layout regressions escape review | Compare rasterized PDF pages against approved baselines. |
| Indexes become stale | Generate glossary and reference indexes from editorial metadata; use actual paged-media anchor targets for print indexes. |
| A passing build hides unfinished work | Aggregate supplied evidence, expose missing stages and distinguish verification from approval. |

## Architecture

The available native CLI and shared services have zero third-party Go module dependencies. Adapters reuse the same read-only service; the optional MCP executable uses the official Go SDK in an isolated module.

```mermaid
flowchart TD
    CLI[Booktool CLI: available] --> S[Shared inspection service: available]
    MCP[Optional MCP SDK adapter: preview] --> S
    UI[Local Studio: preview] --> S
    S --> R[Current receipt and sealed reports]
    CLI --> V[Explicit trusted verification]
    B[Book workspace] --> V
    T[Selected parser, runtimes, renderer] --> V
    V --> R
    R --> H[Human review and release decision]
```

Solid arrows show implemented and integration-tested paths; preview status does not imply public release or all-client support. Verification is explicit; inspection does not execute the parser, examples or renderer.

Asciidoctor's native Ruby extensions and print-index CSS are embedded in the binary. They are extracted only when needed. External language runtimes and rendering tools are selected by the consumer; a Python environment is not required to run the core toolkit.

[Architecture and trust boundaries →](docs/architecture.md) · [Parser-backed validation →](docs/parser-validation.md)

## Quickstart

Build from a reviewed source checkout using the Go 1.27.4 toolchain used by CI. The project is pre-release; pin an immutable commit for reproducible adoption.

```bash
git clone https://github.com/blackwell-systems/technical-book-toolkit.git
cd technical-book-toolkit

mkdir -p build
go build -o build/booktool ./cmd/booktool
./build/booktool --help
```

Prepare the local parser image (Docker is required for manuscript checks):

```bash
docker build -t booktool-parser:local - <<'DOCKERFILE'
FROM ruby:3.3-slim
RUN gem install asciidoctor -v 2.0.23 --no-document
DOCKERFILE
```

Run the included [minimal technical book](examples/quickstart/). It contains a manuscript, a tagged Go listing, a golden output file and editorial registries.

```bash
./build/booktool check \
  --root examples/quickstart \
  --run-examples --release \
  --report build/quickstart/diagnostics.json
```

The check follows source includes, verifies cross-references and explicit concept declarations, executes the example and compares its output. It returns a nonzero exit code on blocking findings.

Generate a standalone HTML and JSON quality summary:

```bash
./build/booktool quality \
  --build-dir build/quickstart \
  --json build/quickstart/quality.json \
  --html build/quickstart/quality.html
```

Open `build/quickstart/quality.html` in a browser. Only the checks actually represented by supplied reports are shown as completed; other stages remain `not-run`.

Continue with [real Asciidoctor parsing, generated indexes and a deliberate failure](docs/quickstart.md). The quickstart is exercised by CI.

## Capabilities

| Area | What is implemented |
| --- | --- |
| Manuscript verification | Parser-authoritative structure, active includes, effective listings, local image inputs and semantic reference checks. |
| Executable examples | Go, Python, Node.js, Cargo/Rust and arbitrary trusted argv commands; optional runtime version checks, timeouts, bounded output, expected exit codes and golden stdout. |
| Editorial verification | Explicit concept graphs, prerequisite-first ordering, claim/evidence records, review findings and release-mode checks. |
| API inventory | Language-neutral declarations, version-bound review fingerprints, coverage reconciliation, explicit exclusions and an installed Go standard-library export-data provider. |
| Policies | Strict by default; standard and compatibility profiles, rule severities, deterministic fingerprints and count-aware debt ratchets. |
| Parsed document model | Versioned format-neutral JSON, actual consumed includes, parser-registered anchors, nested document traversal, semantic inline events with block attribution, include-directive provenance, edition attributes and parser diagnostics. |
| Indexing | Curated glossary, subject, package and API indexes; inline print-index markers and paged-media CSS. |
| Incremental builds | Transitive document dependencies, missing optional inputs, affected-entry reporting and content-addressed render caching. |
| PDF preflight | Page count, named-destination page expectations, extracted text and word geometry, optional font embedding, explicit Unicode maps, internal-link annotation checks and numeric print-index reconciliation. |
| Edition and repeat-build comparison | Per-page extracted text, dimensions and named destinations, or strict SHA-256 byte identity. |
| Visual verification | PDF page count, dimensions and per-pixel RGB change fractions via Poppler. |
| Evidence integrity | Run receipts bind declared inputs and generated artifacts; bound summaries reject stale evidence. |
| Read-only inspection | Receipt-bound overview, section navigation and search, diagnostics, concepts, API coverage, dependencies and impact, editorial registries and readiness. |
| Quality reporting | JSON and standalone HTML reports that preserve missing and incomplete verification stages. |
| Isolated audits | Read-only Docker inspection of trusted, prepared manuscript checkouts with network disabled and image pulling prohibited. |

## Command reference

| Command | Purpose |
| --- | --- |
| `booktool check` | Validate the manuscript, editorial registries and registered examples. |
| `booktool parse` | Extract a semantic document snapshot using isolated Asciidoctor. |
| `booktool document` | Validate parser output and registry anchors; report consumed include paths. |
| `booktool dependencies` | Discover declared inputs for a standalone manuscript entry. |
| `booktool concepts` | Analyze concept prerequisites and export JSON/Graphviz graphs. |
| `booktool inventory` | Validate an API inventory or generate one for explicit Go standard packages. |
| `booktool coverage` | Reconcile inventory declarations with editorial evidence and enforce release completeness. |
| `booktool index` | Generate curated JSON and AsciiDoc reference indexes. |
| `booktool serve` | Launch the local read-only Studio workbench (development preview). |
| `booktool jobs` | Explicit Linux-only operator parser jobs, durable state and result inspection (verified preview). |
| `booktool inspect` | Inspect current evidence, manuscript sections, reports, dependency impact and readiness. |
| `booktool evidence` | Run trusted verification plans and recheck recorded input/artifact identity. |
| `booktool quality` | Consolidate verification reports into JSON and HTML. |
| `booktool render-cache` | Execute a trusted render command with content-addressed caching. |
| `booktool pdf-verify` | Verify declared PDF page, font, text and destination expectations. |
| `booktool pdf-compare` | Compare theme content or exact bytes of two independent PDF artifacts. |
| `booktool visual` | Compare two PDFs using page rasterization. |
| `booktool audit` | Inspect a disposable checkout using an isolated Asciidoctor container. |
| `booktool assets` | Extract embedded Ruby extensions and CSS into a new directory. |

Run `booktool <command> --help` for command-specific flags. See the [CLI guide](docs/cli.md) for examples, inputs, outputs and exit status.

## Built for technical publications, not just Go books

The implementation language and the language taught by a book are independent. The toolkit can execute examples in multiple languages, and the generic command adapter integrates trusted compilers, test runners and other tools. The document model is format-neutral, although AsciiDoc is the currently implemented manuscript integration.

The toolkit is independent of any particular book, authoring project, publisher or rendering pipeline. Its public examples and integration tests use self-contained synthetic manuscripts. Authors can adopt individual commands or combine them into a publication workflow suited to their own requirements.

## Documentation

| Guide | Start here for |
| --- | --- |
| [Public publishing example](examples/acceptance/README.md) | Real multi-chapter light/dark PDF rendering, index checks and repeat-build verification |
| [Core acceptance](docs/core-acceptance.md) | Current acceptance evidence, scope and maintainer gates |
| [A0 acceptance](docs/a0-acceptance.md) | Verified shared-service contract and adapter security gates |
| [Evidence integrity](docs/evidence.md) | Trusted verification receipts and freshness checks |
| [Documentation home](docs/README.md) | Choose a learning or integration path |
| [Quickstart](docs/quickstart.md) | A complete, reproducible first verification run |
| [Inspection quickstart](docs/inspection-quickstart.md) | Create and inspect a small sealed run without PDF rendering |
| [Adoption guide](docs/adoption.md) | Integrate an existing manuscript incrementally |
| [Troubleshooting](docs/troubleshooting.md) | Common failures and safe recovery |
| [CLI reference](docs/cli.md) | Commands, flags, report files and failure behavior |
| [Configuration](docs/configuration.md) | Book configuration and editorial registries |
| [Parser-backed validation](docs/parser-validation.md) | Edition-aware checks, dependencies and editorial metadata |
| [Enforcement policies](docs/policies.md) | Severity profiles, release checks and debt ratchets |
| [Concept graphs](docs/concepts.md) | Prerequisite ordering and explicit definitions/uses |
| [API inventory and coverage](docs/inventory.md) | Declaration providers, evidence fingerprints and release reconciliation |
| [Language adapters](docs/adapters.md) | Runnable examples and runtime requirements |
| [Document model](docs/document-model.md) | Parser integration and structural contract |
| [Indexes and quality reports](docs/quality.md) | Generated references and verification summaries |
| [Print indexing](docs/print-index.md) | Inline markers, actual printed page references |
| [PDF preflight](docs/pdf-verification.md) | Rendered artifact checks and limitations |
| [Rendering](docs/rendering.md) | Dependency-aware caching and PDF comparisons |
| [Isolated audits](docs/legacy-audit.md) | Non-destructive assessment of existing books |
| [Architecture](docs/architecture.md) | Subsystems, boundaries and repository layout |
| [MCP adapter (development)](mcp/README.md) | Source build, operator configuration, current limits |
| [MCP roadmap](docs/agent-roadmap.md) | Agent integration milestones and acceptance gates |
| [Controlled verification](docs/controlled-verification.md) | Verified internal Linux parser, durable jobs, recovery and remaining interface gates |
| [Application services](docs/services.md) | Verified read-only shared service foundation (A0) |
| [Studio roadmap](docs/studio-roadmap.md) | Local web workbench, optional desktop shell and agent supervision |
| [Releases](docs/releases.md) | Immutable pins, native binaries and release procedure |

## Project status and boundaries

**Pre-release.** The native core, public quickstart, isolated parser integration and bounded public publishing pipeline are verified by CI. Manuscript validation and dependency discovery use Asciidoctor exclusively. Complete inline/source provenance, custom reference mappings, additional language-specific inventory providers, additional PDF link/action and layout verification, and representative adoption audits remain in development. The technical core and fixed-workspace A0 shared inspection layer have passed integrated CI. A1 (23 read-only MCP tools) and G0/G1 (Studio inspection, dependency navigation and sealed PDF page previews) are verified development previews. A2.0–A2.2 have passed the internal parser-only operation, isolation, durable state, artifact and actual manager-crash recovery tests. The Linux operator jobs CLI is a verified single-slot foreground preview; MCP and Studio remain read-only. [Coordinated parallel execution](docs/parallel-execution.md) is an explicit upcoming milestone. Named MCP client tests, redistribution review, broader browser accessibility/performance and daemon-outage recovery remain outstanding. The optional desktop application is planned. The existing standalone HTML quality dashboard is not an interactive management application.

A successful automated check is evidence about supplied inputs and implemented rules, not proof of factual accuracy, complete API coverage, accessibility or author-approved layout. Example and renderer commands execute trusted code; do not use the toolkit as a sandbox for untrusted projects.

The toolkit is open source under the [Apache License, Version 2.0](LICENSE). No stable release has been tagged. See [release policy](docs/releases.md) and [contributing](CONTRIBUTING.md).

See [trust and safety boundaries](docs/security.md) before executing registered examples or verification plans. Agent-facing execution remains a later milestone.
