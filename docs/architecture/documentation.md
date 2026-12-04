# Documentation maintenance

Documentation is part of the product contract, not an optional follow-up. Update it in the same changeset as behavior, interface or architecture changes.

| Change | Documentation to review |
| --- | --- |
| New or renamed CLI command/flag | README command table, help text, [CLI guide](../cli.md), example and tests |
| Service operation, schema, permission or limit | [Shared services](../shared-services.md), security, architecture, adapter roadmaps |
| New runtime, dependency or toolchain | Installation prerequisites, release and notice policy, architecture decision if significant |
| Parser, renderer or report change | Relevant contract guide, runnable fixture, troubleshooting |
| Milestone or verified capability | README status, roadmap, changelog, handoff and acceptance record with exact CI evidence |
| New user-visible workflow | Documentation home, quickstart or adoption guide, reproducible test |

Architecture diagrams use Mermaid in Markdown so they remain version-controlled alongside their descriptions. Label verified, candidate and planned paths separately, show authority and dependency boundaries, and link to the detailed contract. A diagram must not imply that an unimplemented adapter exists. Decision records explain significant tradeoffs and are superseded rather than silently rewritten.

## Verification before merge

Review internal links, command examples and current availability claims. Keep the documentation navigation test and executable quickstart checks green. They catch missing linked files, undocumented CLI commands and regressions in runnable examples; they do not establish that every sentence is correct or that every diagram renders. Review Mermaid diagrams and prose when changing them.

Keep the public documentation independent of any private publication. Never copy private examples, paths, reports, internal roadmaps or credentials into public issues, docs or CI. Use synthetic fixtures.

For contributors and agents, see [CONTRIBUTING](../../CONTRIBUTING.md) and [AGENTS](../../AGENTS.md).

The [documentation roadmap](../documentation-roadmap.md) tracks user-focused learning paths and acceptance. The maintained navigation test also includes the glossary, installation, architecture views, agent workflow, demonstrations, handoff and llms.txt. Browser capture uses the public synthetic fixture only; never replace real captures with fabricated UI. The link check does not verify anchors, external URLs, Mermaid rendering or every CLI flag.

The new [concept tutorial](../../examples/concept-dependencies/README.md) is exercised in native CI with the real parser and asserts both success and deliberate failure. Acceptance of this new fixture depends on the exact integrated run.

For screenshot refresh, use the explicit [import helper](../../scripts/import-studio-captures.sh) against a successful integrated main run. It records exact byte digests and rejects stale relevant source. The helper requires separate maintainer visual review and never commits automatically.

Navigation checks now discover Markdown files under docs/ and examples/ rather than requiring each guide to be manually listed. A screenshot provenance test checks all six expected names, image dimensions, full PNG decoding, byte lengths and SHA-256 hashes once assets are imported. Before the first import it explicitly skips rather than claiming screenshot verification. External links, anchors, Mermaid syntax, full flag coverage and actual visual freshness are separate checks.

The native command registry is the source of the [generated command catalog](../command-catalog.md). Regenerate with `go run ./cmd/bibliomatics commands --format markdown > docs/command-catalog.md` after changes; CI compares exact output. The accepted flag schema and four-shell completion are tracked in [CLI modernization](../cli-roadmap.md).

The accepted CLI flag metadata reuses actual standard-library flag registrations for every command path. It distinguishes repeated values and typed defaults, but does not infer conditional validation rules. The hierarchical help path constructs flag sets without invoking handlers. CLI1 passed integrated and controlled acceptance; retain per-path regression tests.

The accepted `commands --format reference` renders flag registrations for all command paths. Native CI emits the JSON catalog, Markdown flag reference and Bash completion as a single downloadable artifact, and verifies actual shell suggestions and delimiter boundaries. No workspace or dynamic values enter completion.

D10 adds the optional [local Hugo preview](../../site/README.md), built from tracked Markdown at HEAD, with read-only CI and rendered internal-link checks. Dedicated site workflow 47153512035 and integrated rehearsal 47153511776 passed on c26cfdd. No second maintained content tree, Pages enablement or deployment. Mermaid rendering, anchor verification, pinned site toolchain and accessibility acceptance remain separate tasks.

D11 [self-verification](self-verification.md) passed its integrated rehearsal 47155137009 and site preview 47155136782 at 8be85fd. The actual command inventory and independently authored CLI table are reconciled using AsciiDoc projection, missing-row detection and draft release denial. No general Markdown parsing or editorial approval claim.

The Zsh/Fish/PowerShell 7 wrappers use the shared pure-Go metadata matcher. Actual interpreter adapter checks passed alongside Bash, generated reference and complete integrated packaging (47156816879). No workspace read or execution is performed by completion; wider interactive terminal/platform acceptance remains separate.

Keep current status in the master and domain roadmaps; use the handoff for active failures and exact evidence. Historical checkpoint descriptions are not current support claims. Review optional-provider scope in README, installation, CLI, security, releases and agent-facing discovery together when promoting a provider. The PostgreSQL active-loss result assertion currently fails; do not promote its launcher or claim full recovery until resolved.
