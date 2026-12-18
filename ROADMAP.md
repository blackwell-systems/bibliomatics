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

Rendering and verifying a large book in several reading themes, and again after every edit, dominates iteration time. Four issues track the work: [#49](https://github.com/blackwell-systems/bibliomatics/issues/49) (shared preparation, batch caching and bounded scheduling), [#51](https://github.com/blackwell-systems/bibliomatics/issues/51) (parallel and incremental pagination, PL0 to PL6 in the [research roadmap](docs/architecture/parallel-pagination-roadmap.md)), [#52](https://github.com/blackwell-systems/bibliomatics/issues/52) (native incremental AsciiDoc processing) and [#54](https://github.com/blackwell-systems/bibliomatics/issues/54) (faster, reusable and parallel verification). Everything below is opt-in, verified only on the public synthetic fixture on GitHub Actions, and not accepted for real editions. Each speedup counts only with output equivalent to an independent render. The existing sequential render path is unchanged. The renderer driver and `appearances` need a licensing review before any release that includes them. User documentation: [rendering](docs/guides/rendering.md) and [renderer maintenance](docs/guides/renderer-maintenance.md).

| Work item | Status | Next gate |
| --- | --- | --- |
| PL0 baseline and profile | [Hosted baseline](examples/pagination/results/hosted/README.md) through 2,013 pages. Profiling found a quadratic offset search in Vivliostyle Core, already fixed upstream in Core 2.46.0 (CLI 11.5.0 and later): on one runner CLI 11.6.1 renders 2,021 pages in 116 s against 814 s for 11.3.3. Upgrading replaces the research patch (PL5) | None; consumers that upgrade re-prove their editions |
| PL1 and PL2 partition and reconciliation | Partitioned and assembled layouts equivalent through 2,021 pages; stress cases equivalent at 2,023 pages ([50246700427](https://github.com/blackwell-systems/bibliomatics/actions/runs/50246700427)); [measurements](examples/pagination/results/partition/README.md) | Used by PL3 |
| #49 batch scheduling | `render-cache --plan` (candidate): dependencies in any order, resource classes, memory-aware admission with sustained-pressure aborts, process-group ownership that also stops detached browsers on Linux and macOS, and stable ports | Consumer Makefile integration, many-entry fixtures, host-wide admission |
| #49 P1 parse reuse | `parse`, `dependencies` and `check` can [reuse parse snapshots](docs/architecture/parser-validation.md#reuse-parse-snapshots) bound to their exact inputs; at 2,000 pages a reused `check` takes 0.111 s against 2.26 s fresh ([#49](https://github.com/blackwell-systems/bibliomatics/issues/49#issuecomment-7826070845)). Release checks always parse fresh | None |
| Renderer driver | Drives the unmodified Vivliostyle viewer in Chrome for Testing with Go post-processing ([design](docs/architecture/renderer-driver-design.md)). Equivalent to CLI 11.6.1 at 29, 109 and 515 pages on Linux with Chrome for Testing 152 and 159, and on macOS with 159, masking only dates and structure node IDs. A crashed tab or browser fails the render at once with a typed `CrashError`, with no retries (e7cc63f; failure contract in the design). Every print waits until the viewer reports a settled status (690e26a), re-proved at 29 and 109 pages ([50298670908](https://github.com/blackwell-systems/bibliomatics/actions/runs/50298670908), [50298674998](https://github.com/blackwell-systems/bibliomatics/actions/runs/50298674998)). Opt-in in `appearances` (`renderer.driver: "driver"`); used by `units render` | Equivalence at full scale, licensing review, then retiring the CLI hook path after maintainer approval |
| PL4 appearances | `bibliomatics appearances check\|render\|verify` (preview). The CLI hook path passes at 2,021 pages: five themes in 406.3 s against 725.2 s for separate renders ([50243690508](https://github.com/blackwell-systems/bibliomatics/actions/runs/50243690508)). On the driver, `derive: "roles"` lays out once with a sentinel palette and prints every theme from it; sentinels are matched by value, including the renderer's list-marker colors (92c0475), and every role-derived PDF is scanned for printed sentinel colors (cbf8c73). Roles pass at 2,021 pages: all 14 acceptance checks, no raster page differing on any of the three derived paths, sentinel scan passed, roles in 536 s against 849 s for five separate renders ([50290407419](https://github.com/blackwell-systems/bibliomatics/actions/runs/50290407419), f069160). The manifest times every step (1b19be4); at 2,021 pages printing took 38% of the roles render, layout 22%, the residue check 16% and edition comparisons 15%. The residue check is now narrow by default (full in acceptance), comparisons read the primary once, and the last restore is skipped (0b460f5, 991b91c); at 515 pages the narrow check takes 3.8 s against 18.2 s for the full walk ([50306961731](https://github.com/blackwell-systems/bibliomatics/actions/runs/50306961731)); about 410 s at 2,021 pages is an estimate, not yet measured | Measure roles at 2,021 pages with the speed changes; licensing review |
| PL3 incremental units | `units check` (static contract); `units render\|verify` (research preview on the driver), checked against CLI monolithic controls. Contract: suppressed folios, `@page :first`, multi-setter running strings, book-wide counters, an index after a page break, and a static cascade that evaluates `:has()`, attribute and structural selectors and every counter rule, including `none` (33b29cb). Section-mode index anchors are kept within a byte budget so destination names fit 127 bytes, and `units check` refuses longer names (090c8c7, 833c330). When another unit links into the last unit, for example a contents entry for the print index heading, the last unit is now probed in the first reconciliation round instead of failing with "no page for link target" (19004ca); its index-link design passes cold, after an edit and after a tail edit at 29 and 515 pages, with and without appearances ([50316899196](https://github.com/blackwell-systems/bibliomatics/actions/runs/50316899196), [50316919030](https://github.com/blackwell-systems/bibliomatics/actions/runs/50316919030), [50316936584](https://github.com/blackwell-systems/bibliomatics/actions/runs/50316936584), [50316953371](https://github.com/blackwell-systems/bibliomatics/actions/runs/50316953371)). Every declared page-reference form is now numbered and reconciled, style rules keyed on `href` keep matching in unit renders (rewritten by CSS tokens; unevaluable ones refused), the assembled edition has the renderer's outline, its language and document information come from a book-mode render, and a `placeholders` gate fails unresolved page references (6ea0087, 95c27a8, da41440); the acceptance compares outline and catalog with the control in every case and passes at 29 and 515 pages with and without appearances ([50329197991](https://github.com/blackwell-systems/bibliomatics/actions/runs/50329197991), [50329233913](https://github.com/blackwell-systems/bibliomatics/actions/runs/50329233913), [50329217618](https://github.com/blackwell-systems/bibliomatics/actions/runs/50329217618), [50329253408](https://github.com/blackwell-systems/bibliomatics/actions/runs/50329253408)). Exact structure parity: every structure role, `/NonStruct` included, equals the control's except for the overlaid folios, at 29 and 515 pages in every case ([50298851083](https://github.com/blackwell-systems/bibliomatics/actions/runs/50298851083), [50298867503](https://github.com/blackwell-systems/bibliomatics/actions/runs/50298867503), 690e26a). At 2,021 pages all 18 cases passed every gate before the structure-parity changes: cold 75.6 s against 160.9 s, a page-adding edit (3 of 14 units) 37.3 s against 165.6 s, an unchanged edition reused in 3.1 s ([50264300062](https://github.com/blackwell-systems/bibliomatics/actions/runs/50264300062), 68f1533) | Repeat at 2,021 pages under the current gates; a supported mode |
| PL3 units with appearances | One sentinel layout per unit, printed once per appearance and assembled per appearance; each output is compared with its own CLI monolithic render with exact structure and scanned for printed sentinel colors. Passes at 29 and 515 pages ([50298883477](https://github.com/blackwell-systems/bibliomatics/actions/runs/50298883477), [50298898929](https://github.com/blackwell-systems/bibliomatics/actions/runs/50298898929)), every derived theme reusing the primary's assembly. Derived assemblies and each output's checks now run concurrently (f97afa7): at 515 pages a cold build takes 64.7 s against 82.7 s before and an edit 24.6 s against 33.5 s ([50310022138](https://github.com/blackwell-systems/bibliomatics/actions/runs/50310022138), [50304748369](https://github.com/blackwell-systems/bibliomatics/actions/runs/50304748369)) | 2,021 pages; a supported mode |
| #54 verification performance | [Issue #54](https://github.com/blackwell-systems/bibliomatics/issues/54) and [design](docs/architecture/verification-performance-design.md): on a synthetic 2,021-page edition verification can cost more than rendering. Items 1 to 5 are implemented and pass the appearances acceptance at 29 pages on Chrome for Testing 152 and 159 and at 109 and 515 pages on 159, each with reports byte-identical to the sequential, uncached path ([50348382069](https://github.com/blackwell-systems/bibliomatics/actions/runs/50348382069), [50348382158](https://github.com/blackwell-systems/bibliomatics/actions/runs/50348382158), [50348396902](https://github.com/blackwell-systems/bibliomatics/actions/runs/50348396902), [50348412774](https://github.com/blackwell-systems/bibliomatics/actions/runs/50348412774), 036904d): `visual` compares PPM page ranges directly (cf8c0ff; at 2,021 pages 30.1 s against 165.0 s for the PNG path, [50322804043](https://github.com/blackwell-systems/bibliomatics/actions/runs/50322804043)) and runs ranges concurrently under memory admission (1a24a9e); `--receipts` reuses a stored result for an identical key, `--fresh` always runs (ffb9cfb); `--reference-cache` reuses the reference's page digests and edition snapshot (ecdd272); `appearances render` runs its gates concurrently under memory admission (b03486f). Edition comparisons also compare the outline and reading catalog (254728d) | Items 2 to 5 at 2,021 pages; item 6, targeted verification of re-rendered units for development only |
| PL6 acceptance and adoption | Planned | Opt-in consumer trial in the consumer's own workspace |
| #52 NP0 and NP1 | [Parser profile](examples/parsing/README.md) measured through 2,000 pages: parsing grows about linearly and stays under 0.5% of a render. The NP1 [desk survey](examples/parsing/np1-survey.md) shortlists acdc, asciidoc-parser and Asciidoctor.js 4.x; none parses incrementally | Differential measurement, not started |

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
