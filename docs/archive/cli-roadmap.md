# Native CLI modernization (CLI0–CLI4)

Decision: retain the Go standard library and existing command semantics. Cobra is a mature alternative but introduces dependencies and different flag/error conventions; reconsider if native maintenance outweighs the benefit. Do not build a general-purpose CLI framework.

| Phase | Scope | Status |
| --- | --- | --- |
| CLI0 | Typed top-level registry, existing handler dispatch, static command catalog | Accepted: integrated rehearsal 47151466435 passed |
| CLI1 | Shared flag construction for execution, help and structured metadata; hierarchical help | Accepted: integrated 47152425681 and controlled 47152425509 passed |
| CLI2 | Completion for Bash, Zsh, Fish and PowerShell; no dynamic workspace access | Bash accepted (47153007775); Zsh, Fish and PowerShell 7 adapters accepted with actual interpreter checks (47156816879); broader interactive acceptance pending |
| CLI3 | Generated complete command reference and machine-readable flag schema | Generated catalog, shared JSON flags and full Markdown flag reference accepted (47153007775) |
| CLI4 | Compatibility, diagnostic consistency and platform tests | Default integrated packaging and real shell adapter checks passed; shared operator refactor preserves repeatable input metadata; broader interactive platform and compatibility checks remain |

The registry is not an authorization service. Metadata describes conservative effects, not whether a caller may invoke a command. CLI discovery does not change parser, execution, storage, approval or MCP authority. Retain existing 0/1/2 exit semantics and stdout/stderr separation; preserve repeatable flag values, argv after delimiters, existing defaults and action-specific constraints.

See [CLI reference](../cli.md), [generated catalog](../command-catalog.md), and [documentation roadmap](documentation-roadmap.md).

The default catalog intentionally excludes optional-provider flags. The [SQLite jobs-only executable](../../storage/sqlite/CLI-PREVIEW.md) shares the native operator handler and adds explicit provider selection. The PostgreSQL executable remains a blocked candidate; see [persistence roadmap](persistence-roadmap.md). Do not generate default command metadata from an unaccepted optional launcher.
