# Roadmap

The publication engineering core and its public synthetic verification suite are operational. Prioritize real publishing requirements over expanding the architecture for its own sake.

## Current priority: native knowledge graph engineering and production readiness

The primary foreground [Docker and rootless Podman phase](docs/execution-backends.md) is accepted. Docker remains the default; Podman is an explicit Linux single-slot foreground option.

**P0–P5 persistence engineering: complete at bounded experimental scope.** Default filesystem state/artifacts, optional SQLite and PostgreSQL local-result profiles, AWS DynamoDB/S3 generations with explicit local or S3 result profiles, and one-way offline onboarding from filesystem into fresh SQLite, PostgreSQL or AWS local-result destinations. Restricted activation resume is available only for a durably retired source and exactly verified inert destination. The default module remains standard-library-only. Scratch and execution ownership remain local. No universal migration matrix, reverse migration, automatic takeover or distributed runtime fencing. See [persistence profiles](docs/persistence-profiles.md), [persistence roadmap](docs/persistence-roadmap.md) and [migration](docs/persistence-migration.md).

Outstanding production acceptance is tracked in [#2](https://github.com/blackwell-systems/bibliomatics/issues/2): actual PostgreSQL server restart, authorized live AWS and IAM evidence, version/physical accounting, dependency/security/notices, supported distribution and explicit release approval. Whole-host resource envelope remains [#1](https://github.com/blackwell-systems/bibliomatics/issues/1). These are release gates, not additional P0–P5 features. No resources or credentials are requested or provisioned.

Prioritize release/security review, named-client MCP acceptance and shared execution authority, documentation quality and then planned Studio supervision. Do not expand provider or migration scope without demonstrated demand.



**Current graph priority: [native publication knowledge graph K0–K7](docs/knowledge-graph-roadmap.md).** The [KG0–KG5 encoding study](docs/knowledge-graph-study.md) is closed with GCF deferred. Verified research remains reproducible in its isolated module; no production GCF dependency. K0–K7 base graph, four read-only MCP graph tools and Studio adjacency exploration are merged. K7.1–K7.5 Atlas, Constellation, teaching-order and SVG/PNG export, including screenshot review refinements, passed browser, packaging and cross-platform MCP acceptance and merged at 86127b7. Supplemental coverage/editorial and native historical projection are merged at 37d0684; historical archive transport remains gated. A2 shared live-owner and G2 optional Linux/Docker/filesystem parser supervisor passed real-owner/browser and packaging gates and merged at 2e7fbb8. A3 reference workflow acceptance is next. Security and release acceptance continue independently.

The [Bibliomatics name migration](docs/name-migration.md) is merged; renamed native and MCP binaries have passed subsequent packaging rehearsals. Preserve versioned internal identifiers and historical evidence. Public release still requires explicit authorization.

## Documentation workstream

[Documentation roadmap D0–D11](docs/documentation-roadmap.md) runs alongside persistence and execution work. Prioritize first-time adoption, accurate status, reproducible examples and accessible navigation without changing runtime authority.

## Native CLI modernization

[CLI0–CLI4](docs/cli-roadmap.md) has accepted the standard-library command registry, structured discovery, generated reference, hierarchical help and Bash/Zsh/Fish/PowerShell 7 completion at tested scope. Existing command behavior and authority remain separate from metadata.

## Current implementation checkpoint

Persistence implementation checkpoint: [c68c379](https://github.com/blackwell-systems/bibliomatics/commit/c68c3797f144b83078d255016fd5141a88708f95), with native PostgreSQL CLI acceptance on [837f778](https://github.com/blackwell-systems/bibliomatics/commit/837f7780b7bb644c1ab59175103bf582131d1703). See [handoff](HANDOFF.md) for exact evidence. This is not a release tag.

| Milestone | Status | Remaining gate |
| --- | --- | --- |
| C0–C4 | Technical acceptance | Maintainer artifact review and release decision |
| A0 | Accepted shared inspection | Maintain adapter parity |
| A1 | 27-tool read-only MCP preview | Named-client runtime and redistribution review |
| G0/G1 | Verified local Studio preview | Wider browser/accessibility and large-publication review |
| A2.0 | Verified operation contract | Keep execution authority separate from reads |
| A2.1 | Verified restricted Linux parser | Supported-host limits; same-engine daemon outage/restart verified |
| A2.2 | Verified internal durable parser manager | Operator recovery and full publication receipt scope |
| A2.3 | [Operator CLI verified preview](docs/operator-jobs.md); MCP controls planned | Shared live owner, explicit authority and client acceptance |
| G2 | Verified opt-in parser supervisor preview | Additional profiles, backend/provider and wider UI acceptance |
| A2.4 | Planned additional operation profiles | Each example/index/render/PDF privilege separately verified |
| A2.5 | [Coordinated parallel execution](docs/parallel-execution.md): internal multi-slot runtime, storage and supervisor limits verified | Combined-envelope acceptance merged; public multi-agent transport remains gated |
| E0–E5 | [Execution backends](docs/execution-backends.md): primary foreground phase accepted | E3 conditional OCI feasibility; broader E4 characterization; public multi-slot control remains gated |
| P0–P5 | [Pluggable persistence](docs/persistence-roadmap.md): engineering complete (experimental) | [Deployment and release acceptance #2](https://github.com/blackwell-systems/bibliomatics/issues/2); broader migrations explicitly deferred |
| CLI0–CLI4 | [Native CLI](docs/cli-roadmap.md): registry, flags, help, four shell adapters, generated reference accepted | Wider platform and compatibility checks |
| D0–D11 | [Documentation](docs/documentation-roadmap.md): initial guides, examples, local Hugo and top-level self-verification accepted | Pinned screenshots, diagrams, anchors, accessibility, nested/flag coverage, deployment approval |
| N0–N3 | [Bibliomatics name migration](docs/name-migration.md): merged source/repository migration | Maintainer release and redistribution review; external integrations as applicable |
| KG0–KG5 | [Encoding feasibility](docs/knowledge-graph-study.md): closed, GCF deferred | Optional follow-up evidence; upstream GCF #17 |
| K0–K7 | [Native publication knowledge graph](docs/knowledge-graph-roadmap.md): K0–K7.5 merged and integrated acceptance passed | Large-publication and supplemental evidence/historical transport gates |
| A3–A5 | Planned workflows, editing and evaluation | Held-out evaluation and human approval |
| R0 | No release | Explicit maintainer approval and distribution gates |
| G3–G5 | Planned/optional | Desktop evaluation and demonstrated authoring need |

A2 evidence: [operation/runtime tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973319), [core regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973396), [MCP regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973260). See [controlled verification](docs/controlled-verification.md) for the precise scope. Aggregate container enforcement and actual daemon outage/restart passed [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47100830123), [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47100829514) and [MCP packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47100829585). Dedicated filesystem admission, physical exhaustion, and concurrent storage-pressure tests passed [storage acceptance](https://github.com/blackwell-systems/bibliomatics/actions/runs/47104355810). Supervisor limits passed [systemd acceptance](https://github.com/blackwell-systems/bibliomatics/actions/runs/47104966902). Combined-envelope runtime passed [actual combined acceptance](https://github.com/blackwell-systems/bibliomatics/actions/runs/47105866220); all required packaging gates passed and this checkpoint is merged. [Issue #1](https://github.com/blackwell-systems/bibliomatics/issues/1) tracks the broader host boundary, including provisioning and limitations. Parser-only receipts are not full publication evidence. No MCP execution authority is enabled; optional Studio parser supervision requires a separate explicit grant.

## Implemented and verified

| Capability | Evidence |
| --- | --- |
| Native Go core and unified CLI | Main-branch Go tests, race checks, vet and cross-compilation |
| Policies, diagnostics, typed configuration | Native regression tests |
| Language adapters and trusted execution | Native command tests and executed Go fixture |
| Semantic document model and edition-aware include extraction | Real Asciidoctor fixtures; parser catalog anchors and inline conversion events |
| Native isolated parser command | Shared Docker audit boundary and semantic snapshot validation |
| Canonical parser-backed checks and dependencies | Real Docker fixtures for both editions, assets, failures and strict editorial declarations |
| Editorial registries and dependency tracking | Parser-derived structure and end-to-end checks |
| Conventional interdocument references and optional inputs | Target-anchor checks, transitive dependency closure and absent-file fingerprints |
| Nested AsciiDoc table traversal, include-directive provenance and deferred inline ownership | Real parser fixtures with source attribution |
| PDF edition consistency and byte reproducibility comparisons | Distinct real PDFs, text/dimension/destination mutations and exact digest checks |
| PDF preflight and named-destination expectations | Real two-page PDF; positive and negative Poppler tests |
| Internal PDF link resolution and numeric print-index reconciliation | Real three-page PDF with qpdf object inspection, ordered decimal labels and explicit column regions |
| Language-neutral inventory reconciliation and Go provider | Synthetic multi-language scope tests and installed standard-library export data |
| Shared concept dependency graph | Deterministic topological layers, explicit events and DOT export |
| Indexes, quality reports, render cache and visual comparison | Native tests and public quickstart |
| Embedded Asciidoctor extensions and isolated audit | Real Docker smoke test |
| Public publishing acceptance | Real Vivliostyle light/dark PDFs, index/links checks, negative regressions and independently finalized identical PDF bytes ([verified run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47018273313)) |
| Binary release workflow | Implemented; not yet exercised by an approved release tag |

## Core completion: required before new interfaces

The verified core is operational, not yet release-certified. The C0–C4 technical gates have enabled shared services and preview development; maintainer review and release authorization remain separate. The following table records the original core acceptance criteria.

| ID | Milestone | Exit criteria | Status |
| --- | --- | --- | --- |
| C0 | Release verification and packaging | Full native and Docker suites run on the release ref; the same six-target package job runs on branch pushes and in a nonpublishing rehearsal; checksums, native smoke test and build identity recorded. | Complete: integrated rehearsal and downloaded-artifact checks passed |
| C1 | Representative public publishing pipeline | Self-contained multi-chapter publication; real inventory, executable examples, concepts, indexes, actual paged-media rendering with named destinations and numeric index verification, two themes, uncached repeat builds and negative regressions. Pin renderer/toolchain; record actual artifacts. | Automated fixture and release gate verified; maintainer review pending |
| C2 | Evidence integrity | Bind reports to source/dependency snapshots, edition, policy and toolchain identity; detect missing, stale, failed and incomplete stages; never infer approval. Test mutations and interrupted builds. | Run-level receipts and bound quality verified on main |
| C3 | Core safety and contract closure | Bound parser output and graph traversal, validate source attribution and duplicate anchors, enforce workspace paths, make unsupported required cases explicit, and audit trust/redistribution boundaries. | Safety limits and provenance verified on main; distribution review recorded |
| C4 | Core acceptance | All required checks pass on the same commit, documentation matches actual commands, package rehearsal succeeds, and real-render artifacts receive explicit maintainer review. | Integrated rehearsal passed; maintainer authorized A0 technical development, not release |

### Scope discipline

Exact inline macro offsets, complete selected-line mapping, promoted API members, additional providers, custom reference mappings, full layout diagnostics and accessibility are tracked as extensions unless required by the supported acceptance fixture or necessary to prevent false verification. Do not claim support outside documented contracts. No second manuscript parser, no generalized renderer, and no model runtime.

## Shared services and agent-native milestones

| ID | Work | Exit criteria |
| --- | --- | --- |
| A0 | Shared typed application services | CLI, future MCP and workbench share cancellation-aware operations, typed findings and explicit capability policy; equivalent requests produce equivalent results. |
| A1 | Local read-only MCP | Optional official Go MCP SDK module, stdio, fixed operator workspace, bounded snapshot queries, resources, interoperability and client integration tests; no subprocesses or writes. |
| A2 | Controlled verification | Operator-approved parser/example/render execution, fixed toolchain identities, isolated work, quotas, cancellation, fresh evidence and auditable results. |
| A3 | Agent skills and workflows | Versioned authoring, review and coverage workflows exercised against the public acceptance book. |
| A4 | Evidence and authoring transactions | Reviewable patches, snapshot preconditions, atomic application, human-controlled approvals and recovery. |
| A5 | Agent evaluations | Held-out tasks measuring technical correctness, regressions, permission boundaries, recovery, resource usage and CLI/MCP parity. |
| R0 | Public release | Verified packaging, redistribution review, published contracts and explicit maintainer approval; core, optional MCP and Studio may release separately. |

See [MCP and agent roadmap](docs/agent-roadmap.md) for concrete contracts and acceptance tests. A0 is technically accepted for fixed-workspace adapters (482be4b, [integrated CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47034588553)); the [shared inspection services](docs/shared-services.md) record the contracts and [A0 acceptance audit](docs/a0-acceptance.md) records the verification and scope boundaries.

## Visual workbench and desktop milestones

| ID | Work | Prerequisites | Exit criteria |
| --- | --- | --- | --- |
| G0 | Read-only local web workbench | A0 | One fixed workspace; current-evidence overview, manuscript, diagnostics, concepts and coverage views; local transport security and real browser tests. |
| G1 | Interactive inspection | G0 | Graph navigation, dependency impact, index/PDF inspection, side-by-side edition views and bounded large-book navigation. |
| G2 | Authorized verification controls | G0, A2 | Shared capability-gated operation manager, bounded logs, cancellation, fresh evidence and CLI/MCP/GUI parity. |
| G3 | Optional desktop shell | G1 | Evaluate Wails and alternatives; reuse frontend; native workspace UX; real platform tests and distribution review. |
| G4 | Agent supervision and review | G2, A4 | Reviewable proposals and diffs, current evidence, explicit human decisions and recovery, with held-out evaluation. |
| G5 | Optional authoring affordances | G4 and demonstrated demand | External editor integration first; no proprietary format or general-purpose editor. |

See [Studio roadmap](docs/studio-roadmap.md) for security, architecture, acceptance tests and desktop decision gates. Start A1 and G0 independently once A0 is ready; do not build a second engine or duplicate frontend. The core CLI remains dependency-free. The [optional MCP module](mcp/README.md) is a verified development preview pending named-client and redistribution review; the [Studio workbench](docs/studio.md) is a verified G0/G1 development preview with recorded browser and large-snapshot service tests. See [Studio acceptance](docs/studio-acceptance.md). No release tag is created by ordinary development.

## Public adoption gates

Before calling an interface publicly supported, provide tested installation instructions, a runnable example, version/OS compatibility information, troubleshooting, and documented security boundaries. A1 must prioritize interoperable client configurations and independent protocol/conformance tests over zero dependencies in the optional adapter. Build and test native packages on the target hosts before claiming platform support. Keep diagrams, CLI reference, changelog and acceptance records updated in the same changeset as behavior changes. See [documentation maintenance](docs/documentation.md) and [MCP SDK decision](docs/decisions/0001-mcp-sdk.md).

See [handoff](HANDOFF.md) for the precise development checkpoint.

## Historical persistence checkpoints

The following entries preserve evidence at the time of each checkpoint. The status above supersedes older candidate language.

### AWS local-owner and active-loss acceptance

The stateful conformance integration [e792109](https://github.com/blackwell-systems/bibliomatics/commit/e79210957adddc47596f5c4675533c89f00723b3) passed AWS, SQLite, rootless Podman and packaging. The local-manager candidate [d3009f6](https://github.com/blackwell-systems/bibliomatics/commit/d3009f6e831bafad9999445b6162b27f4a6731b5) passed all seven regression gates, including [real Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47174509556). Active-loss follow-up [fe258b5](https://github.com/blackwell-systems/bibliomatics/commit/fe258b55f80a54ccb5cf901d4b5ba99911de489d) passed [AWS integration](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175072879) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175069387). The actual logs confirm interrupted durable history, no success evidence, exact replay and exact container-absence reconciliation after simulated AWS transport loss. Merged at restricted experimental local-owner Docker scope; artifacts and scratch remain local. No live service behavior, public launcher, distributed ownership, automatic takeover, physical accounting or release is accepted. Native budget harness and remote-result/orphan acceptance are recorded below.

### Accepted AWS remote-result profile

[529caad](https://github.com/blackwell-systems/bibliomatics/commit/529caad283d6cf9ad2c4a8f6a799be6dc31f7fe3) passed all seven checks: [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156229), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156242), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156254), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156264), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156485), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156331) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156227). The separately bound S3-result profile is merged at experimental internal scope. Real Docker plus stateful AWS SDK doubles verify complete bounded inventory, immutable publication, exact receipt/replay, wrong-profile refusal, corruption quarantine, lost object acknowledgement and terminal pointer failure. Both orphan fixtures retain charged results without granting success and return exact interrupted replay. Local-result profile identity is preserved; no migration or distributed ownership. Live AWS behavior, real IAM, version/physical storage accounting, optional executable acceptance, further migration routes and supported distribution remain separate gates. No resources provisioned or release authorized.

### Combined persistence tooling candidate

This candidate retains the accepted main source and integrates three independent follow-ups while preserving their commit ancestry:

- [AWS jobs executable](https://github.com/blackwell-systems/bibliomatics/commit/1a488cfabb77a78c41193c3b1b1f461f897355e2): explicit experimental provider and fixed local/S3 result profile, trusted restricted credentials, endpoint override refusal and redacted errors. AWS contract/build/Docker, SQLite and PostgreSQL checks passed on this source; other checks and combined acceptance remain separate.
- [SQLite migration and activation resume](https://github.com/blackwell-systems/bibliomatics/commit/309e502d0eeef2f22fe56d4d1ce9d6959d9e3107): explicit filesystem-to-SQLite command and separately authorized activation resume only after exact durable retirement and inert-destination verification. Never retry, reseed, restore the source or remove an existing destination lock. Controlled operations, AWS and PostgreSQL passed; native SQLite and remaining checks are not yet accepted.
- [Filesystem-to-PostgreSQL migration](https://github.com/blackwell-systems/bibliomatics/commit/95140cf773e3284dfb285d2a8ed44b461d1dd5bd): internal fresh restricted TLS scope, historical generation seeding, pending local owner inode and create-only publication after durable retirement. Native and combined acceptance pending; no public PostgreSQL migration command or remote activation-resume path.

All three are candidates until combined native, controlled, rootless, MCP and packaging gates pass. The [external AWS acceptance checklist](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) remains separate: no live resources, IAM evidence, production distribution, automatic recovery, universal migration matrix or physical billing/accounting acceptance is implied.

See [persistence profile and migration scope](docs/persistence-profiles.md) for the current compatibility matrix, evidence and explicit exclusions. Remote migration and activation-resume passed primary AWS SDK-double Docker and native PostgreSQL tests on d4b7133 ([AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179439846), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179439717)); strict Go formatting regressions were corrected on c68c379. A separate built PostgreSQL CLI cutover acceptance step now verifies actual source retirement, exact replay/result and fresh execution. Combined regression and new executable acceptance remain pending.
