# Shared inspection services (A0)

The maintainer authorized starting A0 on the accepted technical core. This is not release authorization or approval of publication artifacts or redistribution rights. The first inspection slice passed the integrated native, Docker, publishing and packaging rehearsal on c0730b1 ([CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47029666530)). Section inspection is the next candidate checkpoint.

## Implemented contracts

- `internal/service.Inspection` binds an operator-selected workspace, evidence plan and run. The plan defines the edition; queries do not accept filesystem paths or command arguments.
- `EvidenceStatus(ctx)` returns the existing typed evidence result; `QualitySummary(ctx)` returns the existing evidence-bound report. The CLI uses these same operations for evidence verification and bound quality. Neither inspection operation writes files or runs the declared command.
- Missing, failed and stale evidence remain results rather than transport failures. Cancellation returns a context error instead of a misleading current/stale result. Hashing checks cancellation between reads and directory traversal checks cancellation between entries. A canceled execution still attempts to record a failed receipt without an additional complete scan.
- Quality verifies the receipt before and after reading reports. Individual stages are withheld for non-current evidence. No result grants release approval.

## Section metadata

`ListSections(ctx, SectionRequest)` reads only the fixed sealed `document.json` artifact, without parsing or executing manuscript content. The existing document decoder enforces its 64 MiB snapshot and structural limits, and the artifact reader checks the exact bytes against the receipt's recorded digest. Inspection also verifies freshness before and after reading the snapshot.

Results follow parser node order. Node indexes identify sections within one receipt, including sections without anchors and duplicate anchor values. Source locations remain absent when unknown. Page size defaults to 50 and cannot exceed 50. Each anchor, title and source path is limited to 4096 bytes; oversized metadata is rejected rather than silently truncated. The cursor encodes the receipt digest and next section node index. It is not an authorization credential. Malformed cursors and cursors from another current receipt are rejected. Non-current evidence never yields sections; a current receipt without the document artifact yields an unavailable page.

## Boundaries and next work

This slice is not yet an agent-safe resource interface. Existing trusted-workspace constraints still apply, including the lack of hostile concurrent-writer isolation. Some metadata reads and quality report decoding are synchronous, and evidence hashing has no aggregate byte quota. Context cancellation is cooperative, not an operating-system deadline. The CLI still controls explicit verification execution and dashboard file writes separately.

Next: bounded report/finding output, read quotas, snapshot and edition selection policy, further typed error and capability contracts, and parity/security tests. MCP and Studio remain planned until A0 is verified. See [agent roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md).
