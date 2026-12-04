# Native publication knowledge graph roadmap (K0–K7)

**Status: K0–K7.5 accepted and merged at implemented scope; supplemental coverage/editorial provenance and native historical projection merged at 37d0684. Named-client MCP, broader accessibility/large-publication review and historical archive transport remain open.** The [encoding feasibility study](knowledge-graph-study.md) is archived with GCF deferred. Existing publication validators, evidence and job ownership remain authoritative. A graph is a read-only derived view, not a source of truth, an execution planner or approval authority.

| Phase | Scope | Exit criteria | Status |
| --- | --- | --- | --- |
| K0 | Internal typed model and identity contract | Deterministic canonical representation, exact namespace/snapshot boundaries, relation endpoint types, strict limits, negative validation and cancellation tests | Accepted and merged |
| K1 | Deterministic projection from existing reports | Actual public parser/concept/dependency fixtures, no hidden I/O; validated report identity joins; parity with existing analyzers; explicitly unavailable/unsupported data | Accepted and merged |
| K2 | Evidence-aware relationships | Multiple evidence locators, declaration vs observation vs verification, missing/unknown states, exact digest and precision; no inferred truth | Accepted and merged |
| K3 | Bounded traversal and impact | Deterministic typed direction/filter, max nodes/edges/hops/bytes, cancellation, explicit partial/truncated and boundary semantics; compare existing impact queries and benchmark | Accepted and merged |
| K4 | Snapshot comparison | Scope-bound immutable identities, distinguish snapshot-local IDs, semantic changes and missing coverage; no cross-edition conflation or automatic action | Accepted and merged |
| K5 | Shared graph inspection service | Bound workspace/edition/receipt, checked artifact reads, capabilities, bounded paging and freshness recheck; fail closed for stale/unavailable and mixed evidence | Accepted and merged |
| K6 | MCP read-only graph tools | Typed schemas, CLI/MCP parity, named-client and hostile manuscript tests, capability and byte limits; no execution authority | Accepted read-only preview; named clients outstanding |
| K7 | Studio graph exploration | Read-only bounded navigation, accessible keyboard/labels, explicit evidence state and truncation, shared service parity | Accepted and merged |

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


## Historical implementation checkpoints

Historical implementation notes below preserve the state at their cited checkpoints; any candidate, pending or next-work wording in those notes is superseded by the current status above and the master roadmap.

## K0 candidate contract

`internal/knowledge` defines the first internal graph model: typed IDs (kind, entry namespace where required, key) within publication/edition/snapshot scope; lowercase SHA-256 snapshot and report labels; typed directed predicates; multiple structurally validated source references per node/edge; deterministic canonical JSON and digest; owned copies; explicit record/byte limits and cancellation. IDs are meaningful only within their graph scope. A block index is canonical decimal and snapshot-local. Local references cannot silently cross entry namespaces. Cycles remain representable: the existing validators determine manuscript correctness.

No artifact reading, sealed-snapshot joins, query/traversal, decoder, graph persistence, public command, MCP or Studio changes in K0. The caller is responsible for trusted scope and actual source identity; structural references are not authenticated or verified claims. K1/K2 must validate those joins and retain missing/unknown/negative evidence; K3 adds traversal and result-budget behavior. The constructor has a bounded synchronous sort/encode stage with cancellation checks around it, not preemptible sorting. No production-support claim until gates pass.


## K1 candidate

The internal projection consumes exact bytes and caller-supplied expected SHA-256 digests for a single parsed document, its standalone concept report (including document findings), and dependency graph. It re-runs the existing concept analyzer against the document and declarations and requires complete report equality, checks dependency shape and the document entry, preserves global matching rules and negative findings, and emits typed declared/observed relations with source artifact, digest and record locator. Blocks and anchors remain entry scoped. Unresolved local references are distinct; absent definition anchors and unknown prerequisites are recorded as unprojected; external or unclassified references are counted rather than fabricated. No arbitrary file reads. The dedicated workflow generates actual public reports using the existing parser and CLI, then runs the native projection and tests. It also checks K0 construction cost.

The input digest is not authenticated: caller-supplied digests and scope do not prove that reports came from the same verified receipt. The dependency report cannot be independently joined to an edition from its schema alone. K5 must obtain them from the same verified receipt, not from agent arguments. K1 currently handles single-entry standalone concept reports, not multi-entry concept events or arbitrary formats. Coverage, editorial and receipt graph links, comprehensive include provenance and evidence state, and report-size scaling are not complete. Failure at limits is explicit; no partial graph is returned. No public API or new authority.


## Verified K1 checkpoint

[Native acceptance 47191392562](https://github.com/blackwell-systems/bibliomatics/actions/runs/47191392562) passed Go race tests, deterministic and negative projection, actual parser/CLI reports and 22 nodes/37 relationships with 17,839 canonical bytes. Small K0 constructor benchmark on that runner: 7,436 ns/op, 4,620 B/op, 36 allocs/op (not end-to-end manuscript projection). K0 full packaging passed [47190325819](https://github.com/blackwell-systems/bibliomatics/actions/runs/47190325819).

## K2 candidate

Preserve explicit declared concept-definition/use events and unresolved declarations separately from successful anchor/prerequisite relations. Repeated observations of one relationship retain distinct report locators, bounded by MaxReferences; limits fail explicitly. Include directives have their own entry/snapshot-local event IDs, observed source file when known and distinct present/missing-required/missing-optional target predicates. The referenced exact report preserves selection and location. A present event is not a proof of unique occurrence or successful render. Missing include-event data remains explicitly unavailable; no assertion of absence. Existing unprojected definition/prerequisite counters retain their original meaning (not projected as resolved edges). No claim of verified source authenticity, complete graph, or valid manuscript. Coverage/editorial/receipt relations, multi-entry joins and service freshness remain outstanding. Actual parser fixture graph counts will grow; acceptance pending.


## K2 verified checkpoint

[Native acceptance 47192117147](https://github.com/blackwell-systems/bibliomatics/actions/runs/47192117147) passed real parser projection, provenance/missing-evidence tests and race detection. Public fixture: 25 nodes, 49 edges, 22,850 canonical bytes. [Packaging 47192117283](https://github.com/blackwell-systems/bibliomatics/actions/runs/47192117283) passed; optional MCP pending. K0/K1 integrated native/packaging/MCP gates passed and are merged on main at 1721b5e.

## K3 candidate

Internal deterministic breadth-first traversal requires exact graph digest, typed start identity, direction, predicate selection and explicit node/edge/hop/JSON byte limits. Returns endpoint-closed traversed edges, copied evidence and minimum discovered depth within the bounded walk, not an induced subgraph. Omitted matching edges yield sorted boundary reasons. A conservative JSON budget includes possible boundary metadata; insufficient start budget fails. Completeness is relative to the supplied graph and filter, never complete publication knowledge. Cancellation checked during index building and walking; graph-wide index construction is bounded by the graph constructor's limits. No caching or persistence. Configured-file impact follows required and missing-optional file-to-entry edges and privately copied literal global dependency/prefix rules, with tests against the existing analyzer; graph identity and relative path labels checked. This is not general render invalidation. Benchmarks cover 32/256/1024-node cyclic fixtures; no model calls or service/API changes. CI pending. K2 coverage/editorial/receipt edges and wider provenance are still separate work.


## K3 verified checkpoint

[Native acceptance 47193466727](https://github.com/blackwell-systems/bibliomatics/actions/runs/47193466727) passed traversal and impact parity, race tests and public parser projection. Synthetic cyclic bounded traversal on CI: 32 nodes 81,559 ns/op (107,177 B/op); 256 nodes 146,052 ns/op (239,562 B/op); 1024 nodes 442,928 ns/op (700,895 B/op). Each query constructs its adjacency index. Consider immutable reusable indexing after representative profiling; no large-publication latency claim.

## K4 candidate

Compare exact graph digests within one publication and edition. Compare typed labels and predicates syntactically, not durable entity identity. Exclude block/include-directive indices and all incident edges from cross-snapshot correspondence, count excluded records separately. Return before-only, after-only and exact evidence-reference changes; these are projection differences, not confirmed source deletions, renames, conceptual meaning changes or verification invalidation. Exact source digest changes can affect evidence references without changing topology. Missing graph coverage remains explicit. Reject conflicting graph content under the same snapshot identity and cross-edition/publication comparisons. Return deterministic bounded change records, total counts and truncation; enforce exact JSON byte limit. No mutation, storage, authority or public API. Future work: compare evidence state, complete coverage and global dependency patterns using receipt-bound projection metadata, not graph-only topology. CI pending.


## K4 verified checkpoint

[Native acceptance 47193872302](https://github.com/blackwell-systems/bibliomatics/actions/runs/47193872302) passed snapshot comparison, coverage/identity and bounded query tests, race detection and the real parser fixture.

## K5 internal service candidate

The shared Inspection service now has typed graph overview, canonical ID paging, bounded neighborhood and configured file impact methods. All require existing evidence, sections, concept, concept graph and dependency read capabilities together. Only fixed document.json, concepts.json and dependency-graph.json artifact labels are read via the existing verified-artifact reader, with a shared evidence budget and aggregate projection input limit. A current receipt and exact graph digest bind continuation requests; verify again before returning data. A local binding hash of workspace and plan labels prevents accidental scope mixing without exposing absolute paths; it is not a globally portable ID or authentication. Exact concept replay may match standalone release or non-release mode, not approval. Results remain read-only projections, not verification results. Missing/stale evidence suppresses data, wrong identity rejects, malformed/oversized reports fail closed. No dispatcher, CLI, MCP or Studio exposure yet. Historical receipt comparison remains internal until an explicit two-receipt authorization and freshness contract exists. The public publishing workflow now exercises the actual sealed fixture as well as native synthetic receipt tests. CI pending. Wider coverage, editorial and receipt graph relations still outstanding.


## K5 evidence and K6 candidate

[Sealed publishing acceptance 47194823268](https://github.com/blackwell-systems/bibliomatics/actions/runs/47194823268) passed actual service projection and impact (25 nodes, 49 edges; test duration 0.08s); native formatting failed at that checkpoint and was corrected. K6 adds four flat read-only dispatcher operations and CLI flags, plus four explicitly allowlisted MCP tools. Existing graph component capabilities are required together, and graph tools do not register any extra tools when specifically allowed. Graph requests use the existing strict request decoder and transport result limits. Overview obtains receipt and graph digests; paging, neighborhood and impact require both. CLI and MCP parity exercises the real quickstart receipt. The transport currently exposes one predicate and one changed label per call; native methods remain more general. No historical comparison exposure, write access or execution authority. CI and generated CLI reference refresh pending.


## K7 candidate

Studio uses the same authenticated local dispatcher without additional HTTP endpoints or permissions. Knowledge overview, canonical ID paging, bounded directed adjacency visualization, node navigation, predicate/direction selection, evidence references and file impact. UI limits are 20 nodes/40 edges/two hops/256 KiB per walk and ten IDs per page. Native labels rendered through textContent and no graph data becomes executable code or paths. Real-browser acceptance checks paging, neighborhood selection, relationship filters, narrow viewport and stale data withholding, captures a graph screenshot. No general layout engine, historical comparison, graph persistence or execution. Acceptance pending. K4 full gates passed and merged at 6ce6947; K5 integrated [47195415031](https://github.com/blackwell-systems/bibliomatics/actions/runs/47195415031) passed; K6 Linux/macOS adapter checks passed at checkpoint.


## Visual design extension

K5/K6 integrated gates passed together and merged at f36426a. K7 adjacency browser acceptance remains pending at this checkpoint. The atlas is a first-class Studio visual workstream, not a different source of semantic authority.

| Phase | Scope | Status |
| --- | --- | --- |
| K7.1 | Bounded native SVG concept atlas, deterministic layers, ink/paper and presentation mode (candidate) | Accepted and merged at 86127b7 |
| K7.2 | Search, pan/zoom, selected-concept neighborhood and prerequisite/impact highlighting | Accepted and merged at 86127b7 |
| K7.3 | Constellation focus and cycle/validation overlays | Accepted and merged at 86127b7 |
| K7.4 | Manuscript-order map with explicit definition provenance and authoring diagnostics | Accepted and merged at 86127b7 |
| K7.5 | Theme/format controls and safe standalone SVG/PNG export preserving truncation/coverage | Accepted and merged at 86127b7 |

The initial atlas is a bounded induced selection of concept labels and prerequisite edges, with explicit total/returned counts and missing coverage. Unordered residual nodes may be cyclic or downstream of a cycle. Layers are computed only from displayed relations; they are not chapter order or a verified learning sequence. Native and browser acceptance pending.


K7.1 native acceptance [47198097499](https://github.com/blackwell-systems/bibliomatics/actions/runs/47198097499) passed; publishing reached the atlas but failed on the Puppeteer node-count assertion (undefined result). K7.2 candidate corrects that test and adds in-atlas selection, label search, bounded displayed-graph reachability highlighting, discrete zoom/scroll/centering, and explicit drill-down. Browser and integrated acceptance pending. No global concept query, drag-panning, or radial layout yet.


K7.3 candidate: selected-concept radial focus, separate prerequisite/dependent arcs and mutual-reachability cycle group; fixed visual limits and explicit partial coverage. Added a sealed synthetic 12-concept branching DAG and real CLI analyzer report for richer presentation screenshots. No additional dependency, global query or inferred edge. Latest K7.1/K7.2 acceptance still running at checkpoint; do not mark complete until integrated browser/native/MCP gates pass. Pedagogical map, standalone export and broader validation overlays remain outstanding.

K7.2 native acceptance [47198778763](https://github.com/blackwell-systems/bibliomatics/actions/runs/47198778763) passed. Integrated publishing reached the corrected Atlas node count and theme/presentation checks, then Puppeteer rejected its own HTMLElement-only focus helper for SVG nodes. Browser test now uses DOM focus and explicitly checks activeElement before sending Enter, for both atlas and constellation. This is not yet a passing keyboard acceptance result.

K7.1–K7.3 native and actual browser acceptance passed on ae37367 ([47199355540](https://github.com/blackwell-systems/bibliomatics/actions/runs/47199355540)); packaging pending at checkpoint. K7.4 candidate adds definition-marker order to the bounded atlas with explicit missing/ambiguous/mismatched marker states and earlier/not-earlier/unknown relationship classifications. Studio teaching-order map highlights order conflicts, counts unknowns and keeps unpositioned concepts separate. No inferred chapter groups or complete validation claim. Standalone SVG/PNG export and additional adversarial browser fixtures remain next.

K7.4 native and packaging gates passed on 1981185 ([47200301195](https://github.com/blackwell-systems/bibliomatics/actions/runs/47200301195)); compact routing correction 96bd00c uses fixed pitch, direct adjacent edges and browser length/text intersection assertions. K7.5 candidate adds passive standalone SVG and bounded PNG downloads with exact receipt/graph recheck, visible evidence notice and metadata, plus real download and stale-refusal tests. No embedded fonts, arbitrary export path, server write or full crossing solver. Integrated acceptance pending.

## Visual acceptance and consolidation checkpoint

[4fd9024 publishing acceptance](https://github.com/blackwell-systems/bibliomatics/actions/runs/47201970577) passed real browser downloads, stale export refusal, compact routes and rich fixture screenshots. Native graph acceptance [47201970443](https://github.com/blackwell-systems/bibliomatics/actions/runs/47201970443) passed. Artifact 15772069790 was retrieved and visually inspected: the layered graph is readable, the two-node diagrams waste vertical space, selected-path dimming makes context labels too faint, and a twelve-node teaching-order diagram is wide. This checkpoint reduces sparse diagram height and increases context node contrast. Dense teaching-order layout and general crossing minimization remain limitations. Final packaging and cross-platform MCP gates pending at checkpoint. No release authorization. Next: supplement coverage and editorial provenance without broadening existing graph tool grants, then explicitly bound historical comparison and A2 execution authority.

## Supplemental provenance — coverage candidate

Native coverage overlay verifies the report's exact document fingerprint, inventory scope and accounting before connecting typed declaration IDs to recorded or unresolved anchors. Status is the recorded disposition, not proof of coverage. The overlay carries its own graph digest and report digest; base graph identity is unchanged. The shared `knowledge-coverage` dispatcher accepts the base receipt/graph identity and bounded offset/limit, and requires ReadCoverage in addition to graph capabilities. Existing MCP tools do not gain access. Native negative and actual sealed fixture tests added. Editorial and historical comparison remain separate work. Acceptance pending.

Supplemental editorial candidate: separate typed graph with registry state nodes and snapshot-local row identities; duplicate and missing author IDs do not collapse. Report rows link to matching anchors in the selected entry or explicit not-in-selected-entry labels. Unlike inventory coverage, editorial reports have no document fingerprint; receipt binding and exact label matches are not independent proof of claim truth or section ownership. No raw claim text, evidence paths, or review authority are exposed. Shared dispatcher requires ReadEditorial plus base graph capabilities. Native and sealed fixture tests added; acceptance pending.

## Historical comparison candidate

Native ProjectHistorical takes operator-pinned exact receipt and plan digests plus the three fixed graph reports. It checks recorded successful exit, edition and report identity, replays the normal projection, then CompareHistorical compares two base graphs with an explicit historical_reports_only result. It neither checks all archived inputs/artifacts nor establishes current evidence or authenticity. Scope is trusted caller configuration; no arbitrary path reader or MCP/Studio exposure. Negative tests cover mixed report, plan, receipt, edition and publication. The next transport step requires an operator-pinned archive catalog, independent authorization and safe immutable reads. Editorial row indices are excluded from native comparison as snapshot-local identities. Acceptance pending.

## Accepted visualization checkpoint

Main advanced to 86127b7 after both [packaging 47202770689](https://github.com/blackwell-systems/bibliomatics/actions/runs/47202770689) and [MCP 47202770239](https://github.com/blackwell-systems/bibliomatics/actions/runs/47202770239) passed. The preceding export revision passed native, publishing, packaging and MCP gates. Supplemental coverage native/publishing/packaging passed at eb08409; actual sealed report returned 8 declarations. Editorial native and publishing passed at 437319a (public report had zero rows; duplicate/missing ID cases tested separately). Historical native and publishing passed at 5573f48, with packaging/adapter gates still outstanding. All candidates after 86127b7 remain unmerged at this checkpoint. No historical transport or additional MCP grants. Next: independently authorized archive catalog and shared job service acceptance.
