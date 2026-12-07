# Publication engineering

A successful render establishes that a document can be formatted. It does not establish that examples still execute, prerequisite concepts appear in the right order, references resolve, or changed APIs have been reviewed.

Bibliomatics makes these obligations explicit and repeatable. A manuscript change can be evaluated against its dependencies, declared coverage, executable examples, and recorded verification evidence. The same model supports human review and AI-assisted development without treating generated prose or a passing check as publication approval.

## Where it came from

Bibliomatics was built while writing technical books, most recently a Go standard library reference of roughly 1,500 to 2,000 pages that readers both study in order and consult out of order. Each pressure from that work became an explicit mechanism:

| Authoring pressure | Mechanism |
| --- | --- |
| Chapters assume knowledge introduced elsewhere | Concept definitions with declared prerequisites, checked against manuscript order |
| Chapters are written out of order | Planned destinations, so references to unwritten sections are distinguished from mistakes |
| A topic is referenced from many chapters | Stable section anchors that references resolve against |
| Examples drift from the code they show | Registered executable examples with tagged includes and expected output |
| APIs change between versions | Versioned inventories with declaration fingerprints |
| Review findings get lost | Claim and finding records with explicit status |
| Layout changes move pages | Stable destinations; print index entries generated from source markers, with renderer-computed page numbers checked against the PDF |
| Old verification looks current | Declared inputs, content digests and receipts that go stale when inputs change |

See [Treating a Technical Book Like a Software System](https://blog.blackwell-systems.com/posts/bibliomatics-publication-engineering/) for the full account.

## Principles

- **Determinism:** use explicit inputs, bounded operations, stable identifiers, and reproducible analysis where supported.
- **Evidence:** record what was actually checked, which inputs and artifacts it covered, and whether it remains current.
- **Reproducibility:** bind dependencies, edition configuration, and toolchain identity; verify independently generated outputs when required.
- **Correctness within declared scope:** expose failures, coverage gaps, unsupported cases, and checks that did not run. Never turn missing evidence into a passing result.
- **Human authority:** automated verification supports review; it does not establish factual truth or authorize publication. Inspection, execution, editing, and approval have distinct authority boundaries.

## Software practices and their publication counterparts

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

## Verification flow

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

A typical change follows the same loop:

1. Change a source listing and the section that explains it.
2. Discover affected manuscript entries and validate the semantic document model.
3. Execute registered examples and reconcile API and concept coverage.
4. Generate indexes and render the affected editions with the selected external renderer.
5. Verify PDF links, printed index references, edition consistency, and visual regressions.
6. Seal the results in a verification receipt and inspect quality and readiness in the CLI or Studio.
7. Review the evidence and decide whether the change or publication is ready.

## How the pieces fit

The native Go core and shared inspection service support the CLI, Studio and optional MCP without requiring a database or remote service. Optional controlled jobs and persistence are advanced operator previews, not part of first-time setup.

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
```

The Go core embeds Asciidoctor integration resources and print-index CSS. AsciiDoc is the implemented manuscript format; the semantic document model is format-neutral. Parsing, example execution, rendering, and PDF inspection use the appropriate external tools. The optional MCP adapter uses the official Go SDK in a separate module. The implementation language is independent of the language a publication teaches: registered examples can use Go, Python, Node.js, Cargo/Rust, or other trusted argv-based commands.

See [repository architecture](../architecture/architecture.md), [shared services](../architecture/shared-services.md) and [security boundaries](../architecture/security.md).

[Concepts](README.md) · [Documentation home](../README.md)
