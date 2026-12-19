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
      cache/           content-addressed render cache, batch plans, memory pressure and process ownership
      appearance/      several appearances of one edition from one layout, with gates
      units/           incremental layout units: contract, split, reconciliation, assembly
      driver/          renderer driver: browser, CDP, viewer server and PDF post-processing
      pdfverify/       Poppler/qpdf PDF preflight, link/index checks and comparisons
      visual/          PDF raster verification in page ranges
      admit/           memory-pressure admission of concurrent verification work
      receipt/         content-addressed verification receipts
      asciidoc/        embedded native Asciidoctor extensions and isolated audit
    tests/fixtures/     synthetic parser inputs
    docs/               contracts and operational guidance

The core communicates with external tools via argv and JSON, not a second general-purpose implementation language. Ruby is intentionally confined to Asciidoctor's native API. Extract embedded assets with bibliomatics assets --dir NEW_DIRECTORY. A consumer may use its pinned Ruby container, Vivliostyle and browser, Poppler, or language-specific runtimes. Those are external runtime requirements, not Go module dependencies.

The parser-backed validation path uses Asciidoctor for structure, active includes, anchors and effective listing text. It checks local images and explicit editorial metadata in Go. The source-only scanner has been removed. Manuscript verification uses the parser snapshot exclusively; raw text inspection is limited to detecting retired editorial comment markers. Full inline AST and complete asset resolution remain unfinished. See [parser-backed validation](parser-validation.md). Explicit editorial registries and versioned inventory reconciliation supply evidence; the quality report cannot grant release approval.

The release version, policy profile, document schema, and consumer rendering design evolve independently. Before the first stable release, optimize interfaces directly without preserving development-era shims. Consumers choose their own adoption schedule and immutable toolkit pins. Execute only trusted manifests; root-path checks and isolated audits do not constitute a sandbox for arbitrary example commands.

## Interface architecture

```mermaid
flowchart TD
  subgraph Entry["Entry points"]
    MCP["Optional MCP adapter: preview"]
    WEB["Studio local workbench: preview"]
    CLI["bibliomatics CLI: available"]
  end
  subgraph ReadOnly["Read-only shared services"]
    Q["Shared service queries<br/>internal/service"]
    P["Fixed operator binding and read permissions"]
    E["Receipt verification and bounded artifact reads"]
    D["Semantic model and report validators"]
  end
  subgraph Trusted["Explicit trusted execution: CLI only"]
    X["check, parse and evidence run"]
    T["Parser and registered examples"]
    subgraph Rendering["Rendering"]
      RC["render-cache: plans, classes, memory admission<br/>internal/cache"]
      UN["units: check contract preview;<br/>render and verify research preview<br/>internal/units"]
      AP["appearances: preview<br/>internal/appearance"]
      DR["Renderer driver: research preview<br/>internal/driver"]
    end
    subgraph Verification["PDF verification"]
      PV["pdf-verify, pdf-compare, pdf-review<br/>internal/pdfverify"]
      VI["visual<br/>internal/visual"]
      AD["Memory admission of concurrent checks<br/>internal/admit"]
      QU["quality summary<br/>internal/quality"]
    end
  end
  subgraph Records["Receipts and evidence"]
    VR["Verification receipts and reference cache<br/>internal/receipt"]
    ER["Sealed run receipts<br/>internal/evidence"]
  end
  subgraph Tools["Consumer-installed tools"]
    BR["Chrome for Testing with the unmodified Vivliostyle viewer"]
    VC["Vivliostyle CLI: default appearances engine"]
    PQ["Poppler and qpdf"]
  end
  MCP --> Q
  WEB --> Q
  CLI --> Q
  Q --> P --> E --> D
  CLI --> Trusted
  X --> T
  UN --> RC
  UN --> AP
  UN --> DR
  AP --> DR
  AP --> PV
  AP --> AD
  VI --> AD
  Rendering --> Tools
  Verification --> Tools
  PV -->|"pdf-verify and pdf-compare"| VR
  VI --> VR
  X --> ER
  ER --> E
  QU --> Q
```

Preview and research-preview components are labelled as such; `appearances` is a preview, `units check` is a contract preview, and `units render`, `units verify` and the renderer driver are research previews verified on synthetic fixtures only. The diagram separates explicit CLI execution from read-only service authority: rendering and PDF verification run only as explicit trusted CLI commands, never through the shared service, MCP or Studio. The accepted optional parser-job endpoint uses a separate capability and credential; it is not a source editing or approval path. MCP and Studio must not route reads through CLI subprocesses or create a second parser or validator. `quality` can read a sealed evidence run through the shared service. The [rendering and verification pipeline](#rendering-and-verification-pipeline) below shows the rendering and verification boxes in detail.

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

## Rendering and verification pipeline

Rendering and verification turn a prepared edition (the consumer's converted HTML, stylesheets and images) into PDFs and reports that an evidence run can seal. Each shortcut that makes this faster (cached stages, cached units, derived appearances, the renderer driver, reused receipts and targeted checks) has two kinds of protection: a check in every build that fails closed, and a comparison with an independent render or path that runs as an acceptance workflow on synthetic fixtures. In the diagrams, a red box with "Fails closed" is a run-time refusal and a dashed blue hexagon is an independent control. See [rendering](../guides/rendering.md) for the commands and their flags.

### Overview

```mermaid
flowchart TD
  ED["Prepared edition: converted HTML,<br/>linked stylesheets and images,<br/>one entry per appearance"]
  subgraph Sched["render-cache plan scheduling: internal/cache"]
    PL["Validate the whole plan first:<br/>dependencies, cycles, classes, ports"]
    FP["Fingerprint each stage: inputs, argv,<br/>identity, dependency outputs"]
    HIT["Cache hit: reuse the output"]
    ADM["Admit a ready stage: class limit,<br/>then memory pressure for<br/>memory_sensitive classes"]
    RUN["Run in its own process group<br/>on a stable port"]
  end
  subgraph Producers["Producers"]
    UN["units render<br/>research preview"]
    AP["appearances render<br/>preview"]
  end
  DR["Renderer driver: Chrome for Testing<br/>and the consumer's unmodified<br/>Vivliostyle viewer"]
  VC["Vivliostyle CLI with the<br/>in-memory hook: default<br/>appearances engine"]
  MAN["Output PDFs and a manifest:<br/>digests, reasons, gate results"]
  VER["units verify or appearances verify:<br/>re-check the manifest, no render"]
  subgraph Checks["Verification commands"]
    PV["pdf-verify"]
    PC["pdf-compare"]
    VI["visual"]
  end
  REC["Verification receipts<br/>and reference cache"]
  EV["evidence run: sealed receipt<br/>of the declared reports"]
  QU["quality summary"]
  subgraph Accept["Acceptance on synthetic fixtures: independent renders"]
    C1{{"driver-spike: driver vs CLI"}}
    C2{{"appearances-acceptance:<br/>derived vs separate renders"}}
    C3{{"pagination-baseline units jobs:<br/>units vs monolithic control"}}
  end
  ED --> PL --> FP
  FP -->|"inputs and output unchanged"| HIT
  FP -->|"changed, missing or forced"| ADM --> RUN
  RUN --> UN
  RUN --> AP
  UN -. "each reconciliation round<br/>is an in-memory plan" .-> ADM
  UN --> DR
  AP --> DR
  AP --> VC
  UN --> MAN
  AP --> MAN
  HIT --> VER
  MAN --> VER
  MAN --> Checks
  Checks <--> REC
  Checks --> EV --> QU
  DR -. "proved against" .-> C1
  AP -. "proved against" .-> C2
  UN -. "proved against" .-> C3
  classDef control fill:#e8f0fe,stroke:#1d4ed8,color:#1f1f1f,stroke-dasharray:5 3
  class C1,C2,C3 control
```

`render-cache` validates a whole plan before running any command, keys each stage on its declared inputs, argv, identity and its dependencies' exact outputs, and admits a ready stage only within its class limit and, for a memory-sensitive class, at an acceptable host memory pressure. A cache hit is not verification: after a hit on a `units render` or `appearances render` stage, whose cached output is the manifest, the matching `verify` subcommand re-checks every digest the manifest lists. `units render` also runs each reconciliation round as an in-memory plan on the same scheduler, so unit renders get the same classes, admission, process ownership and stable ports.

### units render

```mermaid
flowchart TD
  CFG["units.json and the converted<br/>primary edition"]
  CK["Unit contract, as units check:<br/>boundaries, page references, folios,<br/>cross-unit state, anchors, styles"]
  RO["With appearances: role contract<br/>once on the whole editions,<br/>one sentinel allocation"]
  RU["Edition reuse: nothing the output<br/>depends on changed, output and<br/>unit renders intact"]
  SP["Split before each part heading:<br/>front unit, parts, isolated index;<br/>rewrite cross-unit links"]
  subgraph Renders["Unit renders: a tabs class on the render-cache scheduler"]
    ID["Key per document: unit HTML,<br/>shared inputs, toolchain, printed<br/>page numbers, start parity,<br/>appearance set"]
    HIT["Exact key match: reuse"]
    DRV["Driver render in a browser tab:<br/>layout once, page map and<br/>destination tops, one print<br/>per appearance"]
    FA["Facts record beside each PDF:<br/>keyed by PDF SHA-256,<br/>qpdf version and schema"]
  end
  R0["Round 0: bodies and probes of<br/>page-printing units at once,<br/>outline probe, folio sheet chunks"]
  RN["Reconcile: lengths and anchor pages<br/>give each page-printing unit its<br/>global page numbers"]
  FB["Fallback: one monolithic render<br/>on the driver, recorded<br/>(fallback none: build fails)"]
  subgraph Asm["Assembly per appearance from one plan: qpdf"]
    A1["Concatenate kept pages,<br/>one destination dictionary,<br/>merged structure tree,<br/>outline from the renderer's contents"]
    A2["Destination views: page offset<br/>law re-checked against each<br/>unit's own measured top"]
    A3["Folio sheet overlaid as<br/>artifacts in the same qpdf pass"]
  end
  GT["Per-build checks, concurrently,<br/>on each finished output:<br/>qpdf --check, folio positions,<br/>structure tree, placeholders,<br/>sentinel scan with appearances"]
  MAN["Manifest; units-state.json reasons;<br/>unused cache entries pruned"]
  F1["Fails closed: contract refused,<br/>no unit renders"]
  F2["Fails closed: role refusal<br/>fails the units build"]
  F3["Fails closed: a destination with no<br/>measured target, or the law misses"]
  F4["Fails closed: any failed check fails<br/>the build, no appearance published"]
  CTL{{"Independent control: units-driver and<br/>units-appearances jobs, each output vs a<br/>monolithic CLI render of the same edit:<br/>edition, anchors, rasters, structure, view law"}}
  CFG --> CK
  CK -->|"refused"| F1
  CK -->|"passed"| RO
  RO -->|"refused"| F2
  RO -->|"passed"| RU
  RU -->|"unchanged"| MAN
  RU -->|"changed"| SP --> R0 --> ID
  ID -->|"hit"| HIT --> FA
  ID -->|"miss"| DRV --> FA
  FA --> RN
  RN -->|"a length or anchor changed:<br/>next round"| ID
  RN -->|"not converged in max_iterations,<br/>or a repeated state"| FB
  RN -->|"converged"| A1 --> A2 --> A3
  A2 -->|"mismatch"| F3
  A3 --> GT
  GT -->|"any failure"| F4
  GT -->|"all passed"| MAN
  MAN -. "proved against" .-> CTL
  classDef fail fill:#fde8e8,stroke:#b42318,color:#1f1f1f
  classDef control fill:#e8f0fe,stroke:#1d4ed8,color:#1f1f1f,stroke-dasharray:5 3
  class F1,F2,F3,F4 fail
  class CTL control
```

The unit contract is the same check `units check` runs; a refusal fails the build before any unit renders. Round 0 renders every unit that prints no page number together with a probe of each page-printing unit; each later round renders the page-printing units again with the global page numbers the current lengths and anchors imply, reusing any render whose printed numbers did not change, until no unit changes its length or anchors. Only reconciliation falls back: when page references do not converge within `max_iterations`, or a state repeats, the edition is rendered as one document on the driver and the manifest records why (with `fallback: none` the build fails). A unit render is reused only on an exact key match. Its facts record (page count and destination pages) is used only when its key matches the PDF's SHA-256, the qpdf version and the schema; otherwise the PDF is read again. Edition reuse skips rendering and assembly only when nothing the output depends on changed and every recorded output and unit render still has its digest. The per-build checks prove that the assembled output is internally consistent; only the acceptance jobs compare it with the renderer's own monolithic layout.

### appearances render

```mermaid
flowchart TD
  CFG["appearances.json: the primary and<br/>each appearance's converted entry"]
  ENG{"renderer.driver"}
  subgraph Hook["cli engine, default: preview"]
    H1["Static value contract,<br/>as appearances check"]
    H2["Renderer table: CLI version<br/>and build chunk digest"]
    H3["Lay out the primary once<br/>with the hook preloaded"]
    H4["Per derived appearance: repaint,<br/>check geometry fingerprint,<br/>no primary-only color, images<br/>loaded; print"]
  end
  subgraph Roles["driver engine with derive roles: research preview"]
    R1["Driver table: viewer and core<br/>2.47.2 on a proved Chrome<br/>for Testing build; unsupported<br/>falls back to the cli engine"]
    R2["Role contract on the whole<br/>editions: sentinel stylesheets,<br/>one replacement list each"]
    R3["One sentinel layout"]
    R4["One print per appearance,<br/>the primary included: replace<br/>sentinels, swap theme images"]
    R5["In-page residue check;<br/>geometry equals the<br/>sentinel layout"]
    R6["Sentinel scan of<br/>each printed PDF"]
  end
  SEP["Rendered separately,<br/>never derived"]
  NF["Fails closed with --no-fallback:<br/>any refusal fails the build"]
  GATES["Gates, up to --gate-workers at once<br/>under memory admission: pdf-verify when<br/>a preflight manifest is configured;<br/>pdf-compare edition of each derived<br/>output against the primary output"]
  PUB["Publish once every gate has ended:<br/>manifest with each SHA-256, method,<br/>refusals and gates; a gate not run<br/>is recorded as not-run"]
  GF["Fails closed: the manifest does<br/>not pass and verify refuses it"]
  VER["appearances verify: digests, gates,<br/>configuration and renderer identity;<br/>scans for sentinels again"]
  CTL{{"Independent control: appearances-acceptance<br/>renders each theme separately on the same port:<br/>edition, anchors, every page raster, objects"}}
  CFG --> ENG
  ENG -->|"cli"| H1 --> H2 --> H3 --> H4
  ENG -->|"driver"| R1 --> R2 --> R3 --> R4 --> R5 --> R6
  H1 -->|"refused appearance"| SEP
  H2 -->|"unknown"| SEP
  H4 -->|"refused"| SEP
  R1 -->|"no derive: every appearance"| SEP
  R2 -->|"refused appearance"| SEP
  R5 -->|"refused"| SEP
  R6 -->|"sentinel color found"| SEP
  SEP -.-> NF
  H4 --> GATES
  R6 --> GATES
  SEP --> GATES
  GATES --> PUB --> VER
  VER -->|"failed or missing gate, changed<br/>digest, configuration or renderer"| GF
  PUB -. "proved against" .-> CTL
  classDef fail fill:#fde8e8,stroke:#b42318,color:#1f1f1f
  classDef control fill:#e8f0fe,stroke:#1d4ed8,color:#1f1f1f,stroke-dasharray:5 3
  class NF,GF fail
  class CTL control
```

With the default `cli` engine, `appearances` lays out the primary appearance once in the Vivliostyle CLI with an embedded hook and repaints the laid-out pages for each derived appearance. With `renderer.driver: "driver"` and `derive: "roles"`, it lays the publication out once under sentinel paint values and prints every appearance, the primary included, from that layout. An appearance that cannot be derived is rendered separately, never derived, unless `--no-fallback` turns the refusal into a failed build. The edition comparison in the gates is against the primary output, not an independent render; the comparison with separate renders of each theme runs in the acceptance workflow. A render interrupted while its gates run publishes nothing.

### Verification and receipts

```mermaid
flowchart TD
  IN["Reference and candidate PDFs,<br/>check parameters"]
  KEY["Receipt key: check, parameters after<br/>defaults, SHA-256 of each PDF and of<br/>the bibliomatics executable,<br/>Poppler and qpdf versions"]
  RR["Receipt verified: reuse its report<br/>and exit status, reused receipt<br/>on standard error"]
  RUN["Run the check"]
  subgraph PVg["pdf-verify: internal/pdfverify"]
    P1["Pages, extractable text and geometry,<br/>named destinations and, from the<br/>manifest, fonts, links and print-index entries"]
  end
  subgraph PCg["pdf-compare: internal/pdfverify"]
    E1["edition: page count, sizes, per-page<br/>words, destinations, outline, catalog"]
    E2["bytes: identical file digests"]
    E3["Reference cache: the reference's<br/>edition snapshot"]
  end
  subgraph VIg["visual: internal/visual"]
    V1["Ranges of 32 pages to PPM with<br/>pdftoppm, compared byte by byte"]
    V2["Up to --workers ranges; a second<br/>starts only at or below<br/>--memory-admit-at: internal/admit"]
    V3["Reference cache: page size and<br/>raster SHA-256; an equal digest<br/>means no changed pixels"]
    V4["--pages from units pages:<br/>scope targeted, development only"]
  end
  STORE["Store the receipt with its key<br/>and the SHA-256 of its result"]
  REP["Reports: visual with scope full<br/>or targeted"]
  EV["evidence run: sealed receipt<br/>of the declared reports"]
  QU["quality summary"]
  F1["Fails closed: a receipt or cache entry<br/>that fails verification is reported<br/>and the check runs again"]
  F2["Fails closed: a targeted visual report<br/>fails a quality visual baseline and is<br/>never release evidence"]
  T1{{"Equivalence tests: ranges match the<br/>legacy PNG path; N workers match one;<br/>cached match uncached; targeted entries<br/>match the full report's"}}
  IN --> KEY
  KEY -->|"hit"| RR
  KEY -->|"miss or --fresh"| RUN
  KEY -.-> F1
  RUN --> PVg
  RUN --> PCg
  RUN --> VIg
  V1 --> V2
  V3 --> V1
  V4 --> V1
  E3 --> E1
  PVg --> STORE
  PCg --> STORE
  VIg --> STORE
  STORE --> REP
  RR --> REP
  REP --> EV --> QU
  QU -->|"targeted report"| F2
  VIg -. "proved by" .-> T1
  classDef fail fill:#fde8e8,stroke:#b42318,color:#1f1f1f
  classDef control fill:#e8f0fe,stroke:#1d4ed8,color:#1f1f1f,stroke-dasharray:5 3
  class F1,F2 fail
  class T1 control
```

`visual`, `pdf-compare` and `pdf-verify` share the receipt store (`--receipts DIR`): a result is reused only when the key, built from every parameter, input digest and tool version, matches exactly, and `--fresh` forces a new run for proofs. `visual --reference-cache` and `pdf-compare --mode edition --reference-cache` avoid reading an unchanged reference again; their reports are the same with and without the cache. A targeted visual report (`--pages`) covers only the pages a units build changed and says `"scope": "targeted"`; it is for development and never counts as release evidence. Verification receipts are distinct from the sealed run receipts of `evidence run`, which record a trusted plan's inputs, command and declared artifacts.

### Where each shortcut is checked

| Shortcut | Fails closed in every run | Independent comparison |
| --- | --- | --- |
| render-cache hit | A changed input, argv, identity or output digest renders again; a failed render keeps the earlier artifact | None: a hit is not verification; use `--force` for full release verification |
| Renderer driver instead of the Vivliostyle CLI | In `appearances`, the driver table refuses an unproved viewer or browser (falling back to the CLI engine, or failing with `--no-fallback`); `units render` records the viewer bundle digest in its toolchain identity and `units verify` re-checks it; a browser crash or an unsettled viewer fails the render | `driver-spike.yml`: driver and CLI PDFs of the same input on the same browser and port, compared by edition, anchors, every page raster and object graph |
| Derived appearances | Static contract, in-browser geometry and residue checks, the sentinel scan of every printed PDF, and the edition comparison with the primary; a refused appearance is rendered separately | `appearances-acceptance.yml`: every theme rendered separately, compared by edition, anchors, every page raster and object graph; `sentinel-leak-proof.yml` showed that `appearances verify` reports a known sentinel leak (recorded run 50282119825; its pre-fix build is not renderable in the published history) |
| Units build | Contract and role refusals fail; unconverged reconciliation falls back to one render; `qpdf --check`, folio positions, structure tree, placeholders and the sentinel scan fail the build | `pagination-baseline.yml` jobs `units-driver` and `units-appearances`: each build, cold and after edits, compared with a monolithic CLI render of the same edition |
| Destination views in assembly | The page offset law must reproduce every unit's own measured top; a destination without a measured target fails | The units acceptance applies an independent copy of the law to every control destination; `snap-probe.yml` guards the law when a supported Chrome changes |
| Unit facts and edition reuse | Used only on an exact key and digest match; otherwise derived again or rendered | The units acceptance compares unchanged rebuilds and edits from a warm cache with their monolithic controls |
| Verification receipts and reference caches | Key and result digests verified on every read; a failure is reported and the check runs again | Unit tests change each key component and require a miss; cached and uncached reports must be equal |
| Parallel visual ranges | A fault in any range fails the run | Unit tests: the ranges method equals the legacy method, and N workers equal one |
| Targeted visual check | `quality` fails a visual baseline given a targeted report | Unit tests and the acceptance require each targeted page entry to equal the full report's entry |

### The units edit loop

```mermaid
flowchart LR
  EDIT["Edit the manuscript<br/>and convert the edition"]
  UR["units render"]
  KEEP["Unchanged units: cache hits,<br/>facts read without qpdf"]
  NEW["Units whose content, shared inputs<br/>or printed page numbers changed<br/>render again"]
  REC["Reconcile until lengths<br/>and anchors are stable"]
  ASM["Assemble each appearance,<br/>overlay folios, per-build checks"]
  WHY["Manifest: each rendered unit's<br/>reasons, unexplained renders flagged"]
  PG["units pages against the<br/>previous full build's manifest"]
  VIS["visual --pages: only pages whose<br/>unit print or folio chunk changed"]
  FULL["Before review or release: full visual,<br/>pdf-compare edition and pdf-verify"]
  EDIT --> UR
  UR --> KEEP
  UR --> NEW
  KEEP --> REC
  NEW --> REC
  REC --> ASM --> WHY --> PG --> VIS
  VIS -->|"next edit"| EDIT
  WHY -. "for review or release" .-> FULL
```

After an edit, unchanged units come from the cache, and only units whose content, shared inputs or printed page numbers changed render again; the manifest records the reasons and flags any render nothing explains. `units pages` compares the new manifest with a previous full build's and lists the pages whose unit print or folio sheet chunk changed, and `visual --pages` checks only those. Release evidence still needs full verification.

## Execution backend architecture

The [backend-neutral and daemonless execution phase](execution-backends.md) has accepted Docker and explicit rootless local Podman for the restricted Linux parser profile. Docker remains the default. The durable manager retains scheduling, authorization, input identity and evidence; reviewed backends own runtime-specific preparation, lifecycle and reconciliation. The public operator CLI remains single-slot foreground; optional Studio supervision binds a separate Linux/Docker/filesystem parser owner. Internal parallel acceptance does not enable MCP execution or general-purpose Studio execution. Direct OCI and further backend expansion are deferred.

```mermaid
flowchart TD
  M[Durable operation owner] --> C[Backend-neutral lifecycle contract]
  C --> D[Docker - default]
  C --> P[Rootless local Podman - explicit operator selection]
  D --> K[Linux isolation primitives]
  C -. deferred .-> O[Direct OCI runtime - deferred]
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
