# Editorial engineering audit and E1/E2 contracts

Status: E0 audit for [#10](https://github.com/blackwell-systems/bibliomatics/issues/10) under the [editorial engineering roadmap](https://github.com/blackwell-systems/bibliomatics/issues/9). Audited at main 71b7d2c; file references in the audit sections are to that revision. The maintainer accepted the recommended answers to the review questions (see [Decisions](#decisions)) and authorized ED1. ED2 and later phases are not authorized by this document, and nothing here is release approval.

Naming: the repository already uses E0–E5 for [execution backends](execution-backends.md) and the top-level roadmap. To avoid confusion in documentation and commit messages, this document refers to the editorial phases as ED0–ED7 (issues #10–#17), and the issues are titled to match.

## Summary

Most of what E1 and E2 need already exists as separate, tested mechanisms: classified parser reference events, planned destinations with a release gate, a native graph with incoming traversal, receipt-bound evidence states, section membership helpers, and editorial and coverage registries with per-row status. What is missing is aggregation: nothing groups reference events per target, nothing joins registry rows, diagnostics and evidence per section, and pending references never leave the CLI report.

Both phases can therefore be pure, read-only projections over artifacts that are already sealed. ED1 needs no schema change for its core. Section ownership of planned targets is the only new data, and it is deferred to a separately reviewed step. ED2 needs no new storage and must not invent per-section evidence where attribution does not exist.

## Evidence classes

The roadmap requires these facts to stay distinct. Each maps to one existing mechanism; none implies another.

| Class | Meaning | Existing mechanism | Does not establish |
| --- | --- | --- | --- |
| Structural validity | Parser snapshot decodes; anchors, includes and local references resolve or are declared pending | `document.Decode`, `validation` integrity diagnostics, `check` | Accuracy, completeness or rendered output |
| Recorded source review | A registry row says a claim was checked against a named source or version | `EditorialEntry` claim `status: verified` with `verified_against` (`internal/validation/registries.go:51`) | Who reviewed it; the struct comment states it is not authenticated review |
| Executed tests | A declared example ran with the expected output and exit status | `execution.Example` results surfaced as `example-execution` diagnostics | Which section the example supports (no section link exists) |
| Rendered evidence | A rendered artifact passed a declared check | PDF preflight, visual baselines, edition comparison, reproducibility reports consumed by `quality` | Section-level correctness; reports are page- or destination-scoped |
| Sealed evidence identity | Inputs, artifacts and command match a receipt | `evidence.Receipt` and `Result.Status` (`current`, `stale`, `failed`, `incomplete`) | That the plan contains every relevant check |
| Independent review | A person other than the author reviewed a revision | Coverage `reviewed`/`complete` rows carry a `reviewer` and fingerprint; A4 `ReviewIdentity` for proposals only | Acceptance; no section review record exists |
| Acceptance | An authorized person accepted a revision for a purpose | A4 `DraftDecision` for proposals only, Linux only, not exposed (`internal/service/authoring_decision.go`) | Nothing section-scoped exists; ED5 (#15) owns this |

A projection may report each class side by side. It must never derive a later class from an earlier one, for example acceptance from a passing check or review from a verified claim.

## Capability and reuse matrix

| Mechanism | Location | Stable identity | Scope and freshness | Exposed through | Provides for ED1/ED2 | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| Parser snapshot | `internal/document/document.go:55`; Ruby emitter `internal/asciidoc/assets/asciidoc_ast.rb` | Anchor IDs; node indexes are local to one snapshot | `schema_version` 1 and parser identity; no revision field. Identity comes from the receipt digest or `inventory.DocumentFingerprint` | `parse`, `document`, `check`; service sections, content and search; MCP and Studio through `Query` | Inline `xref` events with owner block, source path and line, precision; parent tree; include provenance | Events are deduplicated (`inline.uniq`), so they are not occurrence counts. No per-target grouping |
| Local reference classification | `semantic.go:160-165`, `planned.go:97` | Target refid within an entry | As snapshot | `check` stderr and `--report`, `document` | Resolved, pending (planned) and unresolved (finding) split | No aggregate; interdocument and empty-refid events share one counter in the graph |
| Interdocument references | `internal/validation/references.go:103-131` | Path plus fragment | As snapshot set | `check` diagnostics | Resolution against other entries | Not classified alongside local events in any report |
| Planned destinations | `internal/document/planned.go:15`, `config.PlannedDestinations` | Entry plus target ID | Sealed as a tracked dependency; strict decoder | `check`, `document`, `parse`; draft HTML renderer environment | Declared future targets; actual anchors always win; release gate makes pending references blocking | No ownership, no unused-target list. Dropped by the service (`internal/service/reports.go:26`) and ignored by quality |
| Native graph | `internal/knowledge` | Anchor `(anchor, entry, key)` stable; block `(block, entry, index)` local | `Scope{Publication, Edition, Snapshot}`; canonical digest | Service and 4 MCP tools; `Compare` only in tests | Incoming traversal to `planned_anchor` | `Compare` excludes block identities and therefore every reference edge (`compare.go:57`, `:118`). MCP `start_kind` omits `planned_anchor` |
| Editorial registries | `internal/validation/registries.go:51` | Row ID | Report has no document fingerprint | `check --editorial-report`; service and MCP `get_editorial_registry` | Claim `pending`/`verified`; finding severity and `open`/`resolved`/`accepted`; `section` field | `section` is validated against any anchor, not only sections (`:100`); no reviewer field |
| Coverage | `internal/inventory/inventory.go:37` | Disposition ID | `DocumentFingerprint` binds rows to a snapshot | `coverage`; service and MCP coverage tools | `planned`/`drafted`/`reviewed`/`complete`/`excluded` with section, reviewer and fingerprint | None for ED2 beyond the join |
| Concept prerequisites | `internal/concepts/graph.go:15` | Concept ID | Recorded report | Service and MCP concept tools | `DefinedAt`, `Requires` | Concepts are not section-owned obligations; ED4 (#14) scope |
| Examples | `internal/execution/adapters.go:22` | Example ID | Diagnostics in the sealed run | Diagnostics | Pass/fail per example via diagnostics | No section link; no per-example result artifact |
| Evidence receipts | `internal/evidence/evidence.go:25-45` | Receipt SHA-256, plan SHA-256, edition | Whole-plan `current`/`stale`/`failed`/`incomplete`; reverified around every read | `evidence`; service and MCP status | Freshness semantics; `unavailable` for missing artifacts | No per-section or per-artifact freshness |
| Quality and readiness | `internal/quality/quality.go:61`; `internal/service/readiness.go:12` | Stage name | Bound to a current receipt | `quality`; service and MCP readiness | `not-run` vs `fail`; blockers list; no composite score; `manual_review_required` always true | Book-wide only; `pending_references` not consumed |
| Section inspection | `internal/service/sections.go:28`, `reference.go:18`, `content.go:151` | Receipt-local node index; cursor `receipt:index` | Current receipt only | CLI `inspect`, Studio `/api/query`, MCP | `ResolveSection` maps an anchor to its enclosing section (`missing`, `ambiguous`, `outside-section`, `resolved`); `sectionMembership` | No per-section aggregation |
| Decision records | `internal/service/authoring_decision.go:57` | Proposal SHA | Exact candidate evidence | Not exposed (internal, Linux only) | Pattern for revision-bound records | Proposal-scoped, not section-scoped |

Interfaces: the shared `service.Query` dispatcher already serves CLI `inspect`, Studio and MCP, so a new projection added there reaches all three with one implementation. The MCP adapter is read-only with an allowlist (`mcp/server/server.go:30-58`); Studio is loopback-only and read-only; the service has no write, execution, approval or release capabilities ([shared services](shared-services.md)).

## ED1 contract: reference obligations

### Projection

A pure function over one decoded `document.Document` with its applied destination plan, placed beside `PendingReferences` in `internal/document`. It reads no files and parses nothing. A second function compares two projections.

For each local target (key: entry plus refid), report:

- `class`: `resolved` (actual anchor), `pending` (declared in the plan, not present), or `unresolved` (neither). Actual anchors take precedence over planned declarations, as today.
- `events`: number of classified parser events naming the target. Documented as events, never as occurrences, because the emitter deduplicates identical events.
- `sources`: distinct owner blocks, each with source path, line, precision and the nearest enclosing section (node index and anchor), omitted outside every section. At most 20 per target, with `source_count` giving the full number and an explicit `truncated` flag. No source text excerpt in ED1; callers that need text use the existing bounded `SectionContent`.
- `declared`: whether the plan lists the target.
- `owner_state` and `owner`: for resolved targets defined by exactly one node or inline anchor, `located` with the enclosing section, or `outside-section`; `unlocated` for catalog-only or ambiguous anchors. Pending targets are `undeclared` (see ownership below); unresolved targets are `unknown`.

Separately, report:

- `unused_planned`: plan declarations with no events and no actual anchor. They are listed as pending targets with zero events and counted in the totals. Informational, not a finding, matching current documented behavior.
- `interdocument`: events with a non-empty `path`, counted and listed by path and fragment, excluded from local target totals. Their resolution remains owned by the existing interdocument check.
- `unclassified`: xref events with an empty refid, counted with their sources. These are currently merged with interdocument in `Projection.UnprojectedCrossReferences`; ED1 separates them in its own output without changing the graph field.
- Totals: events and distinct targets per class. The totals must reconcile with `PendingReferences()` and with graph `planned_reference`, `references_anchor` and `unresolved_reference` edge counts for the same snapshot; this reconciliation is a required test.

Ordering is deterministic: by class, then path, then target ID; sources by path, line and node index.

### Ownership (ED1b)

Section ownership of a planned target is publication-defined policy. It cannot be derived from the manuscript, because the target has no location until it is written, and its destination chapter is usually unwritten too. A consumer publication demonstrated the need: its own workflow groups forthcoming references by destination chapter.

- **Data:** destination plan `schema_version: 2` adds an optional `owners` map, `{"entry": {"target": {"id": "...", "title": "..."}}}`. Schema 1 files keep their exact meaning; schema 1 with `owners` is rejected. Each owner key must be a declared target of that entry. `id` is required, at most 256 bytes and free of control characters; `title` is optional, at most 1024 bytes. An owner is an opaque publication label, not a section anchor, and is never resolved against the manuscript.
- **Snapshot:** `Apply` records the entry's owners in the snapshot as `planned_owners` (omitted when empty), so sealed `document.json` artifacts carry them to the service. Snapshots without owners are byte-identical to before. Decoding rejects owners for undeclared targets or without parser identity.
- **Projection:** a declared target with an owner reports `declared_owner` and, when pending, `owner_state: "declared"`; pending targets without one stay `undeclared`. Resolved targets keep their located section in `owner` and may also carry `declared_owner`; mismatch detection is not attempted. When any owner is declared, the report adds `pending_by_owner`: referenced pending targets grouped by owner, with event counts and a count of unreferenced declarations, unassigned first, then by owner ID. Reports from plans without owners are byte-identical to ED1 output.
- **Selection:** `--owner ID` lists targets whose declared owner has that ID; `--unassigned` lists declared targets without an owner. Totals and the owner summary still describe the whole snapshot.
- **Comparison:** owner changes never hide a reference transition. Each change reports `before_owner` and `after_owner`; `changed` is used only when references are unchanged. A baseline from before owners were adopted shows every newly owned target as changed once.

### Baseline comparison

Compare two ED1 projections by stable target key, not graph edges. `knowledge.Compare` is unsuitable by design: it excludes block-local identities, so every reference edge is invisible to it. Changing that would alter an existing contract.

Transitions per target, keyed by scope, path and target:

- `newly_resolved`: resolved after, and pending or unresolved before (including a declared target with no prior references).
- `regressed`: resolved before, pending or unresolved after.
- `now_pending` and `now_unresolved`: changes between the two unresolved classes, typically a declaration added or dropped while references remain.
- `new`: references after, none before.
- `removed`: references before, none after. Deleting a reference is never reported as resolution.
- `changed`: no reference change, but the declaration was added or dropped.
- `unchanged`: counted in the totals, not listed.

Compatibility checks, failing with an explicit error rather than a partial comparison:

- same projection `schema_version`;
- neither report filtered;
- same entry key;
- both receipt-bound with the same edition, or both unbound;
- different identities (identical identity with different content is an error, as in `knowledge.Compare`);
- a missing baseline is an error, never an implicit empty baseline.

Identity: receipt SHA-256 and edition when read through the service; otherwise `inventory.DocumentFingerprint` plus parser identity. No Git revision is invented; the snapshot has no revision field, and adding one is out of scope.

### Interfaces and compatibility

- Service operation `references` (receipt-bound, `DocumentResult` envelope, read-sections capability, at most 50 targets per page with a receipt- and filter-bound cursor, optional exact target filter) dispatched through `Query`, so CLI `inspect --operation references` and the Studio query API share it. A Studio view is ED6 scope.
- Standalone `references` subcommand over a snapshot file, for use before sealing, with `--target`, `--class`, `--report`, `--baseline` and `--fail-on-regression`. It applies `--planned-destinations` only to a snapshot that records none.
- MCP exposure is deferred to ED6 (#16) and requires allowlist review.
- No change to `check`, release gating, parser diagnostics, `policy.Report` or graph output. Existing outputs are byte-compatible.

## ED2 contract: section readiness

Implemented as `inspect --operation section-readiness` (#12). ED6 (#16) adds Studio views and the read-only MCP tools `get_references` and `get_section_readiness` over the same operations; reference baseline comparison stays CLI-only because it takes a local path. Two decisions refined the contract during implementation: coverage, like claims and findings, attributes to the nearest enclosing section of any anchor it names (coverage validates against all anchors, not only sections), and every pending reference event is attributed from the snapshot rather than ED1's capped source list. On a real 497-section manuscript the blocker total matched an independent count of the release rules exactly.

### Section identity

Key sections by section anchor ID. Asciidoctor generates an ID for every section without an explicit one unless the `sectids` attribute is unset, so most sections have one, but generated IDs change when titles change. Sections without an ID are reported with their receipt-local node index under `identity: "local"` and are excluded from cross-revision comparison. Duplicate anchors are reported as ambiguous, not merged.

### Facts per section

Each fact keeps its own state. There is no composite score and no `ready` boolean; a section with no recorded blockers is reported as exactly that.

| Fact | Source | Attribution rule | Absent or unsupported |
| --- | --- | --- | --- |
| Drafting and coverage | Coverage dispositions with `section` | Exact section anchor | `not-configured` when no coverage intent |
| Claims | Editorial claims | `section` resolved through `ResolveSection`; rows naming a non-section anchor attribute to its enclosing section; `outside-section`, `missing` or `ambiguous` rows are listed as unattributed, never dropped | Registry state `unavailable`, `policy-off` or `not-configured` passes through unchanged |
| Findings | Editorial findings | As claims; severity and status preserved; a reopened finding is simply `open` | As claims |
| Diagnostics | `diagnostics.json` | `Anchor` resolved to enclosing section; diagnostics without an anchor are book-level | `not-run` when absent |
| Pending references | ED1 projection | Incoming pending events whose owner block lies in the section; declared owner labels apply only where the publication maps a label to a section | `undeclared` ownership is shown as such |
| Examples | Example diagnostics | No supported attribution today | Reported book-level only with `attribution: "unsupported"` |
| Rendered evidence | PDF, visual and edition reports | No supported attribution; page and destination scope only | Book-level states (`pass`, `fail`, `not-run`); never copied into sections |
| Evidence identity | Receipt | Whole plan | `current`, `stale`, `failed`, `incomplete`; non-current evidence withholds all section facts, as quality does today |
| Review and acceptance | None section-scoped | ED5 (#15) | Always `not-recorded` in ED2 |

"Explicitly inapplicable gate" is represented with the existing registry states (`policy-off`, `not-configured`) until ED3 (#13) defines configurable gates.

Blockers are listed per section with actionable IDs: claim ID, finding ID, ED1 target key, diagnostic fingerprint, coverage disposition ID.

### Interfaces and compatibility

- Service operation `section-readiness` with an optional exact section filter, totals and pagination, receipt-bound only. It consumes ED1 rather than reclassifying references.
- Existing `quality`, `ReleaseReadiness` and inspection outputs are unchanged.
- Documentation must show how an agent resumes work: read blockers for a section, open the row by ID through existing tools, fix the source, rerun the plan, compare.

## Data ownership decisions

| Data | Owner | Decision |
| --- | --- | --- |
| Which targets are planned | Publication (destination plan) | Unchanged |
| Ownership of planned targets | Publication | Optional plan schema 2 owner labels (ED1b) |
| Claims, findings, coverage, examples | Publication registries | Unchanged; no new registry fields in ED1/ED2 |
| Example to section link | Publication | Deferred until a consumer demonstrates need; would be an optional registry field |
| Classification, aggregation, comparison | Bibliomatics | New pure projections |
| Review and acceptance records | Publication workflow, ED5 | Not in ED1/ED2 |
| Source history and revisions | Git | No revision storage added |

## Limitations

- Event counts are deduplicated parser events, not macro occurrences. Two identical cross-references in one block count once.
- Source locations have block precision at best; some are `unknown`.
- Generated section IDs make cross-revision section comparison fragile when titles change.
- Rendered, example and visual evidence cannot be attributed to sections without new data. ED2 reports them book-level.
- Claim and coverage review states are recorded, not authenticated.
- Comparison without a receipt relies on a content fingerprint, which identifies bytes, not a source revision.

## Test cases required before merging ED1 and ED2

A new independently invented synthetic publication (proposed `examples/editorial-readiness`) with a destination plan, non-empty claims and findings, and coverage intent. No existing fixture has non-empty registries or a plan.

ED1:

- cross-section reference; inline reference; resolved, pending and unresolved targets;
- duplicate identical events in one block (counted once) and the same target from two blocks;
- empty refid (unclassified) and interdocument references (excluded and listed);
- unused planned declaration;
- an actual anchor that shadows a planned declaration;
- source-list truncation;
- reconciliation of totals with `PendingReferences()` and graph edge counts;
- baseline: true resolution, deleted reference (removed, not resolved), regression, dropped declaration, incompatible edition, identical identity with different content, missing baseline;
- release `check` behavior unchanged.

ED2:

- partial coverage; verified and pending claims; open, resolved and reopened findings;
- a claim naming a non-section anchor; an unattributable row;
- stale, failed and incomplete evidence (no section facts);
- a missing diagnostics artifact (`not-run`);
- an absent section filter (explicit error);
- policy-off and not-configured registries;
- examples and rendered evidence remain book-level;
- existing quality and readiness output unchanged byte for byte on the existing fixtures.

## Rejected alternatives

- Extending `knowledge.Compare` to include reference edges: changes an existing contract and still keys on local block identity.
- A source-text scanner for cross-references: duplicates the parser and loses include and conditional semantics.
- A per-section evidence store, database or revision field in the snapshot: new storage during the feature freeze, and Git already owns revisions.
- A composite readiness score or inferred approval: hides which fact is missing and conflicts with the evidence-class separation.
- Copying book-wide passing checks into each section: fabricates attribution.

## Deferred

Example-to-section links, MCP exposure (ED6), configurable gates (ED3), teaching obligations (ED4), section review and acceptance records (ED5), and Studio views. Each needs the consumer evidence and review the roadmap requires.

## Decisions

The maintainer accepted these recommendations on 2026-12-06:

1. Use ED0–ED7 in documentation and retitle issues #10–#17 to match.
2. ED1's standalone interface is a new `references` subcommand. A flag on `document` would change that command's output shape, and comparison needs its own inputs.
3. Defer ED1b ownership until a consumer needs it. Pending targets report `undeclared`, and every source names its enclosing section.
4. Keep unused planned declarations informational.

On 2026-12-06 ED1 was reconciled against a private consumer, matching its counts and baseline comparison exactly (#11). The consumer's chapter grouping demonstrated the ownership need, and the maintainer authorized ED1b with one correction: an owner is an opaque publication label rather than an existing section anchor, because destination chapters are usually unwritten.

## ED5 review records (#15)

**Existing contracts, kept.**
- Findings keep their only status store, the findings registry (`open`, `resolved`, `accepted`). Finding status `accepted` means the finding was accepted as is. It is not section acceptance.
- Claims keep `verified_against`.
- Coverage keeps `reviewer` and `reviewed_fingerprint`, which bind a declaration review to its fingerprint.
- The A4 `ReviewIdentity` and `DecisionStore` are not reused. They are Linux-only, operator-bound, proposal-scoped records of draft decisions, and are not exposed. Extending them to sections would grant decision authority through a path built for proposals.

**Added (first step).**
- An optional `reviews` registry of review records. Each record carries a revision label, role, method (`human`, `ai-assisted` or `automated`), evidence, the reviewed sections with versioned content fingerprints, digests of shown files, and the findings the review observed.
- The fingerprint (`section-content-v1`) is the binding and the revision is a label. Records reference finding IDs; they never hold finding status.
- `check` and `document --reviews` validate the registry with one shared function.
- `reviews fingerprint` emits digests. `reviews status` projects freshness per review and section, plus finding history (reopened, carried forward).

**Unchanged when no review registry is configured:**
- `editorial.json`;
- `check` diagnostics;
- section readiness (`acceptance: not-recorded`);
- `release_approved`;
- `manual_review_required`.

**Measured.** On a private consumer, the fingerprint was compared across three consecutive revisions in which a small prose edit was made each time. Each edit changed exactly one section fingerprint, the section containing it, even though later sections in the same file moved. Commits that changed only figures changed no fingerprint, which is why shown files are recorded separately and are otherwise reported `unknown`, never `fresh`. Fingerprints were identical across two reading-theme parses. They were identical between the whole book and a standalone review entry for every genuinely shared section, once images were covered by resolved path rather than by raw `imagesdir`. The only differences were title-derived IDs repeated in several chapters, which name different sections in each entry, hence the warning on title-derived IDs.

**Added (second step).**
- A sealed `reviews.json` report, the output of `reviews status`, which carries the snapshot's document fingerprint.
- Section readiness joins it when the fingerprint matches; otherwise the report is `inconsistent` and not joined. Each section gains its review state per role, and the book gains review counts and finding history. These are facts only: no blockers, and `acceptance` stays `not-recorded`.
- Studio shows them in the section readiness view, and MCP `get_section_readiness` returns them through the same operation.
- The public acceptance example records one current and one outdated review, and asserts `fresh` and `stale` end to end.

**Added (third step): section dependencies.**
- A section's freshness now also covers the files it depends on beyond its text. Images resolve through optional `derived_assets` rules to the inputs they are generated from. Code includes are placed in the section of the nearest preceding block in their file, and expanded to the registered example that owns them (`example_scope` files or directory).
- Dependencies are recorded beside the section fingerprint in a record's existing `assets` list, so `section-content-v1` digests are unchanged. A dependency that cannot be resolved or hashed is reported, and makes the section `unknown`, never fresh.
- Measured on a private consumer from a clean checkout, with no generated figures:
  - every code include was placed in a section;
  - every figure resolved through one rule;
  - every dependency hashed.
  - With a review recorded for every section:
    - a one-sentence edit staled one section;
    - editing one example test staled only the section including it;
    - editing one theme stylesheet staled exactly the sections showing figures.

**Added (fourth step): claim bindings and test links.**
- A verified claim may carry `verified_binding`: a binding version, a revision label, its section fingerprint and one digest over its dependencies. The dependencies are the section's dependencies plus the packages of linked tests.
- `claims promote --document` and `claims bind` write the binding through the byte-preserving claim editor, and `claims reopen` removes it.
- `claims status` projects freshness (pending, unbound, fresh, stale, unknown, missing) and test-link existence.
- `check` resolves `tests` links under the existing `claims` rule, so the policy signature is unchanged.
- The status store is still the claims registry. Staleness is a fact, not a gate (maintainer decision, 2026-12-09).
- Existing verified claims are adopted by one explicit `claims bind` at a named revision, which is the author's statement that the bound content is what was verified.
- Measured on a private consumer: all verified claims bound, growing the registry by about a third. With them bound:
  - one word added in a section with three verified claims made exactly those three stale;
  - one example test edit staled only the claims in the sections including it;
  - one theme stylesheet staled exactly the claims in figure sections.

**Not yet implemented.**
- Explicit section acceptance. What counts as authorized acceptance must be decided before it is built. It must never change `release_approved` or `manual_review_required`, and must never be derived from a review or a passing check.
