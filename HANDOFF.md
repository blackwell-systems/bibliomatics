# Development handoff

This is a pre-release development checkpoint, not release approval. For earlier checkpoints see [historical handoff](HANDOFF-HISTORY.md), Git history and the linked acceptance records. Current accepted source includes e8e39e8; documentation synchronization is subsequent. 

## Current state

| Workstream | Accepted scope | Remaining gates |
| --- | --- | --- |
| Core C0–C4 | Public synthetic pipeline and packaging | Maintainer artifact review, release |
| Native CLI | Registry, shared flags, hierarchical help, generated reference, four shell adapters ([47156816879](https://github.com/blackwell-systems/bibliomatics/actions/runs/47156816879)) | Broader platform/compatibility checks |
| Documentation | Runnable tutorials, navigation, local Hugo preview, initial self-verification | Pinned screenshots, diagrams, anchors, accessibility, nested/flag coverage; no deployment |
| A0/A1, G0/G1 | Shared inspection, 23-tool read-only MCP, read-only Studio | Named clients, accessibility and large-publication acceptance |
| A2/E0–E5 | Restricted foreground Docker and explicit rootless Podman; internal parallel combined envelope | Public multi-slot and execution-enabled transports; broader host boundary |
| P0–P2 | Filesystem state/artifact/scratch boundaries, conditional generations | Maintain regression parity |
| P3 SQLite | Internal Docker/Podman, dedicated ext4 Docker, separate explicit jobs-only executable | Distribution review, broader accounting; no SQLite CLI Podman |
| P3 PostgreSQL | TLS/role enforcement and persistent local owner with Docker | Server restart and production deployment/distribution review |
| P4 AWS | Immutable payload/pointer protocol and SDK request contracts | Real AWS service acceptance, IAM, accounting and manager integration |
| P5 migration | Canonical export and inert staging | Import, retirement, activation, no dual authority |
| A3–A5/G2–G5 | Planned | Workflow, authoring, evaluation and supervision acceptance |
| R0 | No release | Explicit approval and distribution review |

## Current blockers

PostgreSQL active disconnect and launcher acceptance passed. AWS live testing needs approved preprovisioned disposable resources and short-lived credentials. SQLite cutover candidate pending native and regression gates; no automatic migration.

## Next work in order

1. Verify actual AWS service acceptance with a reviewed disposable deployment; implement conservative retained/orphan accounting before manager integration.
2. Review AWS deployment identity and IAM, then local-owner integration; no automatic provisioning or cross-host execution.
3. Implement safe migration import, source retirement and explicit activation, preserving exact history and artifacts.
4. Finish documentation visual/anchor/accessibility gates and named-client MCP acceptance; then A3 workflows, A4 reviewed authoring, A5 evaluations and G2 supervision.

## Exact acceptance references

- Filesystem P2: [controlled](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141264194), [rootless](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263776), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263803), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263768).
- SQLite: [dedicated pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857604), [separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864791), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864863), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864754). Controlled/rootless on preceding execution source 47158718430 and 47158718589.
- PostgreSQL e8e39e8: [native](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192218), [controlled](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192214), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192305), [rootless](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191913), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192105), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191722).
- AWS SDK contracts: [47147353469](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353469). Migration staging: [47147057709](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057709).
- Documentation: [Hugo](https://github.com/blackwell-systems/bibliomatics/actions/runs/47153512035), [self-verification](https://github.com/blackwell-systems/bibliomatics/actions/runs/47155137009).

See [master roadmap](ROADMAP.md), [persistence](docs/persistence-roadmap.md), [CLI](docs/cli-roadmap.md), [documentation](docs/documentation-roadmap.md), [agent roadmap](docs/agent-roadmap.md) and [Studio](docs/studio-roadmap.md). Preserve root stdlib-only, explicit authority, historical identifiers and public synthetic fixtures. No new release, external deployment or distributed takeover is authorized.

The interrupted-result assertion was traced to the existing inspectResult contract: an interrupted job returns an unavailable projection without a receipt, document or success digest, not an error. The combined PostgreSQL CLI/recovery candidate now checks those exact fields, durable interrupted history and exact reconciliation. No promotion until real native and regression acceptance passes.

### PostgreSQL active-disconnect and optional operator checkpoint

[0dd2a93](https://github.com/blackwell-systems/bibliomatics/commit/0dd2a93420947cf2157ae934dbbfe31a6eef2720) passed [actual PostgreSQL, active Docker disconnect, reconciliation and separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221350), [integrated packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221624) and [AWS contracts](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221381). Shared launcher code passed SQLite and MCP on 436f988 (47163709550, 47163709683). Merged at restricted experimental scope. The interrupted job returns an unavailable inspection without receipt/document/success digest; the prior failing assertion expected an error instead. The actual slow parser test confirms no successful acknowledgment, exact interrupted history/replay, explicit absence reconciliation and persistent quarantine. The optional jobs-only PostgreSQL launcher requires explicit selection, trusted verified TLS configuration, local owner and Docker. No automatic takeover, immediate watchdog, live production deployment or distribution approval.

AWS opt-in actual service acceptance harness 0ebdd12 compiled and passed ordinary SDK request-contract checks (47168460611); live test deliberately skipped absent explicit disposable scope and credentials. No external resources provisioned. Migration retirement a39cf0e passed controlled 47168827952; stacked one-way filesystem-to-SQLite cutover 21faaa8 passed its native candidate acceptance. No public migration or automatic recovery.

### Accepted combined persistence checkpoint

The one-way internal filesystem-to-SQLite migration at [21faaa8](https://github.com/blackwell-systems/bibliomatics/commit/21faaa81f7b308dc8db2cabba3e2a499cde43d4f) passed [native SQLite, Docker and ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47169437681) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47169437715). The native log explicitly records TestSQLiteOfflineMigration passing with preserved job history, replay and receipt, retired-source refusal and fresh destination work. Controlled-operation regression passed on the implementation source. The bounded AWS generation session at [229145f](https://github.com/blackwell-systems/bibliomatics/commit/229145f33b3e8cafed6065f18d60d4d90a311c36) passed [SDK contract, vet and race checks](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170096731). Its cumulative attempted-write charges are logical limits, not physical reservations or billing limits. Actual retained/orphan accounting, session conformance, local manager integration, live AWS service/IAM acceptance, public migration tooling and other routes remain gated. Combined regression passed on [877f534](https://github.com/blackwell-systems/bibliomatics/commit/877f53482196bda59856c7c23ba5ba51f09e2c6c): [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804182), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804195), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804374), [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804424), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804420), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804199) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47170804287). Merged at restricted experimental scope. No external resources or release authorized.

AWS stateful session follow-up [75bc6f9](https://github.com/blackwell-systems/bibliomatics/commit/75bc6f9832f7a58189c977562fdb70056ef85eb9) adds authoritative budget validation and stateful SDK-double tests; [CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47172581807) passed; combined regression subsequently passed. Actual AWS and local-manager integration remain gated.

Stateful SDK-double conformance [75bc6f9](https://github.com/blackwell-systems/bibliomatics/commit/75bc6f9832f7a58189c977562fdb70056ef85eb9) passed [AWS contract CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47172581807), including exact reopening, concurrent budget exhaustion, ambiguous budget/object/pointer writes, retained charges and malformed counters. Live service test skipped. Combined regression and local-manager acceptance subsequently passed.

### AWS local-owner and active-loss acceptance

The stateful conformance integration [e792109](https://github.com/blackwell-systems/bibliomatics/commit/e79210957adddc47596f5c4675533c89f00723b3) passed AWS, SQLite, rootless Podman and packaging. The local-manager candidate [d3009f6](https://github.com/blackwell-systems/bibliomatics/commit/d3009f6e831bafad9999445b6162b27f4a6731b5) passed all seven regression gates, including [real Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47174509556). Active-loss follow-up [fe258b5](https://github.com/blackwell-systems/bibliomatics/commit/fe258b55f80a54ccb5cf901d4b5ba99911de489d) passed [AWS integration](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175072879) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175069387). The actual logs confirm interrupted durable history, no success evidence, exact replay and exact container-absence reconciliation after simulated AWS transport loss. Merged at restricted experimental local-owner Docker scope; artifacts and scratch remain local. No live service behavior, public launcher, distributed ownership, automatic takeover, physical accounting or release is accepted. Native budget harness and remote-result/orphan candidates remain separate gates.

The native bounded-budget harness [cbf142c](https://github.com/blackwell-systems/bibliomatics/commit/cbf142c5a56b08828eac3fe44ff53e31694af51c) passed [ordinary AWS contract CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175253206) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175253157). Merged at harness-only scope; live service test skipped by design. The S3 result and orphan fixture [529caad](https://github.com/blackwell-systems/bibliomatics/commit/529caad283d6cf9ad2c4a8f6a799be6dc31f7fe3) passed [actual Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156229) and controlled operations; broader regression pending. The optional AWS launcher and SQLite migration/recovery CLI remain candidates, not accepted distribution. See [AWS deployment acceptance](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) for the external gates. No provisioning, credentials or release authorized.
