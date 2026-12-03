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
  Desktop[Optional desktop shell: planned] -.-> Web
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

Verified read-only launcher: `bibliomatics serve --root /path/to/book --plan verification.json --run-dir build/run-001 --edition light --allow all-read`. See [Studio guide](studio.md). Start with one operator-selected workspace and an existing evidence-bound snapshot; show a clear empty state when evidence is missing. The operator must use the CLI to generate fresh evidence in this phase.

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

## G2 — Authorized verification controls (after G0 and A2)

Use the [controlled verification contract](controlled-verification.md); The internal parser manager and restricted Linux executor have passed technical checks; G2 controls remain disabled pending a shared live operation owner (P0 of [parallel execution](parallel-execution.md)) and explicit transport authority/acceptance.

Expose the same capability-gated operations used by MCP: refresh snapshot, check manuscript, run registered examples, generate indexes, verify PDF and compare editions. A run manager displays queued/running/completed/failed/canceled states, progress where measurable, bounded logs and generated artifact references. Do not invent percentages for opaque subprocesses.

Every execution requires operator-configured authority and a visible action. Use the A2 isolation policy, timeouts, resource budgets, cancellation and staged artifact outputs. Do not accept raw shell strings, arbitrary command arguments or browser-provided workspace roots. A failed run never replaces current valid evidence. Human GUI actions are not an excuse to bypass shared policy. Protect state-changing HTTP requests with CSRF defenses and same-origin checks in addition to session authorization.

Acceptance: GUI, CLI and MCP produce equivalent findings for the same declared operation and snapshot. Denied requests cause no writes or subprocesses; canceled runs retain failure state without becoming current evidence. Test duplicate submissions, concurrent runs, stale inputs and interrupted execution.

## G3 — Optional desktop application (after G1; G2 may follow independently)

Evaluate Wails as the preferred first desktop-shell candidate because it uses a Go backend and platform webviews. This is a provisional choice, not a selected version or dependency commitment. Compare its current supported platforms, build requirements, licensing, accessibility, PDF handling and security with a browser launcher and native alternatives at implementation time. Do not commit to a framework release before a working spike.

Keep desktop code in an optional nested module and reuse the workbench frontend and shared application service contract. Native additions should be limited initially to workspace selection, menus, open-in-editor, window lifecycle, recent-workspace metadata and packaged offline launch. Use either a secured loopback adapter or a narrow, reviewed native binding layer; do not expose a generic filesystem or shell bridge. Restrict webview navigation, new windows, external links and native privileges. Opening an editor must be an explicit operator action through a configured editor integration, not an arbitrary command.

Acceptance: a packaged prototype opens the public workspace offline, displays the same views as the browser workbench, previews PDFs or provides a documented safe fallback, and closes without leaving orphan server processes. Validate real runtime behavior on macOS, Windows and Linux before claiming those platforms supported. Cross-compilation alone is insufficient. Establish platform-specific installer/signing/notarization, system webview requirements, artifact checksums, dependency/license notices and upgrade behavior before desktop release. Keep desktop release cadence independent of core and MCP releases.

Decision gate: proceed beyond the prototype only if the shell provides demonstrated value over opening the browser (native workspace UX, preview reliability, offline installation or review supervision). If not, keep the browser workbench as the supported GUI.

## G4 — Agent supervision and review (after G2 and A4)

The workbench becomes a human review surface for agent-assisted publishing. It displays real operation and proposal records from the shared service; it is not a general-purpose agent orchestration runtime.

- Work items, changed sections, proposed patches, affected dependencies and before/after verification.
- Evidence identity, actor/capability decision, run timestamps, cancellation and failure details.
- Reviewable diffs with explicit accept/reject decisions and snapshot preconditions.
- Review status, outstanding human decisions, conflict handling and recovery.

Agents cannot grant review approval, weaken policy, approve visual baselines, publish, or mint their own authority. A GUI review decision must be tied to a specific proposal and current snapshot; do not treat display names as authenticated reviewers. Apply only an explicitly authorized patch using A4's atomicity and recovery contract. No automatic Git push, tag or publication. Protect source and approval paths.

Acceptance: an agent proposes a bounded change in the public fixture; the author can inspect affected sections, run authorized checks and accept or reject the proposal. Concurrent mutation invalidates approval preconditions. Demonstrate denied edits, stale evidence, failed verification, cancellation and recovery. Link this exercise to A5 held-out evaluations.

## G5 — Optional authoring affordances

Only consider source editing after the review and verification workbench proves useful. Start with external editor integration and small, reviewable changes. Any built-in editor must respect source encoding, provenance limitations, version control, conflict detection and protected paths. Do not build WYSIWYG conversion, a proprietary format, collaborative editing, a cloud sync service, a general document editor, or a new renderer without a separate product decision.

## Sequencing and success measures

A0 serves A1 and G0. G0 unlocks G1. A2 unlocks G2; G1 unlocks the G3 desktop evaluation. G4 depends on A4 and G2. A3 and A5 inform workflow UX and testing throughout. G5 is optional. Maintain independent acceptance gates and release artifacts for CLI, MCP and Studio; do not delay a useful core release merely because a desktop shell is unfinished.

Measure time to locate an API gap, diagnose a broken reference, determine stale evidence, inspect an affected PDF page and review an agent proposal, against the existing CLI workflow. Measure launch time, large-book memory/latency, accessibility, unauthorized side effects and user task completion. Establish actual baselines before setting numerical targets. The workbench is successful only if it makes verified publication state easier to understand and act on without weakening the underlying contracts.

Documentation captures now include six real views from the public synthetic publication; see [demonstrations](demonstrations.md). Pinned screenshots, visual review and accessibility remain separate. The optional database state providers do not change Studio authority: G2 requires a shared live owner, explicit transport authorization and security/UX acceptance.

## G2 transport boundary candidate

The internal NewWithJobs constructor requires an explicitly bound JobService and creates a separate high-entropy credential. /api/jobs is absent from normal read-only Studio. Exact same-origin POST, separate credential, bounded body/response and one request slot; stable job errors distinguish capacity, stale input, conflicts and quarantine. The job token is not in the inspection launch URL or assets. Handler tests verify rejection of read-only credentials, cross-origin requests, malformed/oversized requests and capacity. This is not an execution-enabled CLI launcher or a GUI control yet. The actual owner integration and operator launch lifecycle must be accepted before browser exposure. No new runtime dependency.

G2 launcher/UI candidate: explicit trusted job binding plus --allow-jobs supervise, same workspace, one initialized Linux Docker filesystem owner; separate credential pasted into Studio, manual prepare/submit with durable retry key, queue refresh, cancel and parser receipt metadata. Existing read-only launch does not open any owner. No automatic polling, additional registered profiles, provider selection or publication receipt promotion. Browser/owner lifecycle acceptance pending.

Integrated publishing acceptance now launches the actual optional Studio against a disposable initialized parser store and runs Chrome through separate credential authorization, prepare/submit, durable success, parser receipt freshness and Ctrl+C release of exclusive ownership. No production store or evidence plan is executed by this fixture. UI refresh is manual; pending retry identity survives credential disconnect within the page, not page reload. Pending acceptance.

G2 initial parser-only supervisor accepted and merged at 2e7fbb8. Real Chrome, actual durable owner, stale receipt suppression, Ctrl+C and owner reopening passed [47207056180](https://github.com/blackwell-systems/bibliomatics/actions/runs/47207056180); cross-platform packaging passed [47207056069](https://github.com/blackwell-systems/bibliomatics/actions/runs/47207056069). Explicit Linux/Docker/filesystem opt-in only; manual refresh, no full publication run, MCP execution, extra profiles or broad host certification.
