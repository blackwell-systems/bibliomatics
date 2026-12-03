# Development handoff

## Current checkpoint

Current accepted implementation: [5062fbe](https://github.com/blackwell-systems/bibliomatics/commit/5062fbe62eb8f38afb99015e386d5858d3821a5e). This is a pre-release development checkpoint, not publication or distribution approval. [Historical handoff records](HANDOFF-HISTORY.md) retain the full chronology, including superseded next-step instructions; use this page for current priorities.

| Workstream | Current state |
| --- | --- |
| Native core, shared inspection | Accepted public synthetic verification suite |
| MCP / Studio | Verified read-only previews; named-client, browser/accessibility and redistribution gates remain |
| Controlled execution | Docker default and explicit rootless Podman Linux single-slot foreground preview; internal parallel and combined envelope accepted, public scheduling not enabled |
| Persistence | P0–P2 and experimental P3a/P3b SQLite manager integration merged; no public selector |
| Documentation | D0–D11 workstream; see [documentation roadmap](docs/documentation-roadmap.md) |
| Release | No release authorized |

## Active engineering candidates

- PostgreSQL: [c6bdcc0](https://github.com/blackwell-systems/bibliomatics/commit/c6bdcc05fb479767798fdca06b77fe68acc82dc9), storage-only native-service checks passed; integration, restart/role/TLS and distribution review remain.
- AWS: [2acc70a](https://github.com/blackwell-systems/bibliomatics/commit/2acc70a529d1621655b9b1bd0a8f32f7c28228f5), conditional S3 and DynamoDB SDK contract candidate; exact lock gate, cloud/IAM acceptance and accounting remain.
- Migration: [b9c86aa](https://github.com/blackwell-systems/bibliomatics/commit/b9c86aa01b4430bc5825afc6d43586e79df5ace4), export and inert staging candidate; source retirement, activation and selection outstanding.
- SQLite: integrated Docker/Podman acceptance and SQLite-only ENOSPC passed; combined physical journal/page accounting and public selection remain gated.

Review exact candidate CI and reconcile current main before promotion. Keep optional providers in separate modules. Do not weaken permissions, broaden runtime authority, copy private manuscripts, or create release tags. See [AGENTS](AGENTS.md), [roadmap](ROADMAP.md), [provider design](docs/persistence-providers.md) and [architecture](docs/architecture.md).

## Documentation priority

Start with user-visible correctness, quickstart hierarchy, installation and navigation. Keep historical evidence intact; use real public synthetic fixture screenshots, not generated mockups. Track gates separately from implementation.

## Native CLI and documentation

CLI0 introduces a native top-level registry and deterministic JSON/Markdown command discovery. Existing handlers retain flag parsing and runtime authority. Follow CLI1–CLI4 in [CLI roadmap](docs/cli-roadmap.md). D-series work continues; concept tutorial rehearsal 47149701301 and screenshot import helper rehearsal 47149811347 passed. Newer API/multi-language tutorial and expanded navigation gates must be checked; no pinned screenshot set yet.

CLI1 candidate on cli/native-flag-metadata: all leaf and nested action flag definitions shared with versioned catalog and hierarchical help. Existing parsing and operator validation retained. Require exact integrated CI and controlled operation regression before promotion; no new authority or dependency.

CLI2/CLI3 candidate adds static Bash completion and generated per-path flag reference with native CI artifact. Zsh/Fish/PowerShell and full acceptance remain pending; no changes to authority or root dependencies.

CLI2/CLI3 Bash and reference accepted at 08a898f (47153007775). Multi-shell candidate adds bounded static Go candidate matching plus Zsh/Fish/PowerShell 7 adapters; exact CI and interactive acceptance pending. No dependency or authority changes.

Multi-shell candidate extends CI beyond syntax: Zsh adapter mock compadd, Fish complete -C, PowerShell TabExpansion2 and action/value boundary checks. These tests require actual installed interpreters and must pass on the exact commit before promotion. PowerShell parameter AST handling is restricted to literal option names; no evaluation of user expressions.
