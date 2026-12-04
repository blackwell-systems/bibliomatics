# Bibliomatics Studio and local workbench roadmap

**Status: G0/G1 verified read-only development preview.** The initial embedded workbench and public Chrome/security rehearsal passed at cad9aec. Expanded G0 integration and the 20,000-node service benchmark passed at 1c064cc; wider browser performance/accessibility review remains. G1 dependency/API drill-down, raster previews, index-to-page navigation and capability reporting passed both full pipelines at 5403a38 and merged. Broader accessibility, browser and large-book review remain preview gates. See [G0 acceptance](studio-acceptance.md). The CLI, MCP, local browser workbench and optional desktop shell must use the same authoritative application services. This is not a second publishing engine.

## Product purpose

A technical publishing workbench lets authors and editors understand and supervise the engineering state of a publication. The primary value is navigation, evidence inspection, actionable diagnostics, visual comparison and human supervision of agent-assisted work. Existing text editors and Git remain the preferred authoring tools. Manuscripts, registries and reviewed artifacts remain ordinary files in a book workspace.

| Interface | Primary consumer | Distribution |
| --- | --- | --- |
| Bibliomatics CLI | Engineers and CI | Existing native executable |
| Bibliomatics MCP | Agents and integrations | Optional Go module and executable |
| Local web workbench | Authors and editors | Go HTTP interface with embedded frontend assets |
| Bibliomatics Studio | Desktop users | Optional native shell reusing the workbench |

The desktop shell is not a prerequisite for the browser interface, and the GUI is not a prerequisite for MCP. No GUI dependency may enter the root Go module's dependency graph unless the maintainer explicitly changes the dependency policy.

## Shared architecture

```mermaid
flowchart TD
  CLI[CLI: available] --> S[Shared typed application services: available]
  MCP[Optional official SDK module: preview] --> S
  Web[Local HTTP adapter: preview] --> S
  Desktop[Desktop shell: deferred] -.-> Web
  S --> P[Workspace and capability policy]
  P --> Q[Bounded snapshot queries]
  P -. future explicit authority .-> V[Internal A2 parser manager: verified]
  V --> L[Restricted Linux parser and durable job store]
  Q --> E[Semantic model and evidence]
  V --> E
  V --> T[Approved toolchains]
  Web --> UI[Shared frontend assets]
  Desktop --> UI
```

A0 is the common foundation: typed operations, cancellation, pagination, stable object IDs, snapshot identities, explicit capabilities and structured errors. Adapters must never scrape CLI output or reimplement verification. The frontend must not infer success from a green-looking report; freshness and stage semantics come from the services. Read-only means no implicit parsing, writing, execution or network calls.

Prefer standard-library Go HTTP, html/template, embedded HTML/CSS and small progressive JavaScript for the first workbench. Keep transport-independent presentation models and reusable assets. Introduce a larger frontend or PDF/graph library only after a demonstrated need, with pinned dependencies, license review, accessibility and performance tests. Avoid maintaining independent desktop and web UIs.

## G0 — Read-only local web workbench (verified preview)

Verified read-only launcher: `bibliomatics serve --root /path/to/book --plan verification.json --run-dir build/run-001 --edition light --allow all-read`. See [Studio guide](../studio.md). Start with one operator-selected workspace and an existing evidence-bound snapshot; show a clear empty state when evidence is missing. The operator must use the CLI to generate fresh evidence in this phase.

| View | Initial capabilities |
| --- | --- |
| Overview | Fixed publication entry/edition, freshness and release blockers; multi-entry selection is deferred |
| Manuscript | Section tree, bounded section previews, source paths and provenance precision |
| Diagnostics | Filter by supported disposition; show rule, section and location; richer filters may follow |
| Concepts | Definitions, prerequisite/dependent lists, graph layers and unresolved findings |
| API coverage | Search and filter by declaration, state, version, section and evidence |
| Evidence | Run identity, input and artifact digests, stale/missing/failed/incomplete states |
| Quality | Existing stage results from current evidence, no automatic approvals |

Acceptance: launch a real local server against the public acceptance fixture; navigate two chapters, inspect a concept and an incomplete declaration, find diagnostics and verify that a changed source or report invalidates the displayed evidence. Exercise missing and malformed snapshots. Browser end-to-end tests must show that read-only inspection launches no parser, example, renderer or write operation. Use keyboard-accessible navigation, meaningful labels, focus management, non-color-only state indicators, responsive layouts and bounded lists. Measure navigation/search latency and memory on a larger synthetic publication before expanding scope.

### Local transport security

Bind only to a loopback address, preferably an ephemeral port. Do not advertise on LAN interfaces. Use a high-entropy per-launch session credential, avoid persistent credential URLs and redact credentials from logs. Validate Host and Origin for the exact local endpoint; reject cross-origin requests, DNS rebinding and cross-site actions. Serve only explicitly registered views and artifact IDs; never expose a raw workspace file server, arbitrary absolute paths or directory listings. Require session authorization for API and artifact routes. Apply restrictive CSP, no external scripts/fonts/telemetry by default, safe content types, no untrusted HTML injection, and bounded request/response sizes. Escape manuscript and diagnostic text. Keep untrusted rendered HTML out of privileged application origins; prefer verified PDFs or raster previews. Test malicious manuscript content, traversal, symlinks, unauthorized requests, cross-origin access and stale artifacts. Localhost alone is not an authentication boundary.

## G1 — Interactive publication inspection (verified preview)

Add interactive concept graph navigation, dependency impact views, coverage drill-down, search across sections, index-term destination inspection, and side-by-side light/dark PDF inspection. Show physical page and printed label separately. Distinguish recorded link targets from precise hitbox association, text geometry indicators from clipping guarantees, and visual smoke checks from approved baselines.

Use explicit artifact IDs tied to current receipt digests. The first candidate uses bounded passive raster pages generated and sealed by the trusted publishing run, with no live PDF engine in Studio. Evaluate a separately reviewed native PDF viewer only if these previews prove inadequate. Do not execute manuscript scripts. Cache only within configured quotas; invalidate derived views on snapshot changes. Large-publication support requires lazy loading, page virtualization, cancellation and pagination rather than loading whole books or graphs into the browser.

Acceptance: navigate from a diagnostic to its source reference, from an API declaration to a section, from a concept to its prerequisites and from a print-index row to the corresponding PDF page. Compare actual public fixture editions and inspect a deliberately changed PDF. Verify no stale artifacts are presented as current. Keyboard and accessibility smoke checks remain mandatory; the application UI is distinct from publication accessibility certification.

## G2 — Restricted parser supervision (accepted preview; maintain)

The explicitly enabled Linux/Docker/filesystem parser supervisor is accepted at 2e7fbb8. It uses the separate job credential and shared live owner, never the ordinary inspection credential. Keep current safety and recovery tests; no additional operation profiles or general execution bridge are planned. CLI/CI remain the primary trusted verification surfaces.

## G3/G5 — Deferred; G4 proposal review planned

Keep the embedded browser workbench. A desktop shell, built-in editor, proprietary revision workflow and agent orchestration are deferred. G4/A4.5 evidence-bound proposal review is planned after real A3 workflow acceptance and A4 storage/authority review. Prefer opening ordinary source files in an external editor and using existing Git review. Improve recorded evidence navigation, accessibility, large-publication performance and actionable diagnostics based on actual use. No new write or approval endpoints.

## Sequencing and success measures

Prioritize G0/G1 inspection usability and independent A5 evaluation. Maintain the accepted restricted G2 preview; G3/G5 remain deferred until demonstrated need; G4 is planned at evidence-review scope. Do not delay a useful core release for desktop or authoring infrastructure.

Measure time to locate an API gap, diagnose a broken reference, determine stale evidence, inspect an affected PDF page and review an agent proposal, against the existing CLI workflow. Measure launch time, large-book memory/latency, accessibility, unauthorized side effects and user task completion. Establish actual baselines before setting numerical targets. The workbench is successful only if it makes verified publication state easier to understand and act on without weakening the underlying contracts.

Documentation captures now include six real views from the public synthetic publication; see [demonstrations](../demonstrations.md). Pinned screenshots, visual review and accessibility remain separate. The optional database state providers do not change Studio authority: G2 requires a shared live owner, explicit transport authorization and security/UX acceptance.

## Historical G2 transport boundary checkpoints

Historical implementation notes below preserve the state at their cited checkpoints; any candidate, pending or next-work wording in those notes is superseded by the current status above and the master roadmap.

The internal NewWithJobs constructor requires an explicitly bound JobService and creates a separate high-entropy credential. /api/jobs is absent from normal read-only Studio. Exact same-origin POST, separate credential, bounded body/response and one request slot; stable job errors distinguish capacity, stale input, conflicts and quarantine. The job token is not in the inspection launch URL or assets. Handler tests verify rejection of read-only credentials, cross-origin requests, malformed/oversized requests and capacity. This is not an execution-enabled CLI launcher or a GUI control yet. The actual owner integration and operator launch lifecycle must be accepted before browser exposure. No new runtime dependency.

G2 launcher/UI candidate: explicit trusted job binding plus --allow-jobs supervise, same workspace, one initialized Linux Docker filesystem owner; separate credential pasted into Studio, manual prepare/submit with durable retry key, queue refresh, cancel and parser receipt metadata. Existing read-only launch does not open any owner. No automatic polling, additional registered profiles, provider selection or publication receipt promotion. Browser/owner lifecycle acceptance pending.

Integrated publishing acceptance now launches the actual optional Studio against a disposable initialized parser store and runs Chrome through separate credential authorization, prepare/submit, durable success, parser receipt freshness and Ctrl+C release of exclusive ownership. No production store or evidence plan is executed by this fixture. UI refresh is manual; pending retry identity survives credential disconnect within the page, not page reload. Pending acceptance.

G2 initial parser-only supervisor accepted and merged at 2e7fbb8. Real Chrome, actual durable owner, stale receipt suppression, Ctrl+C and owner reopening passed [47207056180](https://github.com/blackwell-systems/bibliomatics/actions/runs/47207056180); cross-platform packaging passed [47207056069](https://github.com/blackwell-systems/bibliomatics/actions/runs/47207056069). Explicit Linux/Docker/filesystem opt-in only; manual refresh, no full publication run, MCP execution, extra profiles or broad host certification.
