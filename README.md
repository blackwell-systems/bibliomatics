# Bibliomatics

**Agent-native publication engineering.**

[![Release rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/blackwell-systems/technical-book-toolkit/actions/workflows/release.yml)
![Go standard library](https://img.shields.io/badge/core-Go%20standard%20library-00ADD8?logo=go&logoColor=white)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
![Status](https://img.shields.io/badge/status-pre--release-lightgrey)

Software has compilers, test suites, dependency graphs, static analysis, coverage reports, reproducible builds, and continuous integration. Technical publications deserve the same engineering discipline.

A technical book is more than a collection of prose. It is a complex artifact containing executable programs, structured knowledge, interdependent concepts, technical claims, references, and generated outputs.

Bibliomatics brings software engineering practices to the development and maintenance of technical publications. It provides a native Go foundation for manuscript analysis, executable examples, concept dependency graphs, API coverage, editorial evidence, rendering verification, and reproducible publication workflows. Authors, CI pipelines, a visual workbench, and AI agents can inspect the same structured verification evidence.

**Build technical publications with the same engineering discipline as software.**

Bibliomatics is the new project name. This development checkout still uses the `booktool` executable and `technical-book-toolkit` repository and Go module paths until the coordinated pre-release [name migration](docs/name-migration.md) is completed. Commands below reflect the actual current executable.

[Quickstart](#quickstart) · [Adopt an existing manuscript](docs/adoption.md) · [Public publishing example](examples/acceptance/README.md) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md)

## The problem

Conventional publishing tools primarily transform source documents into formatted outputs. Formatting and rendering are necessary, but a successful render does not establish that a program still runs, a prerequisite is introduced before use, a reference resolves, or a changed API has been reviewed.

These are engineering obligations that recur throughout the lifetime of a publication. They should be represented explicitly, tested repeatedly, and supported by evidence rather than reconstructed by hand before every edition.

AI-assisted development makes this need more acute. An agent can change prose and examples rapidly, but generating a plausible change is not the same as verifying its consequences. Authors and agents need a common, inspectable model of a publication and its verification state.

## Core principles

- **Determinism:** use explicit inputs, bounded operations, stable identifiers, and reproducible analysis where supported.
- **Evidence:** record what was actually checked, which inputs and artifacts it covered, and whether it remains current.
- **Reproducibility:** bind dependencies, edition configuration, and toolchain identity; verify independently generated outputs when required.
- **Correctness within declared scope:** expose failures, coverage gaps, unsupported cases, and checks that did not run. Never turn missing evidence into a passing result.
- **Human authority:** automated verification supports review; it does not establish factual truth or authorize publication. Inspection, execution, editing, and approval have distinct authority boundaries.

## The publication engineering model

| Software engineering practice | Publication engineering counterpart |
| --- | --- |
| Compilation and static analysis | Parser-backed semantic manuscript validation |
| Unit and integration testing | Executable examples, expected output, and publication pipeline tests |
| Dependency analysis | Includes, assets, cross-references, and affected publication entries |
| Type and interface contracts | Explicit concept, editorial, and API inventory registries |
| Coverage analysis | Reconciliation of declared API scope with reviewed manuscript evidence |
| Build artifacts and provenance | Input-bound verification receipts and generated outputs |
| Regression testing | PDF content, destination, index, and raster comparison |
| Continuous integration | Repeatable verification, quality reporting, and release gates |
| Code review and release approval | Author and editor review of recorded evidence |

```mermaid
flowchart TD
    A[Manuscript and source examples] --> B[Semantic document model]
    B --> C[Structure and references]
    B --> D[Concept dependencies]
    B --> E[API coverage and editorial evidence]
    A --> F[Executable examples]
    C --> G[Verification reports]
    D --> G
    E --> G
    F --> G
    A --> H[External rendering pipeline]
    H --> I[PDF and index verification]
    I --> G
    G --> J[Run receipt and quality summary]
    J --> K[CLI, Studio and read-only MCP]
    J --> L[Human review and release decision]
    K -. future agent-assisted proposals .-> M[Review and controlled application]
    M -. planned transactional authoring .-> A
    L -->|revise| A
```

The solid paths represent available or verified preview workflows. Dashed paths show planned agent-assisted authoring; they are not current execution or editing capabilities.

## Platform architecture

The core is a native Go application with no third-party Go module dependencies. Its shared inspection service provides the same typed evidence model to the CLI, Booktool Studio, and optional MCP adapter.

```mermaid
flowchart TD
    CLI[CLI and CI] --> S[Shared inspection services]
    UI[Local Studio preview] --> S
    MCP[Read-only MCP preview] --> S
    S --> R[Receipt-bound reports and snapshots]
    CLI --> V[Explicit trusted verification]
    W[Publication workspace] --> V
    T[Selected parser, runtimes and renderer] --> V
    V --> R
    O[Linux operator CLI preview] --> J[Durable restricted parser manager]
    J --> P[Isolated parser]
    MCP -. planned execution authority .-> J
    UI -. planned execution authority .-> J
```

The Go core embeds Asciidoctor integration resources and print-index CSS. AsciiDoc is the implemented manuscript format; the semantic document model is format-neutral. Parsing, example execution, rendering, and PDF inspection use the appropriate external tools. The optional MCP adapter uses the official Go SDK in a separate module.

[Architecture and trust boundaries](docs/architecture.md) · [Shared services](docs/shared-services.md) · [Security](docs/security.md)

## Capabilities

| Subsystem | Available functionality |
| --- | --- |
| Semantic manuscript analysis | Parser-authoritative structure, includes, anchors, listings, assets, cross-references, edition attributes, and bounded source provenance |
| Executable examples | Tagged source, registered trusted commands, timeouts, bounded output, expected exit status, golden stdout, and runtime version checks |
| Structured knowledge | Explicit concept definitions, prerequisites, topological layers, graph export, and ordering diagnostics |
| Editorial evidence and coverage | Claim/evidence registries, review findings, versioned API inventories, coverage dispositions, explicit exclusions, and release-mode checks |
| Publication pipelines | Transitive dependencies, affected-entry reporting, content-addressed render caching, glossary and reference indexes |
| Rendered artifact verification | PDF preflight, internal links, numeric print-index reconciliation, edition comparison, raster regression, and exact-byte comparison |
| Verification evidence | Run receipts, freshness checks, deterministic diagnostics, policy profiles, and JSON/HTML quality summaries |
| Application interfaces | Native CLI, read-only Studio and MCP previews, and a restricted Linux operator parser-job preview |

The implementation language is independent of the language taught by a publication. Registered examples can use Go, Python, Node.js, Cargo/Rust, or other trusted argv-based commands. The installed Go export-data inventory provider is one implementation of the generic API inventory contract, not a restriction on the subject of a book.

[CLI reference](docs/cli.md) · [Concept graphs](docs/concepts.md) · [Inventory and coverage](docs/inventory.md) · [PDF verification](docs/pdf-verification.md)

## Agent-native publication workflows

The toolkit is infrastructure for agents, not an agent runtime or model host. Agents should consume the same structured publication evidence as humans and CI rather than infer verification status from raw prose.

The optional MCP adapter currently provides bounded, read-only inspection of an explicitly configured workspace: manuscript sections, search, concept relationships, API coverage, dependencies, diagnostics, editorial findings, evidence freshness, and readiness.

A controlled Linux parser-job manager provides durable job identity, idempotent admission, immutable input staging, bounded execution, cancellation, artifact persistence, and fail-closed recovery. Its public operator interface is a single-slot foreground preview. Internal parallel parser tests and kernel resource-envelope tests do not establish unrestricted agent execution.

Future work includes explicitly authorized execution requests through MCP and Studio, coordinated parallel operations, structured workflow orchestration, transactional manuscript proposals, review, and agent evaluations. Agents do not inherit execution or publication authority from read access.

[MCP adapter](mcp/README.md) · [Agent roadmap](docs/agent-roadmap.md) · [Controlled verification](docs/controlled-verification.md) · [Parallel execution](docs/parallel-execution.md)

## Booktool Studio

Studio is an embedded, local, read-only browser workbench for inspecting a publication's recorded state. It provides section navigation and search, concept and dependency relationships, API coverage, diagnostics, editorial evidence, readiness, and receipt-bound rendered page previews.

It uses the same shared inspection contracts as the CLI and MCP. It neither reruns verification silently nor serves arbitrary workspace files.

[Launch Studio](docs/studio.md) · [Inspection quickstart](docs/inspection-quickstart.md) · [Studio roadmap](docs/studio-roadmap.md)

The public publishing acceptance workflow captures real Studio browser screenshots as CI artifacts. See the [Studio acceptance record](docs/studio-acceptance.md) for recorded verification; the visual workbench is a development preview, not a released desktop application.

## Example workflow

Consider a technical publication with multiple chapters, executable examples, concept prerequisites, and light and dark editions.

1. Change a source listing and the section that explains it.
2. Discover affected manuscript entries and validate the semantic document model.
3. Execute registered examples and reconcile API and concept coverage.
4. Generate indexes and render the affected editions with the selected external renderer.
5. Verify PDF links, printed index references, edition consistency, and visual regressions.
6. Seal the results in a verification receipt and inspect quality and readiness in the CLI or Studio.
7. Review the evidence and decide whether the change or publication is ready.

The [public publishing example](examples/acceptance/README.md) demonstrates an actual multi-chapter workflow, including light/dark PDFs, repeat-build comparisons, and deliberately failing verification cases.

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

## Project status

**Pre-release.** Technical acceptance of a subsystem is not release approval.

| Area | Status |
| --- | --- |
| Native core and shared inspection | Technically accepted; CI-verified public fixtures |
| Read-only MCP | Verified development preview; named-client and redistribution review remain |
| Studio | Verified read-only development preview; wider browser/accessibility review remains |
| Controlled parser operations | Verified restricted Linux operator preview |
| Coordinated parallel execution | Internal implementation and runtime evidence; physical storage, supervisor and public transport gates remain |
| Agent-controlled execution and transactional authoring | Planned |
| Native renderer, desktop application | Native rendering is not provided; desktop shell is planned/optional |
| Stable release | Not yet published |

A successful automated check is evidence about supplied inputs and implemented rules, not proof of factual accuracy, complete API coverage, accessibility, or author-approved layout. Example and renderer commands execute trusted code. Do not use this toolkit as a sandbox for untrusted projects. The restricted parser backend has a separate, explicitly bounded trust model.

See the [roadmap](ROADMAP.md), [core acceptance](docs/core-acceptance.md), [release policy](docs/releases.md), and [security boundaries](docs/security.md) for exact scope and outstanding gates.

## Documentation

| Start here | Purpose |
| --- | --- |
| [Documentation home](docs/README.md) | Find the right learning or integration path |
| [Quickstart](docs/quickstart.md) | First verified manuscript and executable example |
| [Adoption guide](docs/adoption.md) | Introduce checks incrementally to an existing publication |
| [Public publishing example](examples/acceptance/README.md) | Complete rendered publication pipeline |
| [CLI reference](docs/cli.md) and [configuration](docs/configuration.md) | Commands, policies, registries, inputs and outputs |
| [Evidence integrity](docs/evidence.md) and [quality reports](docs/quality.md) | Receipts, freshness, and verification summaries |
| [Architecture](docs/architecture.md) and [document model](docs/document-model.md) | Implementation and integration contracts |
| [MCP](mcp/README.md) and [Studio](docs/studio.md) | Agent and visual inspection interfaces |
| [Roadmap](ROADMAP.md) and [handoff](HANDOFF.md) | Acceptance evidence and development checkpoints |
| [Contributing](CONTRIBUTING.md) and [troubleshooting](docs/troubleshooting.md) | Development, adoption, and recovery |

## License

Technical Book Toolkit is independent of any particular publication, author, publisher, or rendering pipeline. Its public examples and tests use self-contained synthetic manuscripts.

Open source under the [Apache License, Version 2.0](LICENSE).
