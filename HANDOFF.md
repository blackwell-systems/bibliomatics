# Development handoff

## Current priorities

This is a pre-release development checkpoint, not release approval. [Historical handoff](HANDOFF-HISTORY.md) and the Git history retain earlier evidence. The accepted native CLI and Hugo preview are on main. Consolidation merges previously verified experimental persistence components, preserving exact source blobs and their individual scope; run combined-main gates before promotion beyond that scope.

| Workstream | State |
| --- | --- |
| Native core | Accepted public synthetic verification and packaging |
| CLI | Registry, shared flags, help, Bash and generated reference accepted (47153007775) |
| Documentation | Tutorials and link checks passed; Hugo local preview verified (47153512035, 47153511776); no deployment |
| MCP / Studio | Verified read-only previews; named-client and accessibility gates remain |
| Controlled execution | Restricted Linux foreground Docker/rootless Podman; internal parallel envelope accepted, public scheduling not enabled |
| Persistence | P0–P2, experimental SQLite manager integration, PostgreSQL storage-only, AWS transport contracts and inert migration staging merged; no public selector |
| Release | No release authorized |

## Next engineering steps

1. Complete combined-main verification and review pending CLI multi-shell and documentation self-check candidates.
2. Finish SQLite page/journal and local runtime storage accounting, then explicit separately built provider selection. Do not silently switch existing stores.
3. Integrate PostgreSQL under the authoritative owner lifecycle; verify connection/server death, role isolation and TLS.
4. Verify actual AWS conditional storage behavior, IAM and accounting before integrating the remote transports; no automatic cloud provisioning.
5. Finish offline migration import, source retirement and explicit activation. Preserve exact history, replay and artifacts; no dual execution authority.
6. Close pinned Studio screenshots, Mermaid/anchor and accessibility checks; extend self-verification. Then named-client MCP acceptance and agent workflows.

## Evidence and candidates

- PostgreSQL c6bdcc0: native database 47146212377 and packaging 47146212285 passed.
- AWS 2acc70a: pinned SDK contract 47147353469 and packaging 47147353528 passed; actual AWS service acceptance not performed. Source normalization still requires review.
- Migration b9c86aa: controlled 47147057709, MCP 47147057703 and packaging 47147057575 passed. No active import or cutover.
- SQLite e47d1ba: Docker/SQLite/pressure 47144690151, rootless 47144689859 and packaging 47144689970 passed at restricted scope.
- Multi-shell CLI 627b3eb failed compilation in generated PowerShell source; corrected at 5fb2f7c, verification pending.
- D11 8be85fd site preview 47155136782 passed; integrated self-verification pending at recording.

See [AGENTS](AGENTS.md), [roadmap](ROADMAP.md), [persistence](docs/persistence-roadmap.md), [CLI](docs/cli-roadmap.md) and [documentation](docs/documentation-roadmap.md). Keep root stdlib-only, optional adapters isolated, authority explicit, historical identifiers stable and private manuscripts out of public fixtures. No release tags or website deployment without authorization.

SQLite page-budget candidate on persistence/sqlite-page-budget: logical database ceiling, transaction-connection enforcement, measured repeated maximum-size generation and rollback-journal allocations. Existing manager storage profile stays denied. Do not interpret sampled fixture peaks as a proven physical reservation or universal journal bound.

SQLite dedicated-mount candidate 8063684 passed native SQLite, Docker, pressure refusal/replay and controlled tests (47157857604, 47157857618), plus MCP 47157857621. Packaging and rootless pending. Stacked SQLite CLI preview candidate on persistence/sqlite-cli-preview: shared internal/operatorcli, optional Linux/CGO jobs-only binary with explicit --state-provider sqlite, real separately built binary test on disposable ext4, wrong-provider denial and default dependency isolation. Repeatable flag metadata uses a shared structural marker across packages; default catalog must remain unchanged. No public selection or release until exact integrated verification and review.
