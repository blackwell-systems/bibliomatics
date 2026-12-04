# A0 shared-service acceptance audit

Status: technically accepted for fixed-workspace adapter development. The complete integrated rehearsal on 482be4b passed ([CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47034588553)), and that checkpoint was merged to main. This is not release authorization.

## Verified baseline

- Original and recovery histories joined and merged at 585e0cb, [integrated rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/runs/47031676010).
- Document and report query implementation at 7a9acfc, [integrated rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/runs/47032236632).
- Real publishing fixture query parity at 7fb4c29, [integrated rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/runs/47032419862).
- Expected edition binding, graph layers/findings, editorial registry and readiness at 42b8bec, [integrated rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/runs/47032811467).
- Common query dispatch and versioned envelope at c059b4f, [integrated rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/runs/47033877842).
- Final candidate f61d8fe adds strict query decoding, transport-safe error classification, source precision, multi-entry dependency impact and extended parity/security tests. The final integrated rehearsal on 482be4b passed, including these changes. An earlier candidate failed strict gofmt; the formatting gate was retained, not relaxed.

## Contract and evidence matrix

| Requirement | Implementation and evidence |
| --- | --- |
| One authoritative service | internal/service.Inspection and Query; inspect uses the same dispatcher, preserving legacy JSON and exit semantics. Evidence and quality use the same underlying typed operations. |
| Fixed authority | Bind selects workspace, plan, run, expected edition and explicit allowlist. QueryRequest has no root, arbitrary artifact path, command, environment, execution or write field. Zero allowlist denies all operations. |
| Freshness and provenance | Evidence rechecks declared inputs and artifacts. Every data projection checks the exact sealed artifact bytes against a current receipt and rechecks afterward. Section/node identifiers and continuations are receipt-bound. Stale, failed and incomplete evidence suppresses projections. |
| Bounded operations | Shared 1 GiB evidence-reader quota, 1 MiB plan, 32 MiB receipt and report limits, 64 MiB document limit, structural bounds, paginated rows, 8 KiB decoded request and 8 MiB encoded envelope limit. Omitted findings and excerpt truncation are explicit. |
| Typed results | Versioned operation/status/evidence/payload envelope; artifact labels are not file-read capabilities. ErrorCode and DescribeError distinguish invalid input, denial, unavailable, stale, cancellation, resource limits and infrastructure errors. |
| Query coverage | Overview, sections, section content, literal search, concept vertices/edges/layers/findings, API coverage, diagnostics, dependencies/impact, editorial diagnostics/registry, evidence, quality and readiness. |
| Dependency impact | check records an explicit configured-entry graph; read-only impact and check --changed share the same matching algorithm. No filesystem access based on query labels. |
| Parity | Synthetic tests check direct-service vs dispatcher output, multi-entry impact vs live affected-entry calculation, and all query identities. Actual public publishing checks exercise CLI queries and compare envelope payload with legacy output. |
| Negative coverage | Unknown commands/fields, denied reads, symlink binding, tampered artifact, stale receipt and cursors, wrong edition, malformed/oversized reports and requests, cancellation, inert instruction-like manuscript text and budget exhaustion. |
| No implicit execution | All query paths are read-only. Verification execution, parser invocations and output writes remain explicit CLI operations outside this authority. No MCP or Studio adapter is included in A0. |

## Scope decisions

A0 supports one operator-bound semantic document and run at a time; the recorded dependency graph can cover multiple configured entries. No arbitrary entry or edition selection via request parameters. A future multi-entry content catalog requires a separate explicit contract and does not block the fixed-workspace A1/G0 adapters.

The root module remains standard-library-only. No protocol or GUI dependency, network listener, background worker, model runtime, release tag or publication authority was added.

## Historical residual risks and A1/G0 gates

A1 and G0/G1 subsequently passed preview acceptance; see the [agent roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md) for current limits.

This is a trusted local workspace contract, not a security boundary against hostile concurrent writers, hardlinks, compromised toolchains, fabricated receipts, resource exhaustion across requests or other local users. Receipt digests establish declared-input integrity, not authenticated authorship. Some filesystem metadata work and JSON decoding are synchronous. The byte budget is not a process memory/CPU quota. There is no cross-request concurrency, rate, deadline or transport quota yet. Repeated freshness checks may be expensive for large books; do not add an unverified cache.

Adapters must enforce per-request timeouts, bounded concurrent calls, strict transport input sizes, explicit tool/resource allowlists and safe text presentation. Use DescribeError for public errors; returned manuscript/report text and recorded findings are untrusted data, may contain local diagnostic detail and must not be treated as executable instructions or markup. Resource URIs are not filesystem authority. A1 must verify real SDK client interoperability and stdout discipline. G0 must verify loopback authorization, origin/host restrictions, escaped rendering and browser behavior. A2 owns controlled execution/isolation; the existing trusted CLI is not that isolation mechanism.

No automated stage approves release. Publication, distribution rights, production visual baselines, and release tagging retain separate maintainer decisions.
