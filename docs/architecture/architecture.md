# Architecture and repository layout

The available toolkit is a standard-library-only Go CLI with a shared read-only application layer and a separate internally verified controlled parser operation manager, not a publishing engine. The optional MCP adapter uses an isolated official-SDK module; the embedded Studio workbench reuses the same core. Both are development previews. Consumer books own canonical manuscripts, toolchain and renderer configuration, generated assets, editorial decisions and release workflows. Git and ordinary editors remain preferred source/history owners. Bibliomatics owns semantic analysis, verification and internal experimental evidence-bound authoring; no new public authoring authority. See [scope decision](../decisions/0002-product-scope.md).

    cmd/bibliomatics/       unified CLI
    internal/
      config/          typed configuration
      policy/          diagnostic severities and count-aware debt
      workspace/       confined filesystem paths
      validation/      parser-derived policy, registry and example validation
      execution/       runtime adapters and trusted subprocesses
      document/        versioned format-independent semantic model
      concepts/        prerequisite graph and shared ordering checks
      knowledge/       receipt-bound typed graph projections and queries
      studio/          embedded local inspection and opt-in parser supervision
      inventory/       language-independent inventory and evidence reconciliation
      goinventory/     installed Go standard-package export-data provider
      indexing/        curated glossary and reference indexes
      service/         typed read-only queries, capabilities, pagination and dispatch
      operations/      bounded parser execution, durable jobs and recovery (Linux profile)
      evidence/        trusted run receipts and artifact freshness
      quality/         JSON and HTML quality reports
      cache/           content-addressed render cache
      pdfverify/       Poppler/qpdf PDF preflight, link/index checks and comparisons
      visual/          PDF raster verification
      asciidoc/        embedded native Asciidoctor extensions and isolated audit
    tests/fixtures/     synthetic parser inputs
    docs/               contracts and operational guidance

The core communicates with external tools via argv and JSON, not a second general-purpose implementation language. Ruby is intentionally confined to Asciidoctor's native API. Extract embedded assets with bibliomatics assets --dir NEW_DIRECTORY. A consumer may use its pinned Ruby container, Vivliostyle and browser, Poppler, or language-specific runtimes. Those are external runtime requirements, not Go module dependencies.

The parser-backed validation path uses Asciidoctor for structure, active includes, anchors and effective listing text. It checks local images and explicit editorial metadata in Go. The source-only scanner has been removed. Manuscript verification uses the parser snapshot exclusively; raw text inspection is limited to detecting retired editorial comment markers. Full inline AST and complete asset resolution remain unfinished. See [parser-backed validation](parser-validation.md). Explicit editorial registries and versioned inventory reconciliation supply evidence; the quality report cannot grant release approval.

The release version, policy profile, document schema, and consumer rendering design evolve independently. Before the first stable release, optimize interfaces directly without preserving development-era shims. Consumers choose their own adoption schedule and immutable toolkit pins. Execute only trusted manifests; root-path checks and isolated audits do not constitute a sandbox for arbitrary example commands.

## Interface architecture

```mermaid
flowchart TD
  CLI[CLI: available] --> Q[Shared service Query: available]
  MCP[Optional MCP adapter: preview] --> Q
  WEB[Local HTTP workbench: preview] --> Q
  Q --> P[Fixed operator binding and read permissions]
  P --> E[Receipt verification and bounded artifact reads]
  E --> D[Semantic model and report validators]
  CLI --> X[Explicit trusted execution]
  X --> T[Parser, examples and renderer]
  T --> E
```

Solid paths are implemented and integration-tested. Preview adapters retain their independent acceptance gates. The diagram separates explicit CLI execution from read-only service authority. The accepted optional parser-job endpoint uses a separate capability and credential; it is not a source editing or approval path. MCP and Studio must not route reads through CLI subprocesses or create a second parser or validator.

## Evidence and inspection lifecycle

```mermaid
sequenceDiagram
  participant O as Operator / CI
  participant V as Trusted verification
  participant R as Receipt and sealed artifacts
  participant S as Inspection service
  O->>V: Run reviewed plan in new run directory
  V->>R: Record inputs, command, artifacts and outcome
  O->>S: Request section or report
  S->>R: Recheck declared inputs and artifact digests
  alt current evidence
    S->>R: Read exact bounded artifact bytes
    S->>R: Recheck freshness
    S-->>O: Versioned result and receipt identity
  else stale, failed or incomplete
    S-->>O: Status and findings, no stale projection
  end
```

The service is bound to a trusted workspace, plan, run and optionally an explicitly expected edition in CLI use (required for future adapter bindings). A capability allowlist gates each operation. It returns recorded semantics, not approval. Section IDs and cursors are scoped to the receipt. Multi-entry dependency impact uses a sealed graph; manuscript content selection remains one document per binding. See [shared services](shared-services.md) and [A0 acceptance](../a0-acceptance.md).

## Execution backend architecture

The [backend-neutral and daemonless execution phase](execution-backends.md) has accepted Docker and explicit rootless local Podman for the restricted Linux parser profile. Docker remains the default. The durable manager retains scheduling, authorization, input identity and evidence; reviewed backends own runtime-specific preparation, lifecycle and reconciliation. The public operator CLI remains single-slot foreground; optional Studio supervision binds a separate Linux/Docker/filesystem parser owner. Internal parallel acceptance does not enable MCP execution or general-purpose Studio execution. Direct OCI and further backend expansion are deferred.

```mermaid
flowchart TD
  M[Durable operation owner] --> C[Backend-neutral lifecycle contract]
  C --> D[Docker - default]
  C --> P[Rootless local Podman - explicit operator selection]
  D --> K[Linux isolation primitives]
  P --> K
  O --> K
```

The existing core retains its standard-library-only dependency policy. Runtime executables, image/rootfs provisioning and supported-host acceptance are separate requirements. The source and command names reflect [Bibliomatics](../name-migration.md); renamed package rehearsals passed, but no stable release has been approved.

## Module and distribution boundary

```mermaid
flowchart LR
  subgraph Core[Root Go module: stdlib only]
    CLI[bibliomatics executable]
    S[internal/service]
    E[Publishing verification core]
    CLI --> S --> E
  end
  subgraph Optional[Optional nested MCP module: preview]
    M[bibliomatics-mcp executable]
    SDK[Official Go MCP SDK]
    M --> SDK
  end
  M --> S
  W[Studio HTTP adapter: preview] --> S
```

The root module remains independently buildable and testable. The nested module pins the official SDK and checksums and resolves the core from the same checkout. See the [MCP adapter guide](../../mcp/README.md). An optional compiled MCP executable avoids requiring a language runtime at installation; it does not remove the consumer's external verification toolchain requirements. See [SDK decision](../decisions/0001-mcp-sdk.md), [agent roadmap](../agent-roadmap.md), [Studio roadmap](../studio-roadmap.md) and [security](security.md).

The Studio candidate is embedded in the root executable and uses a loopback-only HTTP endpoint with a random launch credential, exact Host and Origin checks and bounded read-only service requests. See [Studio](../studio.md).

### Recorded raster preview boundary (G1 verified preview)

```mermaid
flowchart LR
  T[Trusted publishing run] --> P[Final PDF]
  P --> R[Precomputed passive PNG pages]
  P --> F[PDF preflight report]
  R --> E[Sealed receipt and raster manifest]
  F --> E
  P --> E
  E --> S[Bounded read-only projection]
  S --> W[Local Studio PNG view]
```

Only the trusted run invokes the renderer. Studio requests a fixed edition and physical page under the receipt, validates the PDF identity and bounded PNG, then displays passive data images. The MCP catalog exposes metadata, not image bytes. No renderer, raw PDF viewer or workspace file serving is added to the HTTP adapter.

### Controlled operation boundary (A2 internal implementation)

```mermaid
flowchart TD
  O[Explicit operator CLI: verified preview] --> M[Durable parser manager]
  M --> S[Exclusive state store and job history]
  M --> I[Allowlisted disposable inputs]
  I --> X[Restricted Linux parser container]
  X --> A[Validated immutable parser result]
  A --> S
  S --> P[Fresh parser-only receipt projection]
  M --> R[Exact interrupted-container reconciliation]
  R --> S
  MCP[Read-only MCP] --> Q[Shared publication inspection]
  UI[Read-only Studio inspection] --> Q
  G2[Explicit G2 parser supervisor] --> M
```

The internal manager passed actual process-death and cancellation tests; the Linux operator CLI passed its binary acceptance gate; MCP execution remains disabled; Studio has separately authorized restricted G2 parser supervision. Its parser-only result is not the full publication evidence receipt. No automatic retry or quarantine reset is permitted. [Coordinated parallel execution](parallel-execution.md) defines the planned shared live owner and aggregate scheduling boundary; multiple stores are not a coordinated worker pool. See [controlled verification](controlled-verification.md) for isolation assumptions, supported host and remaining gates.

## Durable persistence boundary and experimental adapters

The in-memory operation ledger already has a durable filesystem-backed owner; state is not memory-only. See [pluggable persistence roadmap](../persistence-roadmap.md) for the implemented transactional state, immutable artifact and host-local scratch boundaries. Execution runtime and persistence selection are independent trusted-operator decisions. A database or object store does not replace physical runtime storage limits or prove local process cleanup.

The [P0 persistence contract](../persistence-contract.md) inventories the current ownership, commit, artifact and scratch paths and fixes the P1 extraction order. The first state-generation I/O seam retains filesystem ownership in the core; it is not a transferable database lease.

P1a–P1c and P2 are accepted: private state-generation, immutable artifact and host-local scratch seams preserve the canonical filesystem protocol and add conditional generation commits. None is an externally selectable adapter. P3 evaluates a context-aware storage-only provider in an isolated module.

P3a storage-only SQLite prototype and canonical provider metadata validation are accepted in an isolated optional module. P3b integrates the session under the existing exclusive owner; no additional runtime authority is exposed.

P3b accepted experimental SQLite session integration: the core owns the parent lock and authoritative ledger, the provider holds a distinct nested session lock, and close releases provider first. The fixed provider namespace is disjoint from filesystem state. Both Docker and rootless Podman have passed internal parser/replay/receipt tests; the separate Linux/CGO SQLite jobs-only executable explicitly selects the dedicated ext4 Docker profile. Its headroom is not a universal physical capacity guarantee.

Experimental persistence consolidation adds the optional PostgreSQL storage session and accepted internal local-owner manager, AWS immutable-object/conditional-pointer transports and offline export/inert staging to the tree. The authoritative ledger, local runtime ownership and filesystem default remain unchanged; no distributed execution ownership. One-way offline migration and restricted post-retirement activation resume are accepted at experimental scope; see [persistence profiles](persistence-profiles.md). See [provider evaluation](../persistence-providers.md).

The default native command registry drives routing, help, flag discovery, generated reference and shell completion. The shared foreground operator CLI is reused by the optional SQLite executable. PostgreSQL and AWS have optional explicit jobs-only launchers at documented experimental scope. No provider enables agent execution authority or distributed ownership. See [CLI modernization](../cli-roadmap.md) and [persistence overview](../persistence-overview.md).
