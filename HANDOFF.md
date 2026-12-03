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
| P3 PostgreSQL | TLS/role enforcement and persistent local owner with Docker | Active-attempt disconnect and separate executable blocked |
| P4 AWS | Immutable payload/pointer protocol and SDK request contracts | Real AWS service acceptance, IAM, accounting and manager integration |
| P5 migration | Canonical export and inert staging | Import, retirement, activation, no dual authority |
| A3–A5/G2–G5 | Planned | Workflow, authoring, evaluation and supervision acceptance |
| R0 | No release | Explicit approval and distribution review |

## Current blockers

The active-attempt disconnect fixtures on 17ca185 and c098967 passed formatting and reached real Docker execution, but failed the assertion `interrupted attempt published result` ([owner run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47164046547), [CLI run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47164071373)). This does not yet establish that a success artifact was published: review the result projection and authoritative history before deciding whether the assertion or runtime contract is wrong. No promotion until the precise no-success/no-artifact/reconciliation contract passes. The separate binary acceptance step has not run on this checkpoint.

## Next work in order

1. Resolve active PostgreSQL disconnect recovery; verify exact interrupted replay, artifact visibility and recovery without renewed authority. Accept optional PostgreSQL binary only after real executable tests and combined regressions.
2. Verify actual AWS conditional storage, deployment identity, IAM and retained/orphan accounting; no automatic provisioning or cross-host execution.
3. Implement safe migration import, source retirement and explicit activation, preserving exact history and artifacts.
4. Finish documentation visual/anchor/accessibility gates and named-client MCP acceptance; then A3 workflows, A4 reviewed authoring, A5 evaluations and G2 supervision.

## Exact acceptance references

- Filesystem P2: [controlled](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141264194), [rootless](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263776), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263803), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263768).
- SQLite: [dedicated pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857604), [separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864791), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864863), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864754). Controlled/rootless on preceding execution source 47158718430 and 47158718589.
- PostgreSQL e8e39e8: [native](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192218), [controlled](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192214), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192305), [rootless](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191913), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192105), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191722).
- AWS SDK contracts: [47147353469](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353469). Migration staging: [47147057709](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057709).
- Documentation: [Hugo](https://github.com/blackwell-systems/bibliomatics/actions/runs/47153512035), [self-verification](https://github.com/blackwell-systems/bibliomatics/actions/runs/47155137009).

See [master roadmap](ROADMAP.md), [persistence](docs/persistence-roadmap.md), [CLI](docs/cli-roadmap.md), [documentation](docs/documentation-roadmap.md), [agent roadmap](docs/agent-roadmap.md) and [Studio](docs/studio-roadmap.md). Preserve root stdlib-only, explicit authority, historical identifiers and public synthetic fixtures. No new release, external deployment or distributed takeover is authorized.

Source-retirement candidate: revalidate exact quiescent export and inert stage under the existing exclusive filesystem owner, write/sync a stage-bound intent, poison the old owner, rename the active generation to an inert archive and sync the directory. Current openers refuse either retirement marker or archive; older openers cannot use a fully retired source without state.json. Boundary failures remain inert or uncertain and are not activation authority. Tests cover stale stage, before/after rename interruption, exact retirement observation, stable lock and source/stage refusal. No destination activation or automatic repair yet; candidate CI pending.

Experimental one-way filesystem-to-SQLite cutover candidate: identical Docker registration, new dedicated ext4 destination, exact quiescent source under stable lock, independently validated inert stage, historical revision imported via a separate create-only SQLite seed path, preserved job history and artifact bytes. The manager owner.lock is published last, only after durable source retirement and a single activation-intent record. Current and older openers cannot open the inert destination; old source remains archived with no state.json. Failed/uncertain cutover is not automatically retried. Native SQLite/Docker fixture checks exclusive ownership, retired-source denial, no second activation, exact replay/receipt and fresh work. CI pending; no public migration command or other provider route.
