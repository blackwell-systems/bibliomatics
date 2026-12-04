# Authoring scope — archived transaction experiment

**Decision: use ordinary Git and editor workflows.** Bibliomatics checks and explains a publication; it does not own manuscript history, approval, application, or rollback.

Use a branch or worktree, edit with an authorized editor, run trusted verification in a separate run directory, inspect the resulting exact current receipt, review the diff through existing Git tooling, then integrate using the normal human review process. See [workflow contracts](../agent-workflows.md) and [product scope decision](../decisions/0002-product-scope.md).

The A4 experiment implemented immutable proposals, receipt-bound staging, candidate verification binding, durable review decisions, a revision ledger and content archives. A later candidate connected these to a restricted managed revision-selection service. None had a public CLI, MCP or Studio authoring interface. It duplicated Git responsibilities and introduced separate persistence, recovery and security obligations.

Preserved at [archive/a4-transactional-authoring](https://github.com/blackwell-systems/bibliomatics/tree/archive/a4-transactional-authoring), pinned to [bc724fc](https://github.com/blackwell-systems/bibliomatics/commit/bc724fc68e5d3ca0d0b9b7f6eaae728b9d928d30). That archive includes unmerged candidate work; preservation is not acceptance. Historical evidence and the original roadmap remain there. Do not merge archived A4 descendant branches into the active product. No original manuscript data or consumer repository was changed.

The active code removes the isolated A4 packages/services/tests and A4-only evidence helpers; the established receipt verification API, controlled jobs, semantic graph, CLI, MCP, Studio and A3 rehearsal are retained. A new application or revision management system requires a separate maintainer scope decision and observed user need.
