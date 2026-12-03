# Development handoff

## Current priorities

This is a pre-release development checkpoint, not release approval. [Historical handoff](HANDOFF-HISTORY.md) and the Git history retain earlier evidence. The accepted native CLI and Hugo preview are on main. Consolidation merges previously verified experimental persistence components, preserving exact source blobs and their individual scope; run combined-main gates before promotion beyond that scope.

| Workstream | State |
| --- | --- |
| Native core | Accepted public synthetic verification and packaging |
| CLI | Registry, shared flags, help, four shell adapters and generated reference accepted (47156816879); combined main 47158046069 passed |
| Documentation | Tutorials and link checks passed; Hugo local preview verified (47153512035, 47153511776); no deployment |
| MCP / Studio | Verified read-only previews; named-client and accessibility gates remain |
| Controlled execution | Restricted Linux foreground Docker/rootless Podman; internal parallel envelope accepted, public scheduling not enabled |
| Persistence | P0–P2, experimental SQLite manager integration, PostgreSQL storage-only, AWS transport contracts and inert migration staging merged; no public selector |
| Release | No release authorized |

## Next engineering steps

1. Complete combined-main verification and review pending CLI multi-shell and documentation self-check candidates.
2. The optional SQLite jobs-only executable has passed its restricted gates; review broader accounting and distribution before release. Do not silently switch existing stores.
3. Integrate PostgreSQL under the authoritative owner lifecycle; verify connection/server death, role isolation and TLS.
4. Verify actual AWS conditional storage behavior, IAM and accounting before integrating the remote transports; no automatic cloud provisioning.
5. Finish offline migration import, source retirement and explicit activation. Preserve exact history, replay and artifacts; no dual execution authority.
6. Close pinned Studio screenshots, Mermaid/anchor and accessibility checks; extend self-verification. Then named-client MCP acceptance and agent workflows.

## Evidence and candidates

- PostgreSQL c6bdcc0: native database 47146212377 and packaging 47146212285 passed.
- AWS 2acc70a: pinned SDK contract 47147353469 and packaging 47147353528 passed; actual AWS service acceptance not performed. Source normalization still requires review.
- Migration b9c86aa: controlled 47147057709, MCP 47147057703 and packaging 47147057575 passed. No active import or cutover.
- SQLite e47d1ba: Docker/SQLite/pressure 47144690151, rootless 47144689859 and packaging 47144689970 passed at restricted scope.
- Multi-shell CLI 627b3eb failed compilation in generated PowerShell source; corrected at 5fb2f7c; shell regression failed. Follow-up c9b6ab1 passed complete integrated rehearsal 47156816879, including real shell adapter checks; merge at tested scope. Broader interactive platform acceptance remains.
- D11 8be85fd site preview 47155136782 and integrated self-verification 47155137009 passed; merged initial top-level CLI coverage projection. Combined-main integrated rehearsal 47156710043 and site 47156710087 passed. Nested/flag coverage remains.

See [AGENTS](AGENTS.md), [roadmap](ROADMAP.md), [persistence](docs/persistence-roadmap.md), [CLI](docs/cli-roadmap.md) and [documentation](docs/documentation-roadmap.md). Keep root stdlib-only, optional adapters isolated, authority explicit, historical identifiers stable and private manuscripts out of public fixtures. No release tags or website deployment without authorization.

SQLite candidate 8063684: first page-budget workflow 47156533327 passed, observed combined DB/journal allocated peak 16,826,368 bytes across three runs (fixture, not universal bound). Subsequent candidate adds exact-generation sync and dedicated-mount Docker headroom profile with pressure denial/replay; all five exact candidate gates passed; merged at restricted internal scope. No public provider selection. Earlier provider formatting failure corrected. Main PostgreSQL 47156261811, AWS 47156261794, controlled 47156261826, SQLite 47156261797 passed; MCP 47156261791 passed.

SQLite CLI 4829537 merged at experimental scope: actual executable and pressure 47158864791, packaging 47158864863, MCP 47158864754 passed; controlled and rootless on cc89484 passed (47158718430, 47158718589). PostgreSQL next: durable table/role validation and native connection loss tests before manager integration. Do not permit remote ownership transfer solely because an advisory lock becomes available.

PostgreSQL storage-only hardening 1c79446 passed actual PostgreSQL TLS/role/termination acceptance 47159902658 and packaging 47159902657; merged at storage-only scope. New local-owner candidate da7bee1 is on persistence/postgres-local-owner, with distinct namespace, config identity tied to deployment and private lock inode, exact-generation checks before manager actions, and disposable TLS PostgreSQL/Docker execution/connection death/copy-refusal fixture. It is based on the earlier PostgreSQL branch, so preserve the SQLite CLI merge when integrating. Exact tests pending; do not claim distributed fencing, cross-host failover, or production support. No external resources or release.

PostgreSQL local-owner da7bee1 native database and Docker passed (47161345681); controlled 47161345977 failed only gofmt before tests. Reconciled with current main at dfc1c3e, fixed formatting, then added durable owner.binding before database connect and per-operation local identity verification. Exact candidate gates pending. No public launcher, cross-host fencing or failover; active-attempt connection loss still requires dedicated acceptance.

### Accepted PostgreSQL local-owner checkpoint

The internal local-owner integration e8e39e8 passed [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192218), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192214), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192305), [rootless regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191913), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192105) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191722). Merged at restricted local-owner scope. Wrong deployment/copy and missing marker refusal verified. Active-attempt connection-loss recovery remains a separate candidate (17ca185); two gofmt gates failed before runtime tests, corrected using local gofmt reproduction. Optional PostgreSQL executable candidate c098967 requires explicit selection and trusted verified TLS configuration, with redacted driver errors and actual executable acceptance pending. Neither candidate grants distributed failover or production support. No external resource provisioning or release.
