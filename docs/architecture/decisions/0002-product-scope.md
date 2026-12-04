# ADR 0002 — Publication intelligence and product boundaries

Status: accepted as product-scope direction in PR #3, merged at ef43646. This is not release or deployment approval.

## Decision

Retain the standard-library-only local publication verification and intelligence toolkit, native graph, CLI, optional MCP and Studio. Preserve the previously merged internal A4 proposal, staging, evidence-bound review, decision and revision primitives. The more advanced unmerged A4 application remains on the [authoring archive branch](https://github.com/blackwell-systems/bibliomatics/tree/archive/a4-transactional-authoring). No public authoring or approval authority is introduced.

Separate logical responsibilities: publication intelligence; authoring intelligence; execution infrastructure; persistence infrastructure; product interfaces; future hosted services. These are not new modules or deployable services. Audit actual imports and consumers before moving packages or exposing an integration API.

Git and external editors remain preferred source/history owners. Reassess custom revision retention and ledger implementation against existing Git and artifact storage before further A4.4 development. Preserve semantic preconditions, exact candidate evidence, human authorization, conflict detection and idempotency; verification is not approval.

Keep existing optional execution and persistence profiles at documented experimental scope, preserve safety and tests, and retain deployment gates [#1](https://github.com/blackwell-systems/bibliomatics/issues/1) and [#2](https://github.com/blackwell-systems/bibliomatics/issues/2). Archive specialized graph encoding research, not the native graph.

## Sequencing

1. Complete: restore merged A4 and reconcile documentation.
2. Complete at audited core scope: audit package dependencies and trust boundaries.
3. Complete for consolidation: native, Docker, publishing, Hugo and packaging checks passed; prior optional-module acceptance retained because production implementations are unchanged. Separate optional-module reruns were not performed at the final head.
4. Prioritize actual publication adoption, independent agent evaluations and named-client MCP acceptance.
5. Reassess A4 revision storage and a Studio review workflow with concrete acceptance fixtures.
6. Complete release readiness; discover hosted demand before implementing cloud services.

No new providers, migration routes, distributed schedulers, remote execution authority, proprietary source history, or cloud dependencies without demonstrated need and explicit scope review. No production release or deployment approval is implied.
