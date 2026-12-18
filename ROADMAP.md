# Roadmap

The publication engineering core and its public synthetic verification suite are operational. Prioritize real publishing requirements over expanding the architecture for its own sake.

## Current priority: adoption and publication intelligence

Feature freeze on infrastructure expansion: follow the [initial product scope and complexity budget](docs/architecture/product-scope.md). Prioritize observed first-use friction, real publication workflows, named MCP clients and release acceptance. Keep optional operator previews out of the ordinary author onboarding path.

Bibliomatics is a compiler-like verification and semantic inspection toolkit, not a replacement for Git or an agent runtime; a future hosted platform may compose the toolkit. See [ADR 0002: product scope](docs/decisions/0002-product-scope.md).

1. Exercise a substantial public technical publication, including real rendered editions, navigation and graph/coverage correctness. Record actual limitations and fix demonstrated defects.
2. Make installation, CLI, read-only MCP and Studio straightforward for a first-time author. Verify named MCP clients, accessibility and large-publication performance.
3. Evaluate independent agents on held-out authoring/review tasks using the CLI, ordinary editors and Git, measuring correctness, evidence use, regressions and cost. Test optional MCP interoperability separately; no MCP write or execution expansion is needed for local authoring.
4. Complete core distribution, security and artifact review; request explicit release approval. Optional profiles must not silently become prerequisites for the core.

K0–K7.5 visualization merged at 86127b7, supplemental coverage/editorial and historical projection at 37d0684, A2/G2 parser supervision at 2e7fbb8, and A3 scripted reference rehearsal at 4d30b5a. Preserve these acceptance records. Previously merged A4 proposal/staging/decision/revision primitives remain internal experimental capabilities; advanced unmerged application is archived pending revision-storage review. See [authoring scope](docs/authoring-roadmap.md).

**Maintenance-only experimental profiles:** existing Docker/rootless Podman controlled execution and filesystem/SQLite/PostgreSQL/AWS local-owner persistence remain available at their documented scope. No new backend, migration route, distributed scheduler, remote execution transport or desktop application without demonstrated consumer need and separate scope approval. Fix safety defects and retain existing regression checks. [#1](https://github.com/blackwell-systems/bibliomatics/issues/1) and [#2](https://github.com/blackwell-systems/bibliomatics/issues/2) remain open for the profiles to which they apply; no claim of broader deployment acceptance or implicit release authorization. No credentials or resources provisioned.

The KG0–KG5 study is closed with GCF deferred; the optional study and its reproduction workflow are archived at a pinned commit. Name migration N0–N3 and CLI modernization are accepted. No new production dependencies.

Observed adoption defect [#7](https://github.com/blackwell-systems/bibliomatics/issues/7): reproducible core builds, clean checkout byte identity and receipt replay regression implemented and exact CI passed at 94aadfe. Explicit quickstart-to-Studio helper smoke and downstream acceptance remain open. Preserve exact hashing and VCS provenance.

[Issue #8](https://github.com/blackwell-systems/bibliomatics/issues/8) is merged at 6b69ef491c90d07983cd2cef34c1551d856a17d2. Opt-in labelled/wrapped rows, unique source-anchor resolution, nondecreasing page labels, inspection of resolved destinations and explicit Docker doctor are implemented. Exact-head [native/parser/publishing/packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47616462344), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47616462323) and [knowledge graph](https://github.com/blackwell-systems/bibliomatics/actions/runs/47616462377) workflows passed. Required Poppler tests, real synthetic PDF fixtures, actual Docker scratch mount/cleanup and Studio browser export acceptance passed. The real consumer adoption and macOS/Colima doctor checks remain open; no release. See [PDF verification](docs/guides/pdf-verification.md) and the CLI doctor guide. Numeric verification supports contiguous decimal labels with explicit physical-page offset, not arbitrary numbering schemes or automatic index-region discovery.

## Large-publication rendering research

[Incremental rendering #49](https://github.com/blackwell-systems/bibliomatics/issues/49) addresses shared preparation and bounded build scheduling. A separate [parallel pagination and shared-layout roadmap (PL0–PL6)](docs/architecture/parallel-pagination-roadmap.md) tracks [#51](https://github.com/blackwell-systems/bibliomatics/issues/51): profile the renderer, explore partitioned layout and global reconciliation, incremental reuse, and theme geometry reuse. Investigate an upstream change or isolated renderer fork only when evidence justifies it. The [PL0 hosted baseline](examples/pagination/results/hosted/README.md) passed all five scales through 2,013 pages. Profiling then located the cost: a quadratic offset search in Vivliostyle Core. A research-only patch made a 2,021-page render 5.9x faster with equivalent output, and partitioned and assembled layouts are equivalent on the synthetic fixture ([measurements](examples/pagination/results/partition/README.md)). Upstream had already fixed the same search in Core 2.46.0: on one runner CLI 11.6.1 renders 2,021 pages in 116 s against 814 s for 11.3.3, so upgrading replaces the patch. At 2,021 pages incremental unit reuse (PL3) turns an edit into an 8 to 12 s render against about 150 s, and one layout printed per appearance (PL4) cuts five appearances from 726.7 s to 264.3 s, both equivalent on the synthetic fixture; PL4 now ships as `bibliomatics appearances` ([design](docs/architecture/geometry-reuse-design.md), acceptance through 515 pages; AGPL review before release), and `render-cache --plan` gained dependencies, resource classes and memory-aware admission (#49); next is PL3 as a supported mode.

[Native incremental AsciiDoc processing #52](https://github.com/blackwell-systems/bibliomatics/issues/52) starts with NP0, a [parser profile](examples/parsing/README.md) of the existing Asciidoctor path on the same public fixture. NP0 is measured through 2,000 pages: parsing grows about linearly and is a small share of rendering; includes and repeated parses across commands are the main costs.

For #49 P1, `parse`, `dependencies` and `check` can opt in to [reusing parse snapshots](docs/architecture/parser-validation.md#reuse-parse-snapshots) bound to their exact inputs, so a check loop parses each entry once per source state. Release checks always parse fresh. At 2,000 pages a `check` with a reused snapshot takes 0.111 s against 2.26 s fresh ([#49](https://github.com/blackwell-systems/bibliomatics/issues/49#issuecomment-7826070845)). The NP1 [desk survey](examples/parsing/np1-survey.md) shortlists acdc (Rust), asciidoc-parser (Rust) and Asciidoctor.js 4.x for a differential measurement; none offers incremental parsing, and a cold parse is already under 0.5% of a render.

## Documentation workstream

[Documentation roadmap D0–D11](docs/documentation-roadmap.md) runs alongside persistence and execution work. Prioritize first-time adoption, accurate status, reproducible examples and accessible navigation without changing runtime authority.

## Native CLI modernization

[CLI0–CLI4](docs/cli-roadmap.md) has accepted the standard-library command registry, structured discovery, generated reference, hierarchical help and Bash/Zsh/Fish/PowerShell 7 completion at tested scope. Existing command behavior and authority remain separate from metadata.

## Current implementation checkpoint

Consolidation [PR #3](https://github.com/blackwell-systems/bibliomatics/pull/3) merged at [ef43646](https://github.com/blackwell-systems/bibliomatics/commit/ef43646c5ce6840cae9611c83f3cca3416691368). The accepted head 0c865c8 passed [native](https://github.com/blackwell-systems/bibliomatics/actions/runs/47282212316), [publishing](https://github.com/blackwell-systems/bibliomatics/actions/runs/47282212441), [Docker](https://github.com/blackwell-systems/bibliomatics/actions/runs/47282212331), [Hugo](https://github.com/blackwell-systems/bibliomatics/actions/runs/47282212383) and [binary packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47282204468). Release publishing was skipped. Core dependency audit, A4 restoration, documentation migration and product minimization are complete. Production Go implementation is unchanged from the pre-consolidation main. Optional module evidence remains at prior exact checkpoints. Next: real adoption and release review.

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
| A2.3 | [Operator CLI verified preview](docs/operator-jobs.md) | MCP execution deferred; retain current isolation and recovery checks |
| G2 | Verified opt-in parser supervisor preview | Additional profiles, backend/provider and wider UI acceptance |
| A2.4 | Deferred additional operation profiles | Existing explicit trusted-local CLI/CI verification remains available |
| A2.5 | [Coordinated parallel execution](docs/parallel-execution.md): internal multi-slot runtime, storage and supervisor limits verified | Combined-envelope acceptance merged; public multi-agent transport remains gated |
| E0–E5 | [Execution backends](docs/execution-backends.md): primary foreground phase accepted | E3 conditional OCI feasibility; broader E4 characterization; public multi-slot control remains gated |
| P0–P5 | [Pluggable persistence](docs/persistence-roadmap.md): engineering complete (experimental) | [Deployment and release acceptance #2](https://github.com/blackwell-systems/bibliomatics/issues/2); broader migrations explicitly deferred |
| CLI0–CLI4 | [Native CLI](docs/cli-roadmap.md): registry, flags, help, four shell adapters, generated reference accepted | Wider platform and compatibility checks |
| D0–D11 | [Documentation](docs/documentation-roadmap.md): initial guides, examples, local Hugo and top-level self-verification accepted | Pinned screenshots, diagrams, anchors, accessibility, nested/flag coverage, deployment approval |
| N0–N3 | [Bibliomatics name migration](docs/name-migration.md): merged source/repository migration | Maintainer release and redistribution review; external integrations as applicable |
| KG0–KG5 | [Encoding feasibility](docs/knowledge-graph-study.md): closed, GCF deferred | Archived; no active study workflow or codec dependency |
| K0–K7 | [Native publication knowledge graph](docs/knowledge-graph-roadmap.md): K0–K7.5 merged and integrated acceptance passed | Large-publication and supplemental evidence/historical transport gates |
| A3 | Scripted reference rehearsal accepted | Independent model evaluation |
| A4.0–A4.3 | Accepted internal proposals, staging, review and local decisions | Authenticated authority and deployment acceptance remain gated |
| A4.4a/b | Merged internal ledger and candidate content retention | Storage redesign; advanced application archived, not accepted |
| A4.5/G4 | Planned Studio evidence-bound proposal review | Concrete workflow and separate transport/authority acceptance |
| A5 | Outstanding: held-out agent evaluation | Real model transcripts and correctness rubric |
| R0 | No release | Explicit maintainer approval and distribution gates |
| G3/G5 | Deferred | Demonstrated need and explicit scope decision |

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
| A0 | Shared typed application services | CLI, MCP and workbench share cancellation-aware operations, typed findings and explicit capability policy; equivalent requests produce equivalent results. |
| A1 | Local read-only MCP | Optional official Go MCP SDK module, stdio, fixed operator workspace, bounded snapshot queries, resources, interoperability and client integration tests; no subprocesses or writes. |
| A2 | Controlled verification | Operator-approved parser/example/render execution, fixed toolchain identities, isolated work, quotas, cancellation, fresh evidence and auditable results. |
| A3 | Agent skills and workflows | Versioned authoring, review and coverage workflows exercised against the public acceptance book. |
| A4 | Evidence-bound authoring | Preserve proposals, staging and review; reassess revision retention and application against Git and existing persistence. |
| A5 | Agent evaluations | Held-out tasks measuring technical correctness, regressions, permission boundaries, recovery, resource usage and CLI/MCP parity. |
| R0 | Public release | Verified packaging, redistribution review, published contracts and explicit maintainer approval; core, optional MCP and Studio may release separately. |

See [MCP and agent roadmap](docs/agent-roadmap.md) for concrete contracts and acceptance tests. A0 is technically accepted for fixed-workspace adapters (482be4b, [integrated CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47034588553)); the [shared inspection services](docs/shared-services.md) record the contracts and [A0 acceptance audit](docs/a0-acceptance.md) records the verification and scope boundaries.

## Visual workbench and desktop milestones

| ID | Work | Prerequisites | Exit criteria |
| --- | --- | --- | --- |
| G0 | Read-only local web workbench | A0 | One fixed workspace; current-evidence overview, manuscript, diagnostics, concepts and coverage views; local transport security and real browser tests. |
| G1 | Interactive inspection | G0 | Graph navigation, dependency impact, index/PDF inspection, side-by-side edition views and bounded large-book navigation. |
| G2 | Authorized verification controls | G0, A2 | Shared capability-gated operation manager, bounded logs, cancellation, fresh evidence and CLI/MCP/GUI parity. |
| G3 | Deferred desktop shell | Demonstrated need | Browser workbench is the default. |
| G4 | Planned evidence-bound proposal review | A3 real workflow and A4 boundary review | Review exact candidate evidence and diff; separate acceptance before any approval or apply authority. |
| G5 | Deferred authoring affordances | Demonstrated need | Ordinary editor and Git remain the authoring workflow. |

See [Studio roadmap](docs/studio-roadmap.md) for security, architecture, acceptance tests and desktop decision gates. Start A1 and G0 independently once A0 is ready; do not build a second engine or duplicate frontend. The core CLI remains dependency-free. The [optional MCP module](mcp/README.md) is a verified development preview pending named-client and redistribution review; the [Studio workbench](docs/studio.md) is a verified G0/G1 development preview with recorded browser and large-snapshot service tests. See [Studio acceptance](docs/studio-acceptance.md). No release tag is created by ordinary development.

## Public adoption gates

Before calling an interface publicly supported, provide tested installation instructions, a runnable example, version/OS compatibility information, troubleshooting, and documented security boundaries. A1 must prioritize interoperable client configurations and independent protocol/conformance tests over zero dependencies in the optional adapter. Build and test native packages on the target hosts before claiming platform support. Keep diagrams, CLI reference, changelog and acceptance records updated in the same changeset as behavior changes. See [documentation maintenance](docs/documentation.md) and [MCP SDK decision](docs/decisions/0001-mcp-sdk.md).

See [handoff](HANDOFF.md) for the precise development checkpoint.

## Historical persistence checkpoints

Historical implementation notes below preserve the state at their cited checkpoints; any candidate, pending or next-work wording in those notes is superseded by the current status above and the master roadmap.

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


### Staged manuscript navigation

A demonstrated consumer requirement is cross-references to approved future sections. Implement explicit planned destinations using existing parser events, draft/release checks and native graph. Synthetic acceptance must demonstrate draft success, unknown-target failure, release failure, automatic resolution and draft-only render behavior. No extra service, runtime dependency or placeholder manuscript.
