# ADR 0002 — Publication engineering, not publication management

Status: adopted for current development direction; consolidation acceptance required before promotion.

## Context

The semantic parser, validators, typed knowledge graph, inventory and receipt-bound inspection interfaces address publication-specific problems. Git, ordinary editors, CI and code review already solve the general source lifecycle. The A4 experiment added a second source versioning/approval/storage system without a public consumer integration.

At the pre-consolidation main checkpoint 11af2c7, the exact comparison to accepted A3 checkpoint 4d30b5a shows 15 A4-only Go files (2,604 lines including tests) plus 73 lines of A4-only evidence helpers. The latest unmerged experiment is preserved on [archive/a4-transactional-authoring](https://github.com/blackwell-systems/bibliomatics/tree/archive/a4-transactional-authoring). The tree audit also shows 104 Go files (527,339 bytes including tests) under internal/operations, and 30 Go files across optional AWS, PostgreSQL and SQLite modules (172,915 bytes). Size is a signal, not proof of unnecessary complexity.

## Decision

| Responsibility | Owner |
| --- | --- |
| Parsing, semantic validation, concepts, API coverage, dependency impact, rendered-output checks | Bibliomatics |
| Evidence identities, report freshness, structured diagnostics and inspection | Bibliomatics |
| Editing, versioning, diff review, merging, rollback | Editor, Git, existing review tools |
| Pipeline scheduling and release decisions | Consumer CI and authorized human operators |
| Language-model hosting and orchestration | External agent/client |
| Restricted parser-job isolation and durable recovery | Existing optional Bibliomatics operator preview; maintenance-only |
| Database/cloud persistence and migration | Existing experimental profiles; maintenance-only |

Remove the isolated A4 code and restore the pre-A4 evidence helper file; retain the existing verification and permission boundaries. Keep the standard-library native module. Do not add runtime dependencies or a second backend merely to generalize a working capability. Keep optional jobs and persistence available at documented scope pending evidence of consumer use; do not weaken their safeguards or claim deployment acceptance. Existing profile-specific #1/#2 gates remain open.

Defer remote execution, additional providers, distributed scheduling, desktop shells, proprietary authoring, additional visualization modes without a concrete problem, and GCF integration.

## Next work

- Verify consolidation through native, integrated publishing, packaging, MCP and documentation gates.
- Run a substantial public publication through actual CLI and Studio use; fix observed limitations in semantic analysis, coverage, provenance, navigation and performance.
- Validate named-client read-only MCP setup and evaluate independent agents with held-out tasks, using Git/editor/CI instead of a toolkit write API.
- Audit the operator subsystem by actual entry points, supported profiles and user requirements. Separate safety invariants from optional features; remove an unused feature only after dependency and acceptance review. Keep existing tests and production limitations visible.
- Prepare a coherent, core-first release proposal. Optional previews should not be represented as universally supported or allowed to drive unrelated architectural expansion.

## Consequences

Less code and no duplicate manuscript state. The toolkit will not promise atomic multi-file edits, its own authenticated review ledger, or automatic application. Consumers continue to own source and verification configuration. Advanced optional profiles still carry maintenance costs; their ultimate disposition is a separate evidence-driven decision, not an unreviewed removal. Reopening any deferred area requires a named consumer problem, simpler alternatives considered, an acceptance fixture and explicit maintainer scope approval.
