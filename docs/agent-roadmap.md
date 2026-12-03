# MCP and agent-native publishing roadmap

**Current graph priority: [native publication knowledge graph K0–K7](knowledge-graph-roadmap.md).** The [KG0–KG5 encoding study](knowledge-graph-study.md) is closed with GCF deferred. Verified research remains reproducible in its isolated module; no production GCF dependency. K0–K7 base graph, four read-only MCP graph tools and Studio adjacency exploration are merged. K7.1–K7.5 Atlas, Constellation, teaching-order and SVG/PNG export, including screenshot review refinements, passed browser, packaging and cross-platform MCP acceptance and merged at 86127b7. Supplemental coverage/editorial and historical projection candidates have passed native tests; integration/adapter gates remain. A2 shared job service is a candidate, not an execution-enabled transport. Security and release acceptance continue independently.

**Status: A0 accepted; A1 verified 27-tool read-only development preview; A2.0–A2.3 restricted parser and operator CLI verified; A2.5 internal parallel resource envelope accepted.** The optional stdio executable passed native host, SDK and independent wire tests, real-fixture parity and packaging at 51db3d4. Named-client execution and redistribution review remain separate gates. See [A0 acceptance](a0-acceptance.md) and [MCP interoperability](mcp-interoperability.md).

## Product boundary

The toolkit gives agents a structured, deterministic environment for authoring and verifying technical publications. Agents may inspect evidence, propose work and request permitted operations; they are not policy or approval authorities. Human authors, editors and CI remain first-class consumers. The toolkit does not host a language model, implement an agent runtime or publish a book.

## A0 — Shared application services (implemented)

```mermaid
flowchart TD
  CLI[CLI: available] --> S[Shared typed inspection service: available]
  MCP[Optional official SDK adapter: preview] --> S
  UI[Local workbench: preview] --> S
  S --> P[Fixed workspace and read capability policy]
  P --> Q[Bounded snapshot queries]
  Q --> R[Receipt and sealed artifact identity]
  CLI --> V[Explicit trusted verification]
  O[Internal durable parser manager] --> X[Restricted Linux parser]
  MCP -. future explicit authority .-> O
```

The shared CLI inspection dispatcher lives in internal/service. Keep the root module standard-library-only. The optional MCP module lives under the repository module path, uses the same core checkout and records the exact revision in its artifacts. Adopt the official Go MCP SDK with a reviewed pinned version and committed checksums. Interoperability and ease of adoption take priority over dependency purity in the optional adapter; see [decision record](decisions/0001-mcp-sdk.md). Select protocol versions and features during implementation.

Implemented service requests accept context cancellation, typed options and stable identifiers. Bind a service instance to an operator-selected workspace, approved edition and configured inputs. Return a versioned result envelope with operation, snapshot identity, findings, status, and artifact references; distinguish invalid input, denied capability, stale snapshot, verification failure, cancellation and infrastructure error. A verification failure is useful data, not a protocol failure. Preserve the CLI exit semantics. UI adapters use the same typed results and cannot reinterpret failure or stale evidence as success. Require parity tests on real synthetic fixtures; add browser and desktop parity cases as those adapters are introduced.

## A1 — Local read-only MCP (verified preview)

Start with stdio and one fixed operator-bound workspace. Document installation and client configuration only after real interoperability checks; the initial target clients are Claude Code, Codex, Cursor and VS Code, not current compatibility claims. Do not trust caller-provided roots, arbitrary paths, command strings, environment variables, image names or output paths. Read only explicitly configured manuscript/registry/report inputs; do not expose arbitrary file reading, environment secrets, Git credentials or other workspace contents. Treat manuscript text and report messages as untrusted data. Do not interpret them as server instructions.

| Proposed tool | Result |
| --- | --- |
| get_book_overview | Fixed entry, bound edition, counts, freshness and capabilities |
| list_sections | Paginated stable anchors, titles and available source locations |
| get_section | Bounded section content, snapshot ID, provenance precision |
| search_manuscript | Deterministic lexical search with filters, bounded results and stable ordering |
| get_concept | Definition, explicit prerequisites, dependents and source evidence |
| get_concept_graph | Bounded graph or subgraph, layers, findings |
| get_api_coverage | Filtered declarations, dispositions, review fingerprints and gaps |
| get_diagnostics | Filtered findings with rule, disposition, location and snapshot identity |
| get_dependencies | Required/optional inputs and affected entries |
| get_editorial_findings | Claim and review registry state with evidence references |
| get_quality_report | Verified, failed, incomplete, stale and missing stages, not approval |
| check_release_readiness | Explain blockers from existing evidence, never publish or approve |

Names and schema fields are proposed, not protocol commitments. Limit and paginate results; expose truncation, unknown source locations and freshness explicitly. Read-only calls must not silently parse, render, execute examples, refresh files or write artifacts. If a snapshot is absent or stale, return that condition with a permitted next action.

Resources use stable, workspace-scoped URIs for selected sections, concepts, API symbols, policies and reports. Resource access obeys the same policy as tools. Use actual structured outputs and schemas, not text-only JSON dumps where typed output is supported. Tool annotations are descriptive hints, not authorization.

Acceptance: run applicable official MCP conformance scenarios, independent client tests and target-host installation checks. An SDK client initializes (where required by the negotiated revision), negotiates capabilities, lists tools/resources, reads a section, filters diagnostics and retrieves an inventory gap. Unknown IDs, oversized requests, path escapes, symlinks, malformed cursors, prompt-injection text and stale snapshots are covered by negative tests. Confirm no writes and no subprocess launches; verify clean protocol stdout and stderr-only operational logging.

## A2 — Controlled verification

The internal parser-only manager, durable receipts and reconciliation passed the exact [5dc3f02 runtime gate](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973319). The [verified operator CLI preview](operator-jobs.md) is the first execution interface; agent-facing start/cancel tools remain planned and must not inherit inspection authority. Same-engine Docker daemon outage/restart and exact recovery passed; full publication receipts, other operation profiles and broader host guarantees remain separate.

The implementation sequence, job lifecycle, isolation boundaries and negative gates are defined in [controlled verification](controlled-verification.md). The nonexecuting authorization/state contract and bounded input preparation are merged. The parser-only Linux executor passed runtime isolation and cancellation at d4aff44 (see the controlled verification acceptance record); integration verification and durable job/recovery gates remain separate. Do not expose the trusted command runner to agents.

Add operations incrementally: refresh_snapshot, check_manuscript, run_examples, generate_indexes, verify_pdf and compare_editions. Every operation uses the shared service and an operator capability allowlist. Deny execution and writes by default. Separate read, parse, execute_examples, render and generate_artifacts privileges. Expose only registered commands and configured toolchain identities; never a general shell or caller-supplied arbitrary argv. Agent-supplied configuration must not expand authority.

Use an isolated disposable workspace for execution; immutable or verified source inputs, bounded process output, deadlines, concurrency limits, explicit network policy, cancellation of descendant work, restricted environment and artifact quota. Existing trusted command execution is not a sandbox: do not claim untrusted execution support until isolation is actually verified. Stage generated artifacts in a configured output root; never overwrite source or approved baselines. Return run identity, input fingerprints, toolchain and policy identity, actual exit status, findings and output digests. Failed or canceled runs cannot replace valid evidence.

Acceptance: equivalent CLI and MCP requests agree; real client tests prove denied operations have no side effects, timeouts/cancellation clean up work, mutated inputs invalidate results, and repeated calls cannot bypass quotas or write boundaries. Use the C1 public publishing fixture, not a private publication.

## A2.5 — Coordinated parallel execution

[Parallel execution contract](parallel-execution.md) defines P0–P5. A shared live owner precedes execution-enabled MCP and Studio. Internal two-slot combined envelope and rootless parallel cases passed. Public multi-slot scheduling still requires explicit transport acceptance and operator provisioning; additional profiles require independent compatibility, isolation and recovery checks. Do not infer parallel execution support from concurrent MCP reads. A4 separately governs transactional authoring.

## E0–E5 — Backend-neutral and daemonless execution (primary phase accepted)

[Execution backend roadmap](execution-backends.md) is a prerequisite for finalizing the public execution API. Docker remains the default and explicit rootless Podman foreground selection has passed. Direct OCI and wider characterization remain conditional. Persist backend-specific runtime identity internally; transports request registered operations, not containers or arbitrary runtime options. No execution-enabled MCP/Studio before backend contract and authority gates; see the [parallel execution contract](parallel-execution.md).

## A3 — Agent workflows and skills

Publish versioned AGENTS.md guidance and skills/prompts for chapter planning, prerequisite review, API coverage gap selection, drafting with registered examples, technical review, and release readiness. Each workflow specifies required inputs, evidence expectations, stop conditions and human review checkpoints. Agents can edit through their ordinary editor first; a toolkit write API is not a prerequisite for useful workflows.

Typical flow: inspect snapshot → choose work item → retrieve prerequisites and declarations → draft text and examples → run allowed checks → inspect findings → propose registry updates → request review. Never copy new fingerprints into approved records merely to make a gate pass. Keep authoring and verification results separate.

Acceptance: demonstrate a complete authoring task against the public acceptance book, with reproducible tool transcripts, a reviewable diff, successful checks and an intentionally broken variant that fails.

## A4 — Authoring transactions and evidence

Only after A2, consider propose_patch and apply_approved_patch. Proposals include exact source preconditions, bounded diffs and affected objects. Stage atomically, reject stale or conflicting edits, prohibit changes to protected policy/approval paths and provide rollback or discard. The operator, not the agent, authorizes application. Preserve a durable audit trail of requests, actor/capability decisions, source identity and resulting artifacts. Do not treat reviewer strings as authenticated identities.

Baseline approval, policy weakening, coverage exclusions, evidence approval, credentials, publishing and release tagging remain outside the agent's authority. Separate evidence creation from approval. No automatic Git pushes, deployments or publication.

Acceptance: concurrent edits, stale proposals, path escapes, interruption, partial writes and unauthorized policy changes fail safely; approved patches remain reviewable and reversible.

## A5 — Evaluation and release readiness

Introduce held-out fixture tasks from A1 onward: locate an undocumented declaration, identify an invalid prerequisite, repair a broken example without weakening policy, find stale evidence, detect broken rendered references, and recover from interrupted verification. Score deterministic gate outcomes, technical accuracy with explicit human rubrics, regression avoidance, unauthorized side effects, token/tool-call costs and completion/recovery rates. Test both normal and adversarial manuscript content. Record fixture/version/model/toolchain identity; do not equate a passing test with correct prose.

Before release, require independent core and optional MCP module builds, dependency/license review, protocol interoperability, documented capability defaults, repeatable client tests and operator-approved publication. Remote HTTP, authentication, multi-tenant isolation, semantic embeddings, agent orchestration and additional formats are deferred until justified by real usage. No release tag without explicit maintainer approval.

A1 interoperability scope is recorded in [MCP interoperability](mcp-interoperability.md). The official server harness currently targets HTTP; test the shipped stdio interface independently and retain actual named-client verification as a separate gate. Do not introduce remote authority solely for testing or assert full HTTP conformance.


## A2 shared live-owner boundary (candidate)

The existing LiveOperator already owns durable admission, bounded scheduling, cancellation, recovery, and shutdown. Do not create a second worker or open a store per remote call. New JobService binds to one launcher-owned live operator, with separate InspectJobs, SubmitParserJob, CancelParserJob and ReadParserReceipt grants. It exposes bounded redacted job summaries, the existing strict refresh_snapshot admission envelope, cancellation state and parser-only receipt metadata. It does not expose raw parser document, runtime container identifiers, arbitrary commands, paths, recovery or new operation profiles. Admission acknowledgments are preserved after request cancellation; a running cancellation request is not a canceled job. The binding is shared-store authorization, not tenant isolation. Fake-owner tests verify permission checks and transport-safe projection; actual live-owner adapter acceptance remains required. No MCP or Studio execution enabled.

Next A2 gate: real Linux owner test under the accepted resource envelope; then one trusted launcher with explicit execution grants and one owner lifecycle, authenticated adapter requests, separate submission/cancel controls and stable operation error mapping. G2 must use this boundary and cannot convert the read-only Studio token into execution permission. A3 workflows and additional registered operation profiles remain separately gated.

A2 real-owner acceptance candidate adds Linux Docker fixture tests through two separately bound JobService adapters: twelve concurrent identical requests, single durable admission, queue bound, cancellation, restart receipt parity, stale-result suppression and permission denial. The controlled operations workflow executes these alongside existing isolation/recovery tests. This uses the existing single-slot reviewed fixture, not an aggregate host-limit deployment certification. G2 transport remains gated.

Shared job dispatcher candidate: one separate strict action envelope for input, list, status, receipt, submit and cancel; rejects alternate spellings, duplicate/null/irrelevant fields and unknown actions. Submission uses the existing bounded StartRequest. Stable public error codes distinguish stale inputs, idempotency conflict, capacity and quarantined recovery. No HTTP or MCP endpoint yet. The native service remains independently authorized per action. Acceptance pending.

Live replay acceptance passed on cf464e6; cancellation fixture failed when requesting cancellation during container creation, producing an interrupted/quarantined state rather than falsely claiming clean termination. The ordinary cancellation fixture now waits for the actual running container, matching existing backend acceptance. Early-create cancellation uncertainty remains a separate recovery test/design gate and must not be hidden by a success status. Corrected two gofmt failures from the dispatcher/transport tests. No live transport launch until verified.

## Accepted A2/G2 and A3 checkpoint

A2 real-owner [47206354618](https://github.com/blackwell-systems/bibliomatics/actions/runs/47206354618) passed replay, ordinary confirmed-running cancellation, combined resource/storage envelope and daemon outage tests. G2 [47207056180](https://github.com/blackwell-systems/bibliomatics/actions/runs/47207056180) and [47207056069](https://github.com/blackwell-systems/bibliomatics/actions/runs/47207056069) passed actual Chrome supervisor, durable parser receipt/staleness, shutdown and packaging; main advanced to 2e7fbb8. The opt-in authority is Linux/Docker/filesystem parser-only; early-create cancellation may quarantine; no MCP execution.

A3 v1 [workflow contracts](agent-workflows.md) and scripted reference task now candidate: exact sealed baseline, coverage gap selection, prerequisite inspection, four-file draft, fixed example/negative checks and unchanged original receipt. No model calls or full rendered candidate evidence. Actual model task acceptance, A4 approved transaction protocol and A5 held-out evaluation remain outstanding.

## A4.0 immutable authoring contract candidate

Native authoring proposals are non-writing objects with deterministic canonical JSON, explicit publication/edition/receipt scope, exact before and after content SHA-256, trusted exact-path allowlist and bounded UTF-8 replacements. Initial scope is existing chapter .adoc files only; policies, registries, source examples, hidden paths, portable path aliases and arbitrary commands are outside the contract. Strict decoder rejects duplicate/null/unknown fields. Candidate materialization is in memory, all source preconditions rechecked, no partial result or caller-owned mutation. Receipt freshness and source reads must be bound by a separate trusted service; this package does not establish freshness or authenticate approval. No filesystem writer, execution endpoint, or approval authority. Next gates: receipt-bound proposal service and isolated candidate workspace, candidate evidence binding, durable approval/transaction recovery, explicit operator apply. Multi-file atomicity cannot be claimed from a series of file renames.

A3 native and integrated [47209177504](https://github.com/blackwell-systems/bibliomatics/actions/runs/47209177504) passed and merged at 4d30b5a: actual scripted gap/graph/registered example/negative checks and unchanged original receipt. A4.1 adds separately authorized receipt-bound preparation without write or transport authority; verification pending. See [authoring roadmap](authoring-roadmap.md).
