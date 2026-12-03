# Shared inspection services (A0)

The maintainer authorized starting A0 on the accepted technical core. This is not release authorization or approval of publication artifacts or redistribution rights. The first inspection slice passed the integrated native, Docker, publishing and packaging rehearsal on c0730b1 ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47029666530)). Section inspection passed the complete integrated rehearsal on 7cee4c7 ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47030478712)). Report queries passed native, Docker and publishing checks on 20ff1bb ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47030760908)); subsequent hardening is a candidate pending its own CI.

## Implemented contracts

- `internal/service.Inspection` binds an operator-selected workspace, evidence plan and run. The plan defines the edition; queries do not accept filesystem paths or command arguments.
- `EvidenceStatus(ctx)` returns the existing typed evidence result; `QualitySummary(ctx)` returns the existing evidence-bound report. The CLI uses these same operations for evidence verification and bound quality. Neither inspection operation writes files or runs the declared command.
- Missing, failed and stale evidence remain results rather than transport failures. Cancellation returns a context error instead of a misleading current/stale result. Hashing checks cancellation between reads and directory traversal checks cancellation between entries. A canceled execution still attempts to record a failed receipt without an additional complete scan.
- Quality verifies the receipt before and after reading reports. Individual stages are withheld for non-current evidence. No result grants release approval.

## Section metadata

`ListSections(ctx, SectionRequest)` reads only the fixed sealed `document.json` artifact, without parsing or executing manuscript content. The existing document decoder enforces its 64 MiB snapshot and structural limits, and the artifact reader checks the exact bytes against the receipt's recorded digest. Inspection also verifies freshness before and after reading the snapshot.

Results follow parser node order. Node indexes identify sections within one receipt, including sections without anchors and duplicate anchor values. Source locations remain absent when unknown. Page size defaults to 50 and cannot exceed 50. Each anchor, title and source path is limited to 4096 bytes; oversized metadata is rejected rather than silently truncated. The cursor encodes the receipt digest and next section node index. It is not an authorization credential. Malformed cursors and cursors from another current receipt are rejected. Non-current evidence never yields sections; a current receipt without the document artifact yields an unavailable page.

## Recorded report queries

- `Diagnostics` reads diagnostics.json and filters exact disposition. Fingerprints and blocking accounting are checked; source excerpts are omitted. Stale baseline entries remain separately accounted for by quality.
- `Concepts` reads concepts.json and filters exact concept ID. It returns recorded vertices, including declared prerequisites, not a freshly analyzed graph.
- `APICoverage` reads coverage.json and filters exact disposition. It uses the core inventory accounting validator for the exact sealed bytes.
- All three accept a maximum of 50 rows per page; rows exceeding 16 KiB encoded are rejected. Each report read is limited to 32 MiB. Cursors bind the receipt, report and filter. Missing artifacts return unavailable and stale evidence yields no rows.

## Capability and resource policy

`NewInspectionWithCapabilities` accepts an operator-selected read allowlist, with zero denying all operations. Receipt-bound reads require the evidence permission; the convenience constructor enables all six read capabilities for trusted CLI use. No write, execution, approval or release capabilities are available.

The shared evidence-reader allowance is 1 GiB per service request, including freshness rechecks and digest-checked report reads. Nested calls retain any existing allowance rather than resetting it. Budget exhaustion is an error, never a stale or current finding. Plans are capped at 1 MiB and receipts at 32 MiB; directory snapshots remain limited to 100,000 entries each. Evidence responses retain at most 100 findings, each at most 4096 encoded bytes and at most 64 KiB of encoded findings in aggregate; omitted findings are counted explicitly. Bound quality reads the exact recorded report bytes and uses the existing report validators.

## Boundaries and next work

This slice is not yet an agent-safe resource interface. Existing trusted-workspace constraints still apply, including the lack of hostile concurrent-writer isolation. Some metadata reads and report decoding are synchronous. The byte allowance covers evidence-reader I/O, not filesystem metadata, total memory, CPU or all operating-system I/O. It is not an adversarial sandbox or concurrency quota. Context cancellation is cooperative, not an operating-system deadline. The CLI still controls explicit verification execution and dashboard file writes separately.

Next: explicit snapshot and edition selection policy, richer typed result/error contracts, overview, bounded section content and search, graph/dependency/editorial queries, real acceptance-fixture parity and negative security tests. Confirm all new commits on the same integrated CI checkpoint. MCP and Studio remain planned until A0 is verified. See [agent roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md).
