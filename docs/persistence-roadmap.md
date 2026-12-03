# Pluggable durable persistence (P0–P5)

**Decision:** keep the existing filesystem-backed durable manager as the default, and separate persistence from execution backend selection before exposing public execution-enabled MCP/Studio or multi-host job ownership.

**Status:** P0–P2 accepted; SQLite is available as a separately built experimental Linux/CGO jobs-only executable, with explicit selection and a dedicated ext4 Docker profile. The internal SQLite rootless Podman integration is not exposed by that executable. PostgreSQL storage, internal local-owner Docker manager, active-attempt disconnect recovery and separate jobs-only executable are accepted experimentally. P4 AWS request contracts and P5 inert migration staging merged. The internal one-way filesystem-to-SQLite cutover and bounded AWS storage-only session are merged experimentally. The root default remains filesystem, no general public provider API or automatic migration. The in-memory ledger is backed by canonical durable generations; physical runtime limits and scratch remain separate. See [persistence contract](persistence-contract.md).

## Architectural boundaries

```mermaid
flowchart TD
  M[Operation manager] --> L[Ledger: transitions, authorization and invariants]
  L --> S[StateStore: durable transaction and ownership contract]
  M --> A[ArtifactStore: immutable verified bytes]
  M --> W[ScratchStore: private local execution workspace]
  S --> F[Filesystem - existing]
  S -. accepted experimental .-> Q[SQLite / PostgreSQL local owner]
  S -. transport contract only .-> D[DynamoDB]
  A --> B[Local filesystem - existing]
  A -. transport contract only .-> O[S3]
  W --> K[Host-local bounded filesystem]
  M --> R[Reviewed Docker or rootless Podman execution]
  R --> W
```

State and artifacts need not use the same physical backend. Local scratch and runtime storage are always separately verified host resources. A remote state store cannot authenticate a local runtime or establish that its processes have stopped.

## State contract

Keep the ledger and transition rules in the core. Do not allow each adapter to invent its own authorization, replay or recovery semantics. Prefer a narrow transactional persistence boundary under the core, rather than a general key/value interface or independent writes to individual job fields. The internal context-aware session and generation signatures are implemented; they are not a stable public API.

The baseline supports a single durable owner per scope. A replacement adapter must preserve atomicity of registered configuration, idempotency keys, job transitions/history, reservation accounting, runtime intent/identity, quarantine and evidence references. Use a monotonically advancing revision, conditional commit against the expected revision, and a current ownership/fencing token if ownership is transferable. Distinguish definite refusal from ambiguous commit outcomes; on uncertainty stop issuing runtime work, reload and reconcile, never retry an externally visible effect automatically. A conditional write or lease alone does not fence an already-running local container.

Context cancellation, network timeout, or a lost response must not imply that a state commit failed. Define commit outcome resolution and bound all operations. Read-after-commit and exact replay must observe committed authority. A success receipt must never reference missing, mutable or unverified bytes.

## Artifact and scratch contracts

Use immutable, bounded content-addressed artifacts, integrity checks, and an idempotent put-if-absent operation. Publish verified result bytes before committing their reference in terminal state. A crash between artifact publication and state commit may leave an orphan; do not expose it as successful evidence. Garbage collection must respect committed references, concurrent publication and uncertain outcomes. No automatic deletion of interrupted scratch.

Separate scratch allocation, inspection and cleanup from durable metadata. Bind host identity and exact private directory paths to execution attempts. Retain scratch after uncertainty, reject reuse and verify physical quotas independently. This permits an object storage artifact adapter without allowing a network filesystem to bypass local sandbox requirements.

## Delivery order

| ID | Scope | Acceptance |
| --- | --- | --- |
| P0 | Inventory and specify the transactional contract; identify manager and store coupling | Explicit durability, ownership, revision, error, artifact publication, and recovery invariants; design review |
| P1 | Extract internal state/artifact/scratch boundaries around existing filesystem implementation | Preserve historical state encoding and receipts; all exact Docker and rootless Podman acceptance and fault tests pass; no public API change |
| P2 | Extract shared adapter conformance suite | Concurrent admissions, exact replay, cancellation races, compare-and-commit conflict, ambiguous commit, partial publication, corruption, crash/reopen, quarantine and resource retention |
| P3 | Evaluate a second local adapter (SQLite) and one shared service adapter (PostgreSQL or DynamoDB) | Choose based on actual deployment requirements; real database tests and failure injection, not mocks alone; root core remains standard-library-only |
| P4 | Add optional remote immutable artifact adapter (e.g. S3) | Idempotent publication, verified bytes, absent or corrupted result refusal, orphan policy, independent auth and timeout handling |
| P5 | Operator selection and migration tooling | Explicit store identity and supported guarantees; read-only export/import or reviewed migration, never silently switch backends; no remote multi-host ownership until a separate fencing and runtime reconciliation gate passes |

The filesystem adapter remains the default for local installations; no database, cloud service or driver dependency is required to install the core. Use optional modules or separately built adapters for external drivers/SDKs. A concrete adapter must pass the same contract and deployment-specific tests before being described as supported. Do not promise arbitrary stores or distributed exactly-once effects.

## Related contracts

- [Execution backends](execution-backends.md)
- [Parallel execution](parallel-execution.md)
- [Operator jobs](operator-jobs.md)
- [Architecture](architecture.md)

Provider design and ordering: [P3–P5 provider evaluation and migration decisions](persistence-providers.md). SQLite first, PostgreSQL shared-state evaluation, DynamoDB generation-pointer feasibility, S3 immutable artifacts, then offline migration and explicit selection. See the current acceptance summary below; real AWS service and migration cutover remain pending.

P3 progress: the storage-only SQLite prototype at [33a4f01](https://github.com/blackwell-systems/bibliomatics/commit/33a4f01b4f4b2e1d4169b5dc135d216f0249955e) passed [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47143374916), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47143374860) and [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47143375092); [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47143375050) also passed. P3b [integration candidate](https://github.com/blackwell-systems/bibliomatics/tree/persistence/p3-sqlite-integration) connects the optional provider under the manager's exclusive parent lock and adds Docker, rootless Podman and actual filesystem pressure fixtures. P3a/P3b are merged as experimental internal implementations. The default CLI cannot select SQLite; the optional SQLite jobs-only executable is accepted at restricted scope. The separate internal dedicated-mount Docker profile has passed its restricted acceptance; see the checkpoint below.

## Consolidated experimental persistence checkpoint

| Component | Verified scope | Outstanding |
| --- | --- | --- |
| SQLite | Internal foreground Docker/Podman manager; dedicated ext4 Docker and separate jobs-only executable | Broader physical accounting and distribution review |
| PostgreSQL | [Locked module and native database tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47146212377), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47146212285) | Actual server restart and distribution review |
| DynamoDB/S3 | [SDK request-contract and pinned dependencies](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353469), [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353528) | Actual AWS tests, IAM, deployment identity, retained/orphan accounting, session conformance and manager integration; bounded session candidate passed SDK CI |
| Offline migration | [Export and inert staging controlled tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057709), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057703), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057575) | Other routes, public tooling and interrupted-cutover recovery |

These implementations are merged as experimental, bounded-scope components, not selectable production backends. The default is unchanged. The combined persistence regression checkpoint below is accepted. No AWS resources provisioned, no automatic retries of uncertain effects, no multi-host ownership and no release. See [migration staging](persistence-migration.md).

### SQLite dedicated-mount checkpoint

[8063684](https://github.com/blackwell-systems/bibliomatics/commit/80636844749b8019dbba98f0a7d055a41a33347f) passed [SQLite and actual ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857604), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857618), [rootless Podman regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857655), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857621) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857607). The separate internal Docker profile binds a dedicated ext4 mount, 32 MiB logical database page ceiling and conservative additional 128 MiB admission headroom. The pressure fixture checks refusal, exact replay and fresh admission after space is reclaimed. This is not a physical reservation, universal journal bound, or whole-host capacity guarantee. The previous unbounded internal Podman profile remains unchanged. The separate SQLite executable is accepted; production distribution remains gated.

### Optional SQLite operator executable

The separate Linux/CGO `bibliomatics-sqlite` jobs-only executable is merged at experimental scope. It shares the standard CLI operator implementation and requires `--state-provider sqlite` for every action. The default executable remains standard-library-only and refuses the reserved SQLite namespace. It supports the reviewed dedicated ext4 Docker profile only, not Podman, MCP, Studio, automatic conversion or fallback. [Build and operator instructions](../storage/sqlite/CLI-PREVIEW.md). [SQLite/native executable and pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864791), [integrated packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864863), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864754), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158718430) and [rootless regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158718589) passed. The last two runs tested the shared execution source before the repeatable metadata-only follow-up. Distribution and dependency/security review remain outstanding; no release authorized.

### PostgreSQL verified storage-only hardening

[1c79446](https://github.com/blackwell-systems/bibliomatics/commit/1c79446550b1d24b7beba06446fc667e730c44b9) passed [native PostgreSQL tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47159902658) and [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47159902657). The native logs confirm actual backend termination before/after commit, permanent relation validation, restricted-role refusal and TLS certificate hostname verification on the disposable service. The new ConnectRestricted entry point enforces the TLS and role prerequisites; the original Connect remains storage-only. The internal manager is now accepted; server restart, active-attempt reconciliation, deployment and distribution review remain separate gates. No external service was provisioned.

PostgreSQL local-owner candidate adds distinct private namespace, persistent local binding marker, exact state checks and actual TLS/PostgreSQL plus Docker integration. The initial native PostgreSQL/manager test passed (47161345681); the controlled suite stopped at formatting, corrected in the combined-main candidate. Wrong deployment and copied owners must fail before connecting; loss of the marker must quarantine the live owner. Acceptance, active-attempt connection-loss reconciliation, public selector and deployment review remain gates.

### Accepted PostgreSQL local-owner checkpoint

The internal local-owner integration e8e39e8 passed [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192218), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192214), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192305), [rootless regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191913), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192105) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191722). Merged at restricted local-owner scope. Wrong deployment/copy and missing marker refusal verified. The active-attempt disconnect fixtures on 17ca185 and c098967 passed formatting and reached real Docker execution, but failed the assertion `interrupted attempt published result` ([owner run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47164046547), [CLI run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47164071373)). This does not yet establish that a success artifact was published: review the result projection and authoritative history before deciding whether the assertion or runtime contract is wrong. No promotion until the precise no-success/no-artifact/reconciliation contract passes. The separate binary acceptance step has not run on this checkpoint. The optional PostgreSQL executable requires explicit selection and trusted verified TLS configuration with redacted driver errors. Neither candidate grants distributed failover or production support. No external resource provisioning or release.

The interrupted-result assertion was traced to the existing inspectResult contract: an interrupted job returns an unavailable projection without a receipt, document or success digest, not an error. The combined PostgreSQL CLI/recovery candidate now checks those exact fields, durable interrupted history and exact reconciliation. No promotion until real native and regression acceptance passes.

### PostgreSQL active-disconnect and optional operator checkpoint

[0dd2a93](https://github.com/blackwell-systems/bibliomatics/commit/0dd2a93420947cf2157ae934dbbfe31a6eef2720) passed [actual PostgreSQL, active Docker disconnect, reconciliation and separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221350), [integrated packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221624) and [AWS contracts](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221381). Shared launcher code passed SQLite and MCP on 436f988 (47163709550, 47163709683). Merged at restricted experimental scope. The interrupted job returns an unavailable inspection without receipt/document/success digest; the prior failing assertion expected an error instead. The actual slow parser test confirms no successful acknowledgment, exact interrupted history/replay, explicit absence reconciliation and persistent quarantine. The optional jobs-only PostgreSQL launcher requires explicit selection, trusted verified TLS configuration, local owner and Docker. No automatic takeover, immediate watchdog, live production deployment or distribution approval.

AWS opt-in actual service acceptance harness 0ebdd12 compiled and passed ordinary SDK request-contract checks (47168460611); live test deliberately skipped absent explicit disposable scope and credentials. No external resources provisioned. Migration retirement a39cf0e passed controlled 47168827952; stacked one-way filesystem-to-SQLite cutover 21faaa8 passed its native candidate acceptance. No public migration or automatic recovery.

### Accepted combined persistence checkpoint

The one-way internal filesystem-to-SQLite migration at [21faaa8](https://github.com/blackwell-systems/bibliomatics/commit/21faaa81f7b308dc8db2cabba3e2a499cde43d4f) passed [native SQLite, Docker and ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47169437681) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47169437715). The native log explicitly records TestSQLiteOfflineMigration passing with preserved job history, replay and receipt, retired-source refusal and fresh destination work. Controlled-operation regression passed on the implementation source. The bounded AWS generation session at [229145f](https://github.com/blackwell-systems/bibliomatics/commit/229145f33b3e8cafed6065f18d60d4d90a311c36) passed [SDK contract, vet and race checks](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170096731). Its cumulative attempted-write charges are logical limits, not physical reservations or billing limits. Actual retained/orphan accounting, session conformance, local manager integration, live AWS service/IAM acceptance, public migration tooling and other routes remain gated. Combined regression passed on [877f534](https://github.com/blackwell-systems/bibliomatics/commit/877f53482196bda59856c7c23ba5ba51f09e2c6c): [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804182), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804195), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804374), [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804424), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804420), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804199) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804287). Merged at restricted experimental scope. No external resources or release authorized.

AWS stateful session follow-up [75bc6f9](https://github.com/blackwell-systems/bibliomatics/commit/75bc6f9832f7a58189c977562fdb70056ef85eb9) adds authoritative budget validation and stateful SDK-double tests; [CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47172581807) passed; combined regression subsequently passed. Actual AWS and local-manager integration remain gated.

Stateful SDK-double conformance [75bc6f9](https://github.com/blackwell-systems/bibliomatics/commit/75bc6f9832f7a58189c977562fdb70056ef85eb9) passed [AWS contract CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47172581807), including exact reopening, concurrent budget exhaustion, ambiguous budget/object/pointer writes, retained charges and malformed counters. Live service test skipped. Combined regression and local-manager acceptance subsequently passed.

AWS local manager candidate: separate provider namespace and fixed deployment identity; retain local artifacts/scratch and existing foreground Docker recovery semantics. Native Docker fixture uses stateful SDK doubles. CI passed; live services and remote result artifacts remain separate gates.

AWS active-attempt recovery candidate tests real running Docker container plus simulated AWS transport outage, interrupted history, no successful evidence, replay and exact absence reconciliation. AWS CI now also triggers on core operation changes. Candidate acceptance passed with actual Docker and SDK doubles. Live AWS, remote result artifact integration and physical accounting remain separate gates.

### AWS local-owner and active-loss acceptance

The stateful conformance integration [e792109](https://github.com/blackwell-systems/bibliomatics/commit/e79210957adddc47596f5c4675533c89f00723b3) passed AWS, SQLite, rootless Podman and packaging. The local-manager candidate [d3009f6](https://github.com/blackwell-systems/bibliomatics/commit/d3009f6e831bafad9999445b6162b27f4a6731b5) passed all seven regression gates, including [real Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47174509556). Active-loss follow-up [fe258b5](https://github.com/blackwell-systems/bibliomatics/commit/fe258b55f80a54ccb5cf901d4b5ba99911de489d) passed [AWS integration](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175072879) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175069387). The actual logs confirm interrupted durable history, no success evidence, exact replay and exact container-absence reconciliation after simulated AWS transport loss. Merged at restricted experimental local-owner Docker scope; artifacts and scratch remain local. No live service behavior, public launcher, distributed ownership, automatic takeover, physical accounting or release is accepted. Native budget harness and remote-result/orphan candidates remain separate gates.

The native bounded-budget harness [cbf142c](https://github.com/blackwell-systems/bibliomatics/commit/cbf142c5a56b08828eac3fe44ff53e31694af51c) passed [ordinary AWS contract CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175253206) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175253157). Merged at harness-only scope; live service test skipped by design. The S3 result and orphan fixture [529caad](https://github.com/blackwell-systems/bibliomatics/commit/529caad283d6cf9ad2c4a8f6a799be6dc31f7fe3) passed [actual Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156229) and controlled operations; broader regression pending. The optional AWS launcher and SQLite migration/recovery CLI remain candidates, not accepted distribution. See [AWS deployment acceptance](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) for the external gates. No provisioning, credentials or release authorized.
