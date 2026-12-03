# Publication knowledge graph feasibility (KG0–KG5)

**Status: closed (KG5 defer decision).** The feasibility workstream is closed with a **defer GCF integration** decision. Verified [research source](https://github.com/blackwell-systems/bibliomatics/commit/b12db93b0e8222b3e3c8e9963a3d2c291e237f45) passed [graph study](https://github.com/blackwell-systems/bibliomatics/actions/runs/47186464013) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47186464135). Continue native graph engineering under [K0–K7](knowledge-graph-roadmap.md). Keep the isolated experiment; no GCF production dependency, graph database, authority change or release. Actual model runs, broader fixtures and runtime performance remain future evidence, not completed experiments.

## Research question

Can an evidence-aware graph projection of existing publication data improve bounded agent inspection and change-impact analysis, and can GCF reduce the cost of transferring that graph without weakening semantic fidelity? These are distinct hypotheses: useful graph queries may justify a projection even if GCF is rejected; GCF generic encoding may help even if graph-profile encoding does not.

## KG0: source inventory

Bibliomatics checkpoint [b0dd0c8](https://github.com/blackwell-systems/bibliomatics/commit/b0dd0c8e6b78720beeaf7f780db5b53e6727ba88).

| Existing authority | Source | Relations or evidence | Limits |
| --- | --- | --- | --- |
| Parsed document | `internal/document/document.go`, `semantic.go` | Block parent, anchor, inline owner/target, include provenance and consumed source | Node indices are snapshot-local; inline events are not unique byte ranges; unowned inline events explicit |
| Declared concept graph | `internal/concepts/graph.go` | Prerequisite → dependent, definition anchors, ordered definition/use events, layers, findings | Author declarations, not inferred conceptual truth; complete ordering withheld on cycles |
| Dependency impact | `internal/validation/dependency_graph.go`, `internal/service/dependencies.go` | Configured entry → required/missing optional file; literal global dependencies/prefixes; affected-entry query | Not full renderer graph; path labels do not authorize file reads |
| API coverage | `internal/inventory`, `internal/goinventory`, `docs/inventory.md` | Symbol identity, coverage disposition, section/review association | Coverage is not proof of correctness |
| Editorial registries | `internal/validation/registries.go`, `internal/service/editorial.go` | Claim/finding entries, registry state and evidence links where explicit | Preserve unavailable, policy-off, not-configured and recorded states |
| Verification | `internal/evidence/evidence.go`, `internal/quality/quality.go` | Receipt → input/artifact digests, edition, plan, outcomes | Integrity record, not signature, approval or authorization |
| Inspection | `internal/service/query.go`, `report_page.go` | Bound snapshot, status, evidence/artifacts, explicit capability, pagination | 8 MiB query response ceiling and 8 KiB request ceiling; no arbitrary file reads |
| Execution | `internal/operations`, `internal/persistence` | Job/attempt, idempotency, result/receipt and runtime identity | Authoritative durable state stays independent; graph is not admission or execution authority |

No inferred edge should silently gain the status of declared or observed evidence. Preserve missing/unknown/stale and negative findings. Existing independent validators remain authoritative. Start with concepts/anchors; add verified include, cross-reference, coverage, claim and receipt links only after explicit identity/provenance joins can be demonstrated.

## KG1: proposed graph projection

Use a pure, deterministic, snapshot-scoped typed projection; do not introduce a graph database. Node identity is typed, namespaced and bound to the publication/edition/snapshot. Keep source identifiers readable where possible; encode whitespace/reserved characters reversibly. Never use GCF local IDs as durable entity IDs. Distinguish stable author IDs from snapshot-local block indices and unresolved anchors. Directed predicates have documented direction. Preserve source report identity, evidence locator/precision, original relationship states, ordering, finding status and coverage gaps. Graph traversals must have explicit hop/node/edge/byte bounds, cancellation, stable order and completeness/truncation metadata. A partial graph must not imply absence.

```mermaid
flowchart TD
  D[Validated document and concept reports] --> P[Deterministic typed projection]
  A[Dependency and coverage reports] -. later .-> P
  E[Editorial and verified evidence] -. later .-> P
  P --> J[Canonical JSON baseline]
  P --> T[Bounded topology projection]
  T --> G[Experimental GCF graph codec]
  J --> M[Future read-only inspection]
  G -. optional after decision .-> M
  S[Existing durable job state and owner] --> X[Execution authority]
```

Initial experiment only: concepts and definition anchors, prerequisite → dependent and concept → definition-anchor edges; exact report retained as a sidecar. Use actual parsed public synthetic fixtures and a reversed teaching-order negative case. An identical topology must not hide different findings or source order. Report-only experiment is offline, not a sealed snapshot service or production API.

## KG2: GCF compatibility review

Reviewed pinned [GCF SPEC.md](https://github.com/blackwell-systems/gcf/blob/6a9bf17dedf0d6a28b192bd8ed2d0bab9ac32863/SPEC.md) sections 5–6a, 10, 12, 16–17 and [Go implementation](https://github.com/blackwell-systems/gcf-go/blob/60359da93a77656bb146b8824724725b7c571777/gcf.go). The graph profile has sequential/session-local IDs, extensible kinds, whitespace-free qualified name and discovery provenance, two-decimal relevance score, distance groups, typed directed edges with limited diff status. Arrow `@target<@source predicate` is directed toward target. The encoder sorts by distance/score, and filters out dangling edges; therefore validate endpoint closure and exact decoded topology independently. It does not serialize the optional Go Symbol signature/components in this encoder. No arbitrary per-node or per-edge metadata in that profile; a graph-only encoding cannot replace full publication semantics.

| Candidate | Fidelity boundary | Study decision |
| --- | --- | --- |
| Compact JSON | Full typed fields and evidence | Baseline; keep canonical source representation |
| GCF generic | Arbitrary structured record, verify strict round trip on publication data | Candidate; compare full semantic record |
| GCF graph | Fixed topology fields; limited provenance tokens | Candidate for bounded topology only |
| GCF graph + exact metadata sidecar | Topology plus original evidence | Measure total bytes/tokens including sidecar and framing |
| Session/delta | Cross-turn reuse of local IDs and pack roots | Later experiment only; require exact snapshot/edition/capability binding and resync |

Unknown/unranked score is a study placeholder 0.00, not confidence, importance or probability; all nodes in the full-graph experiment are targets, not measured query distances. Do not conflate GCF pack roots with Bibliomatics snapshot identity. No untrusted instructions, commands, arbitrary query paths, graph-driven approvals or execution privileges.

## Research phases and gates

| Phase | Deliverable | Acceptance |
| --- | --- | --- |
| KG0 | Source inventory, semantic boundaries | Reviewed source paths and explicit gaps (this document) |
| KG1 | Typed read-only projection prototype | Determinism, collision/endpoint validation, exact report provenance; negative findings never erased; reference parity |
| KG2 | Pinned official Go codec experiment | Decoded topology equality, fail closed on dangling/duplicate IDs, escaping, no silent loss; generic full record fidelity |
| KG3 | Reproducible format and query benchmarks | Small public fixtures + generated sparse/dense larger cases; identical topology, compact JSON baseline, full-record baseline, graph plus metadata total; actual token counts by named pinned tokenizer, latency/allocations, cold/warm and overlapping query sequences |
| KG4 | Held-out agent evaluation | Fixed prompts and answer schema; blind randomized paired arms; same models/settings/data/budgets; graph task accuracy, provenance correctness, missing/unknown honesty, unsafe overclaim rate, tokens and latency; record failures and uncertainty |
| KG5 | Decision record | Adopt projection only if useful; adopt optional GCF only if fidelity and cost/accuracy gates pass; otherwise keep JSON and defer |

Proposed pre-registered evaluation gates (maintainer may refine before KG4): 100% deterministic topology/provenance checks, no fabricated evidence or authorization in any format, no observed material accuracy regression versus compact JSON (paired interval reported), and at least 20% median *total input token* reduction on representative graph queries to justify GCF integration. Not a claim that these thresholds have been met. Count schema instructions, IDs, sidecar, framing and resync traffic; compare to bounded JSON subgraphs, not padded full manuscripts. Use at least two independently chosen model families and multiple runs per held-out case. No model calls or API spend authorized by this study setup.

Tasks: direct/transitive prerequisites, reverse impact, definition location and use order, changed dependency impact with missing optional and global prefixes, coverage disposition, claims with unavailable evidence, stale receipt, truncated traversal and malicious manuscript instructions. Add cross-edition anchor collisions and Unicode/whitespace IDs. Ground truth comes from existing validators, not model judgments.

## Reproduce initial experiment

See [study harness](../studies/knowledge-graph/README.md). Only public synthetic material; no private manuscript, credentials or cloud provisioning. Initial experiment measures UTF-8 bytes and official-codec round-trip equality, not tokens or model accuracy. Study module and pinned checkout are isolated from the default root and release artifacts. GCF code is inspected at the pinned revision; upstream benchmark claims do not establish results for Bibliomatics.

## Decision boundary

Do not delay unrelated security fixes or release acceptance (#1/#2). Before execution-enabled MCP/Studio graph-driven workflow design, conclude KG5 with a written integrate/defer/reject decision. No new provider or durable graph persistence, vector database, agent execution policy, public API or production GCF import until separately approved.

## Initial measured checkpoint and extended experiment

[Initial CI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47183750806) passed on faaa3a3. Both positive and reversed fixtures had 4 nodes, 3 edges, 623-byte object JSON topology and 324-byte GCF graph. The valid case had zero findings; reversed had two. Valid full exact-report JSON 2395 bytes, generic 2140, graph plus exact-report sidecar 2120; negative 2667/2412/2392. These are byte counts, not model tokens, and repeated object keys plus raw report strings are not the strongest semantic baseline.

Extended study: public acceptance manuscript, parser blocks and local cross-reference targets, dependency relations, exact source digests and structured report metadata, graph/object JSON/positional JSON/generic GCF comparisons. Synthetic deterministic prerequisite DAGs at 32, 256 and 1024 nodes with fanouts 1 and 8 stress topology only. Positional JSON uses zero-based endpoint references and checks exact reconstruction. Token counts use tiktoken 0.12.0 cl100k_base and o200k_base with format instructions and common prompt, not API framing, real model billing or model evaluation. Global dependencies remain explicit source metadata; local cross-reference edges collapse duplicate conversion callbacks and are not occurrence counts. Cross-document references, snapshot binding and production graph queries remain out of scope. Extended CI pending; no adoption decision.

## Extended benchmark evidence (09dae26)

[CI run 47184398937](https://github.com/blackwell-systems/bibliomatics/actions/runs/47184398937) passed real parser fixtures, dependency-impact parity, codec round trips and token counts. Public acceptance: 22 nodes and 37 edges. Counts include common prompt and format instructions; exclude API chat framing. No model calls.

| Case | cl100k JSON rows | cl100k GCF graph | o200k JSON rows | o200k GCF graph |
| --- | ---: | ---: | ---: | ---: |
| Public topology | 666 | 649 | 667 | 649 |
| Public full metadata | 2249 | 2308 | 2295 | 2353 |
| 32 sparse | 870 | 791 | 901 | 791 |
| 32 dense | 2571 | 2303 | 2791 | 2303 |
| 256 sparse | 6694 | 5943 | 6949 | 5943 |
| 256 dense | 22507 | 20001 | 24519 | 20001 |
| 1024 sparse | 26709 | 23681 | 27732 | 23681 |
| 1024 dense | 91207 | 81046 | 99363 | 81046 |

Public object JSON 1336/1339 topology tokens; full object JSON 2919/2967; GCF generic full 2565/2585 (cl100k/o200k). Relative to positional JSON, GCF graph saves 2.6–2.7% on public topology and costs 2.5–2.6% more with full metadata; synthetic o200k savings 12.2–18.4%. The measured workloads do **not** meet the proposed 20% median savings gate versus compact positional JSON. Do not adopt GCF as the default from these results. A larger, representative and bounded query corpus and overlapping-session experiments remain separate.

## KG4 evaluation harness (offline)

The next candidate creates 26 tasks: 16 curated topology questions (direct/transitive prerequisites, reverse impact, empty answers, irrelevant predicate), four actual concept validator questions, and six synthetic explicit stale/unavailable/truncated evidence-boundary questions. Curated graph templates share a structure under different labels: they are not independent publication domains. The two manuscript fixtures have already been used for codec development; treat those tasks as regression, not genuinely unseen evidence. The study runner separates opaque randomized request IDs and prompt files from the oracle, requires strict status/items JSON, reports exact-match accuracy, incomplete runs and paired deltas with task-clustered bootstrap intervals. Answer key for curated topology is literal; actual report findings/definition events supply the validator oracle. No model calls, costs, outcomes or statistically powered noninferiority claim. The request bundle is suitable for an authorized independent evaluation, not automatic proof of adoption. Report models, versions, sampling settings, repeats, real usage and latency separately. Expand distinct held-out publication domains and prompt injection cases before a final positive adoption decision.

## Session and delta experiment

The KG4 harness passed [47185018262](https://github.com/blackwell-systems/bibliomatics/actions/runs/47185018262), generating 88 blinded requests across 26 tasks and passing scorer tests; no models called. The next candidate compares six arms over ten-turn windows at 32 and 128 nodes, fanout 1 and 8, shifts of 0, 1/8, 1/2 and a full window, with forced cache reset on turn 6. Fixed-window workloads alternate a relationship edit. All graph payloads are topology-only, unranked and all-target, not full publication snapshots. New-input token totals include format instructions once and explicit scope/turn/reset frames; they do not measure context replay, prompt cache pricing, model accuracy or API framing. Use independently reconstructed positional JSON full, JSON dictionary and named-endpoint positional JSON deltas as controls, plus GCF full, session and delta. All delta receivers check base/new pack roots and exact topology; a forced reset starts a full snapshot. The pinned GCF Decode does not resolve bare session refs, so the study has a restricted independent receiver that expands cached declarations and checks the result using official Decode. No production protocol or multi-agent session cache is approved. Numeric-index JSON deltas, query-specific ranking/changed node metadata, full evidence sidecars and session provenance binding are further work; these results cannot establish broad incremental wire superiority. CI pending.

## Verified session results and stronger controls

[Session CI 47185955464](https://github.com/blackwell-systems/bibliomatics/actions/runs/47185955464) passed reconstruction, wrong-base and missing-cache tests. Ten turns, 128-node dense topology, o200k_base new-input tokens:

| Overlap | Full JSON rows | Full GCF | JSON dictionary | GCF session | JSON named delta | GCF delta |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100% with relationship edits | 122541 | 100400 | 106953 | 91214 | 25865 | 21482 |
| 87.5% | 122506 | 100355 | 109358 | 92321 | 74222 | 61485 |
| 50% | 122507 | 100356 | 116655 | 95778 | 220530 | 182449 |
| 0% | 122508 | 100357 | 126384 | 100387 | 402925 | 333356 |

GCF delta saves 16.9% versus named JSON delta for fixed nodes and 82.5% versus full JSON; the latter conflates incremental transport and encoding. Deltas are substantially worse than full snapshots under high churn. GCF session also loses to JSON dictionary for sparse fixed-node cases (128 nodes: 22254 versus 20773). This evidence supports bounded adaptive transfer rather than a blanket session/delta rule.

Next control adds a base-root scoped numeric-index positional JSON delta, independently reconstructed and recanonicalized each turn. Two adaptive arms select the smaller UTF-8 byte-size representation (full or delta), including explicit mode; forced resets always select full. This is a simple causal policy, not a hindsight token-minimizing oracle. The new tests validate wrong base/target and exact reconstruction. Still topology-only, synthetic, immutable node fields and no live model evaluations. CI pending. Production default remains JSON pending KG5; no GCF dependency in core.


## Final decision (KG5)

[Adaptive study acceptance](https://github.com/blackwell-systems/bibliomatics/actions/runs/47186464013) and packaging passed. For 128-node dense ten-turn workloads:

| Overlap | Adaptive indexed JSON | Adaptive GCF |
| --- | ---: | ---: |
| 100% with edits | 25733 | 21537 |
| 87.5% | 48546 | 61540 |
| 50% | 117670 | 100429 |
| 0% | 122580 | 100430 |

These are o200k_base newly transmitted input tokens including reset, mode and scope framing and format instructions. Across 16 workloads adaptive GCF wins 9 and loses 7 on both tokenizers; median savings 5.45% cl100k_base and 9.91% o200k_base, no case reaches 20%. Full public semantic record favored positional JSON (2295 versus 2353 for GCF graph plus metadata, o200k_base). Incremental delivery is useful at high overlap, but no encoding dominates. The pinned GCF ordinary decoder requires additional receiver-state handling for session references.

**Decision:** proceed with native typed JSON graph engineering; defer GCF and all production stateful transfer. [GCF issue #17](https://github.com/blackwell-systems/gcf/issues/17) tracks indexed delta research. KG4 generated 88 blinded requests/26 tasks and tested the scorer; no actual model evaluation. Latency/allocations, independent publication domains, live model accuracy and full metadata session costs are not established. We close the bounded encoding study with a negative adoption decision, not a claim that all research gates passed. Future positive adoption needs new evidence. The earlier pending/candidate sections above are historical.
