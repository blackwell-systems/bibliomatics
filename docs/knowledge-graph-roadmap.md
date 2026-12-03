# Native publication knowledge graph roadmap (K0–K7)

**Status: K0 native/parser/publishing checks passed; packaging/MCP pending at checkpoint. K1 single-entry projection candidate; acceptance pending.** The [encoding feasibility study](knowledge-graph-study.md) is closed with GCF deferred. Existing publication validators, evidence and job ownership remain authoritative. A graph is a read-only derived view, not a source of truth, an execution planner or approval authority.

| Phase | Scope | Exit criteria |
| --- | --- | --- |
| K0 | Internal typed model and identity contract | Deterministic canonical representation, exact namespace/snapshot boundaries, relation endpoint types, strict limits, negative validation and cancellation tests |
| K1 | Deterministic projection from existing reports | Actual public parser/concept/dependency fixtures, no hidden I/O; validated report identity joins; parity with existing analyzers; explicitly unavailable/unsupported data |
| K2 | Evidence-aware relationships | Multiple evidence locators, declaration vs observation vs verification, missing/unknown states, exact digest and precision; no inferred truth |
| K3 | Bounded traversal and impact | Deterministic typed direction/filter, max nodes/edges/hops/bytes, cancellation, explicit partial/truncated and boundary semantics; compare existing impact queries and benchmark |
| K4 | Snapshot comparison | Scope-bound immutable identities, distinguish snapshot-local IDs, semantic changes and missing coverage; no cross-edition conflation or automatic action |
| K5 | Shared graph inspection service | Bound workspace/edition/receipt, checked artifact reads, capabilities, bounded paging and freshness recheck; fail closed for stale/unavailable and mixed evidence |
| K6 | MCP read-only graph tools | Typed schemas, CLI/MCP parity, named-client and hostile manuscript tests, capability and byte limits; no execution authority |
| K7 | Studio graph exploration | Read-only bounded navigation, accessible keyboard/labels, explicit evidence state and truncation, shared service parity |

## Design constraints

Root Go module remains standard-library-only. Canonical JSON baseline; no graph database, mandatory GCF or new persistence provider. Do not infer unsupported semantic edges or let graph data become commands. Versioned IDs are typed, namespaced and snapshot-bound; author labels can be stable across snapshots only where the original contract guarantees them. Node indices and conversion event positions never become durable identity. Preserve provenance rather than inventing confidence scores. Multiple locators can support a relation; missing observations do not imply absence. An exact report digest is not a signature, proof of correctness or authorization.

```mermaid
flowchart TD
  V[Existing validated publication artifacts] --> P[Deterministic typed projection]
  P --> Q[Bounded graph queries and diff]
  Q --> S[Shared evidence-bound read service]
  S --> CLI[CLI]
  S --> MCP[MCP read-only]
  S --> UI[Studio]
  E[Durable job ledger] --> O[Existing execution authority]
  S -. evidence only .-> O
```

K0 should not introduce a public command, persisted graph, model runtime, or new authority. Keep A2.3 execution integration a separate workstream, using a single authoritative job owner. Security/release acceptance in #1 and #2 continues independently. No release authorized.


## K0 candidate contract

`internal/knowledge` defines the first internal graph model: typed IDs (kind, entry namespace where required, key) within publication/edition/snapshot scope; lowercase SHA-256 snapshot and report labels; typed directed predicates; multiple structurally validated source references per node/edge; deterministic canonical JSON and digest; owned copies; explicit record/byte limits and cancellation. IDs are meaningful only within their graph scope. A block index is canonical decimal and snapshot-local. Local references cannot silently cross entry namespaces. Cycles remain representable: the existing validators determine manuscript correctness.

No artifact reading, sealed-snapshot joins, query/traversal, decoder, graph persistence, public command, MCP or Studio changes in K0. The caller is responsible for trusted scope and actual source identity; structural references are not authenticated or verified claims. K1/K2 must validate those joins and retain missing/unknown/negative evidence; K3 adds traversal and result-budget behavior. The constructor has a bounded synchronous sort/encode stage with cancellation checks around it, not preemptible sorting. No production-support claim until gates pass.


## K1 candidate

The internal projection consumes exact bytes and caller-supplied expected SHA-256 digests for a single parsed document, its standalone concept report (including document findings), and dependency graph. It re-runs the existing concept analyzer against the document and declarations and requires complete report equality, checks dependency shape and the document entry, preserves global matching rules and negative findings, and emits typed declared/observed relations with source artifact, digest and record locator. Blocks and anchors remain entry scoped. Unresolved local references are distinct; absent definition anchors and unknown prerequisites are recorded as unprojected; external or unclassified references are counted rather than fabricated. No arbitrary file reads. The dedicated workflow generates actual public reports using the existing parser and CLI, then runs the native projection and tests. It also checks K0 construction cost.

The input digest is not authenticated: caller-supplied digests and scope do not prove that reports came from the same verified receipt. The dependency report cannot be independently joined to an edition from its schema alone. K5 must obtain them from the same verified receipt, not from agent arguments. K1 currently handles single-entry standalone concept reports, not multi-entry concept events or arbitrary formats. Coverage, editorial and receipt graph links, comprehensive include provenance and evidence state, and report-size scaling are not complete. Failure at limits is explicit; no partial graph is returned. No public API or new authority.
