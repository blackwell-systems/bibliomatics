# Development handoff

This is a pre-release development checkpoint, not release approval. For earlier checkpoints see [historical handoff](HANDOFF-HISTORY.md), Git history and the linked acceptance records. Persistence implementation acceptance is recorded below. This is not a release tag.

## Current state

For [parallel pagination #51](https://github.com/blackwell-systems/bibliomatics/issues/51), start with the [agent handoff](docs/architecture/parallel-pagination-handoff.md) and the [measurements](examples/pagination/results/partition/README.md).

- **Root cause found.** Profiling showed that renderer layout is quadratic in document length because of one offset search in Vivliostyle Core.
- **Research patch.** The `offset-walk` patch (research only, digest-checked, AGPL ledger in the [roadmap](docs/architecture/parallel-pagination-roadmap.md#findings-to-date-and-patch-ledger)) cut a 2,021-page monolithic render from 816 s to 139 s, with output equivalent under every edition rule ([run 50061441994](https://github.com/blackwell-systems/bibliomatics/actions/runs/50061441994)).
- **Partitioning.** Spine partitioning with reconciliation or splicing is equivalent through 2,021 pages.
- **Assembled units.** Equivalent at 2,013 pages: 223 s against 872 s unpatched, and 59 s against 96 s with the patch.
- **PL0 controls.** Front-matter roman labels and paged footnotes pass in light and dark. Spine layouts refuse uncounted front matter.
- **Upstream fix.** The same cost is fixed upstream in Core 2.46.0 (CLI 11.5.0 and later). At 2,021 pages on one runner CLI 11.6.1 renders in 116 s against 814 s for 11.3.3, and its spliced spine and assembled units are equivalent ([run 50201503807](https://github.com/blackwell-systems/bibliomatics/actions/runs/50201503807)). Upgrading replaces the patch; output differs slightly from 11.3.3, so consumers re-prove.
- **PL3.** Incremental unit reuse is equivalent through 2,021 pages; there a same-length edit re-renders one unit in 6.4 s against 139 s monolithic ([run 50215333318](https://github.com/blackwell-systems/bibliomatics/actions/runs/50215333318)). With folio overlay, stable index anchors, tagged assembly and two workers, every edit at 2,021 pages takes 8 to 12 s against about 150 s monolithic, and an empty cache and a shared style change also win ([run 50224504873](https://github.com/blackwell-systems/bibliomatics/actions/runs/50224504873)).
- **PL4.** One layout printed per appearance is equivalent per theme through 2,021 pages, 30% faster for two themes ([run 50212215638](https://github.com/blackwell-systems/bibliomatics/actions/runs/50212215638)). With five appearances at 2,021 pages it saves 64% (726.7 s to 264.3 s, [run 50227158079](https://github.com/blackwell-systems/bibliomatics/actions/runs/50227158079)); the [productization design](docs/architecture/geometry-reuse-design.md) is next.
- **PL4 v1 shipped on main:** `bibliomatics appearances check|render` (f749605 to fd61189), acceptance passing through 515 pages ([run 50242632848](https://github.com/blackwell-systems/bibliomatics/actions/runs/50242632848)); AGPL review of the hook before any release.
- **#49 plan scheduling on main:** `render-cache --plan` dependencies, resource classes, memory-aware admission, process-group ownership and stable ports (befb016, 66d1ceb); descendant tracking that stops detached browsers on Linux and macOS, and a configurable abort level (90d139c); native CI green.
- **Decisions (maintainer):** the PL3 [units design](docs/architecture/incremental-units-design.md) is approved; an own renderer driver around the unmodified Vivliostyle viewer is designed first, then `units` is built on it.
- **Open:** PL4 full-scale acceptance (`verify --manifest` done); the renderer driver (design approved; D0 equivalent to the CLI at 29 pages, larger scales running), including a role-based (sentinel palette) appearance transform, because common theme-stylesheet patterns are refused by the value-based v1 contract; PL3 preparation (section-local index anchors option, static `units check`) in progress, then PL3 as a supported mode; PL2 stress cases at 515 and 2,021 pages; memory-aware worker admission (#49).
- **Evidence:** [#51 updates](https://github.com/blackwell-systems/bibliomatics/issues/51#issuecomment-7806573480).
- **Main commits:** the main commits carrying this work run from d168203 through a01d705, plus this documentation update. No release or production pin change.

[#52](https://github.com/blackwell-systems/bibliomatics/issues/52) NP0 is measured: the [parser profile](examples/parsing/README.md) on the same fixture through 2,000 pages, [run 50047915455](https://github.com/blackwell-systems/bibliomatics/actions/runs/50047915455).
- **Scaling.** Parsing grows about linearly, 2.43 s at 68,000 words, under 0.5% of a monolithic render.
- **Includes** add about 1 ms each.
- **Re-parsing.** `dependencies` and `check` each parse again; parse-once reuse under #49 addresses this. The NP1 [desk survey](examples/parsing/np1-survey.md) shortlists acdc, asciidoc-parser and Asciidoctor.js 4.x for measurement (nothing built or run yet); no maintained standard-library-only Go parser exists.

[#49](https://github.com/blackwell-systems/bibliomatics/issues/49): the first increment is merged as [PR #50](https://github.com/blackwell-systems/bibliomatics/pull/50) at 86083ca (batch render scheduling).
- **Batch scheduling.** `render-cache --plan` runs with a bounded continuous worker pool, ownership and cancellation.
- **Benchmarks.** The public six-PDF benchmark and the multi-theme pagination batch both run (`examples/render-batch`).
- **Results.** At 2,021 pages, three themes, patched renderer:
  - cold sequential 284 s;
  - warm 0.014 s;
  - three workers 151 s;
  - a single-theme edit re-renders only that theme;
  - an interrupted build resumes with identical output.
- **Parse reuse.** Opt-in reuse of parse snapshots, bound to their exact inputs, is on main (cae03d8, 89e8d5c). Release and baseline checks always parse fresh.
- **Open:** many-entry fixtures, diagram and tool stages, host-wide admission, detached descendants, and consumer Makefile integration.

[#53](https://github.com/blackwell-systems/bibliomatics/issues/53) proposes a "potentially affected" revalidation state propagated along declared concept edges, with impact provenance; it needs a scope decision.

[Issue #8](https://github.com/blackwell-systems/bibliomatics/issues/8) is merged at 6b69ef491c90d07983cd2cef34c1551d856a17d2. Opt-in labelled/wrapped rows, unique source-anchor resolution, nondecreasing page labels, inspection of resolved destinations and explicit Docker doctor are implemented. Exact-head [native/parser/publishing/packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47616462344), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47616462323) and [knowledge graph](https://github.com/blackwell-systems/bibliomatics/actions/runs/47616462377) workflows passed. Required Poppler tests, real synthetic PDF fixtures, actual Docker scratch mount/cleanup and Studio browser export acceptance passed. The real consumer adoption and macOS/Colima doctor checks remain open; no release. See [PDF verification](docs/guides/pdf-verification.md) and the CLI doctor guide. Numeric verification supports contiguous decimal labels with explicit physical-page offset, not arbitrary numbering schemes or automatic index-region discovery.

Parser failure propagation and direct parser scratch portability fixes at 083392e passed exact native/publishing/parser/package CI 47599975519. #5 closed; #6 has a reported real Colima success with BIBLIOMATICS_PARSER_TMPDIR under the checkout and ordinary TMPDIR (issue #7); complete recorded mount/cleanup acceptance remains open. #7 path-dependent CLI digest: reproducible documented/CI builds now use CGO_ENABLED=0, -trimpath and explicit -buildvcs=true; preserve VCS provenance and exact receipt binary hashing. Added clean two-checkout regression and opt-in public quickstart Studio helper. Exact CI 47611368436 passed the checkout-independent sealed CLI regression and Studio browser/HTTP tests; explicit startup-helper and downstream acceptance remain open (#7).

Consolidation PR #3 merged at [ef43646](https://github.com/blackwell-systems/bibliomatics/commit/ef43646c5ce6840cae9611c83f3cca3416691368). Accepted head 0c865c8 passed native, Docker, publishing, Hugo and nonpublishing binary packaging. The [dependency audit](docs/architecture/dependency-audit.md), A4 restoration, documentation reorganization and [product complexity budget](docs/architecture/product-scope.md) are integrated. No production release or deployment is authorized. Optional-module tests retain their prior exact acceptance scope.

| Workstream | Accepted scope | Remaining gates |
| --- | --- | --- |
| Core C0–C4 | Public synthetic pipeline and packaging | Maintainer artifact review, release |
| Native CLI | Registry, shared flags, hierarchical help, generated reference, four shell adapters ([47156816879](https://github.com/blackwell-systems/bibliomatics/actions/runs/47156816879)) | Broader platform/compatibility checks |
| Documentation | Runnable tutorials, navigation, local Hugo preview, initial self-verification | Pinned screenshots, diagrams, anchors, accessibility, nested/flag coverage; no deployment |
| A0/A1, G0/G1 | Shared inspection, 27-tool read-only MCP, read-only Studio | Named clients, accessibility and large-publication acceptance |
| A2/E0–E5 | Restricted foreground Docker and explicit rootless Podman; internal parallel combined envelope | Maintain safety; broader host boundary #1; no expansion |
| P0–P2 | Filesystem state/artifact/scratch boundaries, conditional generations | Maintain regression parity |
| P3 SQLite | Internal Docker/Podman, dedicated ext4 Docker, separate explicit jobs-only executable | Distribution review, broader accounting; no SQLite CLI Podman |
| P3 PostgreSQL | TLS/role enforcement and persistent local owner with Docker | Server restart and production deployment/distribution review |
| P4 AWS | Optional explicit Linux jobs executable, bounded state and S3-result profile; real Docker and stateful SDK doubles | Live AWS and IAM, version/physical accounting (#2) |
| P5 migration | Three one-way offline routes and restricted activation resume; native SQLite/PostgreSQL, AWS SDK-double Docker | Live AWS acceptance (#2); other routes deferred |
| G2 | Opt-in parser supervisor merged | Maintain existing restricted scope |
| A3 | Scripted authoring reference accepted | Independent A5 evaluation |
| A4 | Previously merged internal experiment retained | Revision-storage and authority review; advanced candidate archived |
| G4/A4.5 | Planned proposal and evidence review | A3 real workflow, A4 storage/authority review |
| G3/G5 | Deferred | Demonstrated consumer need |
| R0 | No release | Explicit approval and distribution review |

## Persistence closure

The bounded P0–P5 engineering scope is complete at **experimental local-owner scope**. Implementation source [c68c379](https://github.com/blackwell-systems/bibliomatics/commit/c68c3797f144b83078d255016fd5141a88708f95) passed [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323830), [native SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323754), [native PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323773), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323716) and [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180324128). [Controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179297265) passed on the same core migration implementation before the AWS pointer and CLI formatting fixes; [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47178369152) passed on the integrated predecessor. The later [837f778](https://github.com/blackwell-systems/bibliomatics/commit/837f7780b7bb644c1ab59175103bf582131d1703) changes documentation and the PostgreSQL acceptance workflow only, not Go implementation source. Its [separately compiled PostgreSQL migration CLI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180565020) and [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180565338) passed. These are linked acceptance results across exact source checkpoints, not a claim that every job ran on one commit. The redundant older MCP run and repeat packaging on 837f778 were still pending at closure preparation. No release or production deployment is approved.

Default filesystem state/artifacts, optional SQLite and PostgreSQL local-result profiles, AWS DynamoDB/S3 generations with explicit local or S3 result profiles, and one-way offline onboarding from filesystem into fresh SQLite, PostgreSQL or AWS local-result destinations. Restricted activation resume is available only for a durably retired source and exactly verified inert destination. The default module remains standard-library-only. Scratch and execution ownership remain local. No universal migration matrix, reverse migration, automatic takeover or distributed runtime fencing.

Outstanding production acceptance is tracked in [#2](https://github.com/blackwell-systems/bibliomatics/issues/2): actual PostgreSQL server restart, authorized live AWS and IAM evidence, version/physical accounting, dependency/security/notices, supported distribution and explicit release approval. Whole-host resource envelope remains [#1](https://github.com/blackwell-systems/bibliomatics/issues/1). These are release gates, not additional P0–P5 features. No resources or credentials are requested or provisioned.

## Knowledge graph study

KG0–KG5 is closed and archived; the native graph and its acceptance tests remain active. See [study archive](docs/archive/knowledge-graph-study.md).

**Current priority: adoption, semantic analysis and release readiness.** K0–K7.5 knowledge inspection and visualization, coverage/editorial provenance, A2/G2 restricted parser supervision and A3 scripted authoring rehearsal are accepted. Merged A4 authoring primitives are retained internally; advanced application remains archived. Prefer Git/editor workflows while reassessing revision storage. A5 independent agent evaluations, large-publication testing and named-client MCP acceptance take precedence over new infrastructure. See the [scope decision](docs/decisions/0002-product-scope.md).


## Branch disposition

Ancestry audit at 94aadfe found 103 branch refs (including main): 97 non-main refs already in main, three intentionally archived A4 names, one superseded PostgreSQL formatting branch and the active PDF fix. The PDF fix is now merged at 6b69ef4. Preserve the advanced A4 archive/content-store/revision-application refs under the product-scope decision; do not merge those experiments. The formatting-only persistence/postgres-local-owner branch is superseded: both changed lines already exist in main. No unique merge-ready branch remains from that audit; no branches were deleted.

## Next work in order

1. Consolidation is merged. Preserve advanced archived descendants without merging them; observe a first-use installation and verification workflow.
2. Test a substantial public technical publication; improve semantic diagnostics, graph navigation and evidence-backed coverage where observed defects justify changes.
3. Verify first-time installation, named-client read-only MCP, Studio accessibility and performance; evaluate independent agents on held-out tasks with ordinary editors and Git.
4. Prepare the core release review. Existing optional execution/persistence profiles remain experimental, maintained at current scope; profile-specific deployment issues #1/#2 stay open. No release authorization or claim of production acceptance.

## Exact acceptance references

- Filesystem P2: [controlled](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141264194), [rootless](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263776), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263803), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263768).
- SQLite: [dedicated pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857604), [separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864791), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864863), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864754). Controlled/rootless on preceding execution source 47158718430 and 47158718589.
- PostgreSQL e8e39e8: [native](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192218), [controlled](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192214), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192305), [rootless](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191913), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192105), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191722).
- AWS SDK contracts: [47147353469](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353469). Migration staging: [47147057709](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057709).
- Documentation: [Hugo](https://github.com/blackwell-systems/bibliomatics/actions/runs/47153512035), [self-verification](https://github.com/blackwell-systems/bibliomatics/actions/runs/47155137009).

See [master roadmap](ROADMAP.md), [persistence](docs/persistence-roadmap.md), [CLI](docs/cli-roadmap.md), [documentation](docs/documentation-roadmap.md), [agent roadmap](docs/agent-roadmap.md) and [Studio](docs/studio-roadmap.md). Preserve root stdlib-only, explicit authority, historical identifiers and public synthetic fixtures. No new release, external deployment or distributed takeover is authorized.

## Historical persistence checkpoints

Historical implementation notes below preserve the state at their cited checkpoints; any candidate, pending or next-work wording in those notes is superseded by the current status above and the master roadmap.

The entries below retain contemporaneous evidence; the closure above supersedes historical candidate status.

The interrupted-result assertion was traced to the existing inspectResult contract: an interrupted job returns an unavailable projection without a receipt, document or success digest, not an error. The combined PostgreSQL CLI/recovery candidate now checks those exact fields, durable interrupted history and exact reconciliation. No promotion until real native and regression acceptance passes.

### PostgreSQL active-disconnect and optional operator checkpoint

[0dd2a93](https://github.com/blackwell-systems/bibliomatics/commit/0dd2a93420947cf2157ae934dbbfe31a6eef2720) passed [actual PostgreSQL, active Docker disconnect, reconciliation and separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221350), [integrated packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221624) and [AWS contracts](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221381). Shared launcher code passed SQLite and MCP on 436f988 (47163709550, 47163709683). Merged at restricted experimental scope. The interrupted job returns an unavailable inspection without receipt/document/success digest; the prior failing assertion expected an error instead. The actual slow parser test confirms no successful acknowledgment, exact interrupted history/replay, explicit absence reconciliation and persistent quarantine. The optional jobs-only PostgreSQL launcher requires explicit selection, trusted verified TLS configuration, local owner and Docker. No automatic takeover, immediate watchdog, live production deployment or distribution approval.

AWS opt-in actual service acceptance harness 0ebdd12 compiled and passed ordinary SDK request-contract checks (47168460611); live test deliberately skipped absent explicit disposable scope and credentials. No external resources provisioned. Migration retirement a39cf0e passed controlled 47168827952; stacked one-way filesystem-to-SQLite cutover 21faaa8 passed its native candidate acceptance. No public migration or automatic recovery.

### Accepted combined persistence checkpoint

The one-way internal filesystem-to-SQLite migration at [21faaa8](https://github.com/blackwell-systems/bibliomatics/commit/21faaa81f7b308dc8db2cabba3e2a499cde43d4f) passed [native SQLite, Docker and ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47169437681) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47169437715). The native log explicitly records TestSQLiteOfflineMigration passing with preserved job history, replay and receipt, retired-source refusal and fresh destination work. Controlled-operation regression passed on the implementation source. The bounded AWS generation session at [229145f](https://github.com/blackwell-systems/bibliomatics/commit/229145f33b3e8cafed6065f18d60d4d90a311c36) passed [SDK contract, vet and race checks](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170096731). Its cumulative attempted-write charges are logical limits, not physical reservations or billing limits. Actual retained/orphan accounting, session conformance, local manager integration, live AWS service/IAM acceptance, public migration tooling and other routes remain gated. Combined regression passed on [877f534](https://github.com/blackwell-systems/bibliomatics/commit/877f53482196bda59856c7c23ba5ba51f09e2c6c): [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804182), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804195), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804374), [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804424), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804420), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804199) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804287). Merged at restricted experimental scope. No external resources or release authorized.

AWS stateful session follow-up [75bc6f9](https://github.com/blackwell-systems/bibliomatics/commit/75bc6f9832f7a58189c977562fdb70056ef85eb9) adds authoritative budget validation and stateful SDK-double tests; [CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47172581807) passed; combined regression subsequently passed. Actual AWS and local-manager integration remain gated.

Stateful SDK-double conformance [75bc6f9](https://github.com/blackwell-systems/bibliomatics/commit/75bc6f9832f7a58189c977562fdb70056ef85eb9) passed [AWS contract CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47172581807), including exact reopening, concurrent budget exhaustion, ambiguous budget/object/pointer writes, retained charges and malformed counters. Live service test skipped. Combined regression and local-manager acceptance subsequently passed.

### AWS local-owner and active-loss acceptance

The stateful conformance integration [e792109](https://github.com/blackwell-systems/bibliomatics/commit/e79210957adddc47596f5c4675533c89f00723b3) passed AWS, SQLite, rootless Podman and packaging. The local-manager candidate [d3009f6](https://github.com/blackwell-systems/bibliomatics/commit/d3009f6e831bafad9999445b6162b27f4a6731b5) passed all seven regression gates, including [real Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47174509556). Active-loss follow-up [fe258b5](https://github.com/blackwell-systems/bibliomatics/commit/fe258b55f80a54ccb5cf901d4b5ba99911de489d) passed [AWS integration](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175072879) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175069387). The actual logs confirm interrupted durable history, no success evidence, exact replay and exact container-absence reconciliation after simulated AWS transport loss. Merged at restricted experimental local-owner Docker scope; artifacts and scratch remain local. No live service behavior, public launcher, distributed ownership, automatic takeover, physical accounting or release is accepted. Native budget harness and remote-result/orphan acceptance are recorded below.

The native bounded-budget harness [cbf142c](https://github.com/blackwell-systems/bibliomatics/commit/cbf142c5a56b08828eac3fe44ff53e31694af51c) passed [ordinary AWS contract CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175253206) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175253157). Merged at harness-only scope; live service test skipped by design. The S3 result and orphan fixture [529caad](https://github.com/blackwell-systems/bibliomatics/commit/529caad283d6cf9ad2c4a8f6a799be6dc31f7fe3) passed [actual Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156229) and all seven regression gates; merged experimentally. The optional AWS launcher and SQLite migration/recovery CLI remain candidates, not accepted distribution. See [AWS deployment acceptance](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) for the external gates. No provisioning, credentials or release authorized.

### Accepted AWS remote-result profile

[529caad](https://github.com/blackwell-systems/bibliomatics/commit/529caad283d6cf9ad2c4a8f6a799be6dc31f7fe3) passed all seven checks: [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156229), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156242), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156254), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156264), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156485), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156331) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156227). The separately bound S3-result profile is merged at experimental internal scope. Real Docker plus stateful AWS SDK doubles verify complete bounded inventory, immutable publication, exact receipt/replay, wrong-profile refusal, corruption quarantine, lost object acknowledgement and terminal pointer failure. Both orphan fixtures retain charged results without granting success and return exact interrupted replay. Local-result profile identity is preserved; no migration or distributed ownership. Live AWS behavior, real IAM, version/physical storage accounting, optional executable acceptance, further migration routes and supported distribution remain separate gates. No resources provisioned or release authorized.

### Combined persistence tooling candidate

This candidate retains the accepted main source and integrates three independent follow-ups while preserving their commit ancestry:

- [AWS jobs executable](https://github.com/blackwell-systems/bibliomatics/commit/1a488cfabb77a78c41193c3b1b1f461f897355e2): explicit experimental provider and fixed local/S3 result profile, trusted restricted credentials, endpoint override refusal and redacted errors. AWS contract/build/Docker, SQLite and PostgreSQL checks passed on this source; other checks and combined acceptance remain separate.
- [SQLite migration and activation resume](https://github.com/blackwell-systems/bibliomatics/commit/309e502d0eeef2f22fe56d4d1ce9d6959d9e3107): explicit filesystem-to-SQLite command and separately authorized activation resume only after exact durable retirement and inert-destination verification. Never retry, reseed, restore the source or remove an existing destination lock. Controlled operations, AWS and PostgreSQL passed; native SQLite and remaining checks are not yet accepted.
- [Filesystem-to-PostgreSQL migration](https://github.com/blackwell-systems/bibliomatics/commit/95140cf773e3284dfb285d2a8ed44b461d1dd5bd): internal fresh restricted TLS scope, historical generation seeding, pending local owner inode and create-only publication after durable retirement. Native and combined acceptance pending; no public PostgreSQL migration command or remote activation-resume path.

All three are candidates until combined native, controlled, rootless, MCP and packaging gates pass. The [external AWS acceptance checklist](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) remains separate: no live resources, IAM evidence, production distribution, automatic recovery, universal migration matrix or physical billing/accounting acceptance is implied.

See [persistence profile and migration scope](docs/persistence-profiles.md) for the current compatibility matrix, evidence and explicit exclusions. Remote migration and activation-resume passed primary AWS SDK-double Docker and native PostgreSQL tests on d4b7133 ([AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179439846), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179439717)); strict Go formatting regressions were corrected on c68c379. A separate built PostgreSQL CLI cutover acceptance step now verifies actual source retirement, exact replay/result and fresh execution. Combined regression and new executable acceptance remain pending.


### Planned destinations candidate

Entry-local planned destinations, pending-reference reports, release gating, graph projection and opt-in draft HTML rendering are integrated. Exact-head planned-destination and core publishing checks passed at 6b69ef4. Preserve the generic synthetic acceptance scope.

