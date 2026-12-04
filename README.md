<h1 align="center">
  <img src="assets/branding/bibliomatics.png" alt="Bibliomatics" width="780">
</h1>


**Agent-native publication engineering.**

[![Release rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/blackwell-systems/bibliomatics/actions/workflows/release.yml)
![Go standard library](https://img.shields.io/badge/core-Go%20standard%20library-00ADD8?logo=go&logoColor=white)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
![Status](https://img.shields.io/badge/status-pre--release-lightgrey)

**Build technical publications with the same engineering discipline as software.**

Bibliomatics is an open-source publication engineering toolkit for authors, engineering teams, CI pipelines, and AI agents. It treats a technical publication as a structured, versioned artifact with executable examples, dependencies, concepts, API coverage, editorial evidence, and rendered outputs.

Validate manuscripts, test source examples, inspect concept relationships, reconcile coverage, and verify rendered editions through a native Go CLI. Authors and agents can inspect the same receipt-bound evidence through the CLI, Bibliomatics Studio, and the optional MCP adapter.

The core has no third-party Go module dependencies. Bibliomatics is independent of the language taught, publisher, and external rendering pipeline; AsciiDoc is the currently implemented manuscript format.

[Quickstart](#quickstart) · [Adopt an existing manuscript](docs/adoption.md) · [Public publishing example](examples/acceptance/README.md) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md)

## Bibliomatics in action

The [public publishing example](examples/acceptance/README.md) demonstrates a multi-chapter technical publication with executable examples, light and dark PDFs, numeric print indexes and deliberately failing checks. See [actual Studio captures and reproducible demonstrations](docs/demonstrations.md). For a smaller first run, use the quickstart below. You can inspect a sealed run in the CLI, [Studio](docs/studio.md), or [MCP](mcp/README.md) without rerunning its verification.

## Quickstart

Build from a reviewed source checkout using the Go 1.27.4 toolchain used by CI. See [installation and compatibility](docs/installation.md) for capability-specific requirements and platform limits. The project is pre-release; pin an immutable commit for reproducible adoption.

```bash
git clone https://github.com/blackwell-systems/bibliomatics.git
cd bibliomatics

mkdir -p build
go build -o build/bibliomatics ./cmd/bibliomatics
./build/bibliomatics --help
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
./build/bibliomatics check \
  --root examples/quickstart \
  --run-examples --release \
  --report build/quickstart/diagnostics.json
```

The check follows source includes, verifies cross-references and explicit concept declarations, executes the example and compares its output. It returns a nonzero exit code on blocking findings.

Generate a standalone HTML and JSON quality summary:

```bash
./build/bibliomatics quality \
  --build-dir build/quickstart \
  --json build/quickstart/quality.json \
  --html build/quickstart/quality.html
```

Open `build/quickstart/quality.html` in a browser. Only the checks actually represented by supplied reports are shown as completed; other stages remain `not-run`.

Continue with [real Asciidoctor parsing, generated indexes and a deliberate failure](docs/quickstart.md). The quickstart is exercised by CI.

## Why publication engineering?

A successful render establishes that a document can be formatted. It does not establish that examples still execute, prerequisite concepts appear in the right order, references resolve, or changed APIs have been reviewed.

Bibliomatics makes these obligations explicit and repeatable. A manuscript change can be evaluated against its dependencies, declared coverage, executable examples, and recorded verification evidence. The same model supports human review and AI-assisted development without treating generated prose or a passing check as publication approval.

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
    K --> M[Author or agent in ordinary editor]
    M --> N[Git branch and review]
    N -->|revise and verify| A
    L -->|revise| A
```

Bibliomatics provides verification and inspection; ordinary editors and Git own changes, version history, review, integration and rollback. No Bibliomatics write or approval API is required.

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
| Application interfaces | Native CLI, Studio and read-only MCP previews; optional restricted Linux parser-job supervision |

The implementation language is independent of the language taught by a publication. Registered examples can use Go, Python, Node.js, Cargo/Rust, or other trusted argv-based commands. The installed Go export-data inventory provider is one implementation of the generic API inventory contract, not a restriction on the subject of a book.

[CLI reference](docs/cli.md) · [Native command discovery and completion](docs/cli-roadmap.md) · [Concept graphs](docs/concepts.md) · [Inventory and coverage](docs/inventory.md) · [PDF verification](docs/pdf-verification.md)

## Agent-native publication workflows

The toolkit is infrastructure for agents, not an agent runtime or model host. Agents should consume the same structured publication evidence as humans and CI rather than infer verification status from raw prose.

The optional MCP adapter currently provides bounded, read-only inspection of an explicitly configured workspace: manuscript sections, search, concept relationships, API coverage, dependencies, diagnostics, editorial findings, evidence freshness, and readiness.

The [controlled Linux parser-job manager](docs/operator-jobs.md) supports Docker (default) and [explicit rootless Podman](docs/podman-operator-setup.md) for the verified single-slot foreground preview. It provides durable job identity, idempotent admission, immutable input staging, bounded execution, cancellation, artifact persistence, and fail-closed recovery. Its public operator interface is a single-slot foreground preview. Internal parallel parser tests and kernel resource-envelope tests do not establish unrestricted agent execution.

Use the [agent workflow contracts](docs/agent-workflows.md) with an ordinary editor and Git branch or worktree. Verify the candidate in CI, inspect current evidence, and review the diff using existing review tools. Internal experimental A4 proposals, staging and evidence-bound reviews are retained; ordinary Git/editor workflows remain the supported source lifecycle. No public A4 write or approval interface. Future work prioritizes real publication adoption, named MCP clients and independent agent evaluations. Advanced execution and persistence profiles are experimental and not prerequisites for normal verification. Agents do not inherit execution or publication authority from read access.

[MCP adapter](mcp/README.md) · [Agent roadmap](docs/agent-roadmap.md) · [Controlled verification](docs/controlled-verification.md) · [Parallel execution](docs/parallel-execution.md)

## Bibliomatics Studio

Studio is an embedded, local browser workbench (read-only by default) for inspecting a publication's recorded state. It provides section navigation and search, concept and dependency relationships, API coverage, diagnostics, editorial evidence, readiness, and receipt-bound rendered page previews.

It uses the same shared inspection contracts as the CLI and MCP. It neither reruns verification silently nor serves arbitrary workspace files. Optional, explicitly authorized Linux/Docker/filesystem parser supervision uses a separate credential; it is not a general execution or authoring environment.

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

## Platform architecture

The core is a native Go application with no third-party Go module dependencies. The separately built [SQLite operator preview](storage/sqlite/CLI-PREVIEW.md) and optional [PostgreSQL operator preview](storage/postgres/CLI-PREVIEW.md) isolate external dependencies. See [persistence overview](docs/persistence-overview.md) for exact scope. Its shared inspection service provides the same typed evidence model to the CLI, Bibliomatics Studio, and optional MCP adapter.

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
    J --> P[Docker or explicit rootless Podman]
    J --> D[Durable filesystem state and immutable results]
    MCP -. planned execution authority .-> J
    UI -. planned execution authority .-> J
```

The Go core embeds Asciidoctor integration resources and print-index CSS. AsciiDoc is the implemented manuscript format; the semantic document model is format-neutral. Parsing, example execution, rendering, and PDF inspection use the appropriate external tools. The optional MCP adapter uses the official Go SDK in a separate module.

[Architecture and trust boundaries](docs/architecture.md) · [Shared services](docs/shared-services.md) · [Security](docs/security.md)

## Project status

**Pre-release.** Technical acceptance of a subsystem is not release approval.

| Area | Status |
| --- | --- |
| Native core and shared inspection | Technically accepted; CI-verified public fixtures |
| Read-only MCP | Verified development preview; named-client and redistribution review remain |
| Studio | Verified read-only development preview; wider browser/accessibility review remains |
| Controlled parser operations | Verified Linux single-slot foreground preview: Docker default, explicit rootless Podman |
| Coordinated parallel execution | Internal two-slot runtime and combined resource-envelope acceptance; public scheduling and whole-host guarantees remain gated |
| Durable persistence | Filesystem default; experimental SQLite jobs-only executable and experimental PostgreSQL jobs-only executable and local-owner integration accepted; AWS transport contracts only; no distributed ownership |
| Evidence-bound authoring | Internal experimental; public authority not enabled |
| Native renderer, desktop application | Native rendering is not provided; desktop shell is planned/optional |
| Stable release | Not yet published |

A successful automated check is evidence about supplied inputs and implemented rules, not proof of factual accuracy, complete API coverage, accessibility, or author-approved layout. Example and renderer commands execute trusted code. Do not use this toolkit as a sandbox for untrusted projects. The restricted parser backend has a separate, explicitly bounded trust model.

See the [roadmap](ROADMAP.md), [core acceptance](docs/core-acceptance.md), [release policy](docs/releases.md), and [security boundaries](docs/security.md) for exact scope and outstanding gates.

## Documentation

| Start here | Purpose |
| --- | --- |
| [Documentation home](docs/README.md) | Find the right learning or integration path |
| [Installation](docs/installation.md) | Toolchain and environment requirements by capability |
| [Quickstart](docs/quickstart.md) | First verified manuscript and executable example |
| [Adoption guide](docs/adoption.md) | Introduce checks incrementally to an existing publication |
| [Public publishing example](examples/acceptance/README.md) | Complete rendered publication pipeline |
| [CLI reference](docs/cli.md) and [configuration](docs/configuration.md) | Commands, policies, registries, inputs and outputs |
| [Evidence integrity](docs/evidence.md) and [quality reports](docs/quality.md) | Receipts, freshness, and verification summaries |
| [Glossary](docs/glossary.md) | Publication engineering terminology |
| [Architecture](docs/architecture.md) and [document model](docs/document-model.md) | Implementation and integration contracts |
| [Operator jobs](docs/operator-jobs.md), [Podman setup](docs/podman-operator-setup.md), and [persistence roadmap](docs/persistence-roadmap.md) | Controlled execution, host requirements and durable storage |
| [MCP](mcp/README.md) and [Studio](docs/studio.md) | Agent and visual inspection interfaces |
| [Roadmap](ROADMAP.md) and [handoff](HANDOFF.md) | Acceptance evidence and development checkpoints |
| [Contributing](CONTRIBUTING.md) and [troubleshooting](docs/troubleshooting.md) | Development, adoption, and recovery |

## License

Bibliomatics is independent of any particular publication, author, publisher, or rendering pipeline. Its public examples and tests use self-contained synthetic manuscripts.

Open source under the [Apache License, Version 2.0](LICENSE).
