# Shared inspection services (A0)

The maintainer authorized starting A0 on the accepted technical core. This is not release authorization or approval of publication artifacts or redistribution rights. The first inspection slice passed the integrated native, Docker, publishing and packaging rehearsal on c0730b1 ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47029666530)). Section inspection passed the complete integrated rehearsal on 7cee4c7 ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47030478712)). Report queries passed integrated checks on 20ff1bb ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47030760908)); the original and recovery histories were reconciled on 585e0cb ([complete rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47031676010)). The full query set, including edition binding and editorial registry inspection, passed integrated rehearsal on 42b8bec ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47032811467)) and was merged to main. The dispatch, strict decoding and multi-entry dependency-impact contracts passed the final [A0 integrated rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47034588553) on 482be4b, merged to main. See the [acceptance audit](a0-acceptance.md).

## Implemented contracts

- `internal/service.Inspection` binds an operator-selected workspace, evidence plan and run. The plan defines the edition; queries do not accept filesystem paths or command arguments.
- `EvidenceStatus(ctx)` returns the existing typed evidence result; `QualitySummary(ctx)` returns the existing evidence-bound report. The CLI uses these same operations for evidence verification and bound quality. Neither inspection operation writes files or runs the declared command.
- Missing, failed and stale evidence remain results rather than transport failures. Cancellation returns a context error instead of a misleading current/stale result. Hashing checks cancellation between reads and directory traversal checks cancellation between entries. A canceled execution still attempts to record a failed receipt without an additional complete scan.
- Quality verifies the receipt before and after reading reports. Individual stages are withheld for non-current evidence. No result grants release approval.

## Section metadata

`ListSections(ctx, SectionRequest)` reads only the fixed sealed `document.json` artifact, without parsing or executing manuscript content. The existing document decoder enforces its 64 MiB snapshot and structural limits, and the artifact reader checks the exact bytes against the receipt's recorded digest. Inspection also verifies freshness before and after reading the snapshot.

Results follow parser node order. Node indexes identify sections within one receipt, including sections without anchors and duplicate anchor values. Source locations remain absent when unknown. Page size defaults to 50 and cannot exceed 100, preserving the original CLI contract. Each anchor, title and source path is limited to 4096 bytes; oversized metadata is rejected rather than silently truncated. The cursor encodes the receipt digest and next section node index. It is not an authorization credential. Malformed cursors and cursors from another current receipt are rejected. The original snapshot/offset continuation remains supported; a request may not mix the two forms. Pages include total section count and block/unknown source precision. Non-current evidence never yields sections; a current receipt without the document artifact yields an unavailable page.

## Recorded report queries

- `Diagnostics` reads diagnostics.json and filters exact disposition. Fingerprints and blocking accounting are checked; source excerpts are omitted. Stale baseline entries remain separately accounted for by quality.
- `Concepts` reads concepts.json and filters exact concept ID. It returns recorded vertices, including declared prerequisites, not a freshly analyzed graph.
- `APICoverage` reads coverage.json and filters exact disposition. It uses the core inventory accounting validator for the exact sealed bytes.
- All three accept a maximum of 50 rows per page; rows exceeding 16 KiB encoded are rejected. Each report read is limited to 32 MiB. Cursors bind the receipt, report and filter. Missing artifacts return unavailable and stale evidence yields no rows.

## Document and graph navigation

- `BookOverview` projects one fixed entry, parser identity, counts and enabled capabilities. The evidence identifies the configured run edition; no other edition is inferred.
- `SectionContent` requires a receipt digest and section node index. It returns bounded parser-source text fields from that section and its descendants, including nested sections. `Search` performs literal Unicode-lowercased matching across recorded titles, prose and listings, with one result per matching node. Text is untrusted, inert data, never HTML to render or instructions to execute.
- Content/search pages contain at most 50 blocks, with 2048-byte UTF-8 excerpts, explicit truncation, and a 16 KiB encoded row limit. Search and section cursors are bound to their operation, query/section and receipt.
- `ConceptEdges` lists directed prerequisite edges, optionally incident to an exact concept ID; `Dependencies` lists required and missing optional paths from the sealed dependency manifest; `EditorialFindings` lists claims/findings rule diagnostics. These are recorded projections, not inferred graph edges, live filesystem access or a complete editorial registry audit.
- `ConceptLayers` and `ConceptFindings` expose recorded layer membership and findings as bounded rows; `EditorialRegistry` reads the new sealed editorial.json projection of the exact registry entries observed during check, including explicit unavailable, disabled and unconfigured states. `ReleaseReadiness` reports non-passing recorded quality stages and always preserves manual review requirements. The CLI `inspect --operation` routes to these same services. Evidence and quality retain their existing CLI contracts. `ErrorCode` classifies cancellation, invalid requests, capability denial, unavailable data, stale identity, resource limits and infrastructure errors without requiring adapters to inspect error messages.

## Capability and resource policy

`NewInspectionWithCapabilities` accepts an operator-selected read allowlist, with zero denying all operations. Receipt-bound reads require the evidence permission; the convenience constructor enables all read capabilities for trusted CLI use. No write, execution, approval or release capabilities are available. For future adapters, `Bind` requires an explicit expected edition, workspace, plan, run and permissions; a different receipt edition fails closed. The CLI accepts an optional `--edition` for the same check.

The shared evidence-reader allowance is 1 GiB per service request, including freshness rechecks and digest-checked report reads. Nested calls retain any existing allowance rather than resetting it. Budget exhaustion is an error, never a stale or current finding. Plans are capped at 1 MiB and receipts at 32 MiB; directory snapshots remain limited to 100,000 entries each. Evidence responses retain at most 100 findings, each at most 4096 encoded bytes and at most 64 KiB of encoded findings in aggregate; omitted findings are counted explicitly. Bound quality reads the exact recorded report bytes and uses the existing report validators.

## Recorded dependency impact

`check --dependency-report PATH` records the configured-entry dependency graph actually observed by manuscript validation, including required and absent optional inputs and configured global dependency labels/prefixes. `DependencyImpact` matches a canonical relative label against that sealed graph and returns paginated affected entries. It uses the same matching algorithm as `check --changed`, without resolving or opening the requested label. A missing graph is unavailable, not an assertion of no affected entries. An empty current result means no matching edge/global rule in this recorded graph, not proof of no renderer impact. The graph supports multiple recorded entries; manuscript content inspection still binds one semantic document.

## Adapter dispatch

`Query(ctx, QueryRequest)` is the shared operation dispatcher used by CLI, MCP and Studio. A versioned envelope includes operation, status, evidence identity, findings, fixed artifact labels and the original typed projection as JSON payload. The CLI retains its payload-only output and exit semantics; `inspect --envelope` exposes the complete shared envelope. The decoder rejects unknown fields, duplicate fields, null values, noncanonical field names and trailing JSON, caps requests at 8 KiB and the envelope at 8 MiB. The artifact labels are not file-read permissions. Use `DescribeError` rather than exposing underlying local errors over a transport; data fields themselves remain untrusted and may contain manuscript-provided text or local diagnostic detail.

## Boundaries and next work

This is the accepted shared service for trusted local inspection, not a complete agent transport security boundary. Existing trusted-workspace constraints still apply, including the lack of hostile concurrent-writer isolation. Some metadata reads and report decoding are synchronous. The byte allowance covers evidence-reader I/O, not filesystem metadata, total memory, CPU or all operating-system I/O. It is not an adversarial sandbox or concurrency quota. Context cancellation is cooperative, not an operating-system deadline. The CLI still controls explicit verification execution and dashboard file writes separately.

The SDK-based MCP adapter (A1) and local workbench (G0) use this service independently; each has separate preview/acceptance gates. Multi-entry manuscript content selection remains a separate extension. Controlled execution remains A2; adapters must not expose arbitrary paths or infer readiness. See [agent roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md).

G1 candidate `section-reference` accepts the displayed receipt digest (`snapshot`) and an exact indexed anchor (`filter`), checks read-sections authority and returns a unique enclosing section or an explicit missing/ambiguous/outside-section resolution. It does not open files or infer inline-only targets. CLI, MCP and Studio use the same projection.

G1 candidate `pdf-index`, `pdf-destinations` (exact `light`/`dark` filter) and `pdf-comparison` use explicit `ReadRendered` capability, fixed report/artifact labels, original PDF report validators, receipt PDF digest matching, bounded pages and final freshness checks. These are metadata projections, not file-read endpoints. The MCP adapter explicitly allowlists each operation; the CLI and Studio use the same dispatcher.

`dependency-edges` lists recorded entry/input relations or global exact/prefix rules, with an optional exact entry or label filter. `coverage-search` requires a literal case-insensitive declaration ID/name/signature filter and adds inventory scope to each recorded coverage row. Both use the existing read capabilities and receipt-bound pagination. Neither opens files or revalidates declarations.
