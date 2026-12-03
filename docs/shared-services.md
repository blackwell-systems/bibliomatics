# Shared inspection services (A0)

The maintainer authorized starting A0 on the accepted technical core. This is not release authorization or approval of publication artifacts or redistribution rights. The first implementation slice is a candidate pending branch CI.

## Implemented contracts

- `internal/service.Inspection` binds an operator-selected workspace, evidence plan and run. The plan defines the edition; queries do not accept filesystem paths or command arguments.
- `EvidenceStatus(ctx)` returns the existing typed evidence result; `QualitySummary(ctx)` returns the existing evidence-bound report. The CLI uses these same operations for evidence verification and bound quality. Neither inspection operation writes files or runs the declared command.
- Missing, failed and stale evidence remain results rather than transport failures. Cancellation returns a context error instead of a misleading current/stale result. Hashing checks cancellation between reads and directory traversal checks cancellation between entries. A canceled execution still attempts to record a failed receipt without an additional complete scan.
- Quality verifies the receipt before and after reading reports. Individual stages are withheld for non-current evidence. No result grants release approval.

## Boundaries and next work

This slice is not yet an agent-safe resource interface. Existing trusted-workspace constraints still apply, including the lack of hostile concurrent-writer isolation. Some metadata reads and quality report decoding are synchronous, and evidence hashing has no aggregate byte quota. Context cancellation is cooperative, not an operating-system deadline. The CLI still controls explicit verification execution and dashboard file writes separately.

Next: receipt-bound pagination for section metadata, bounded report/finding output, read quotas, snapshot and edition selection policy, further typed error and capability contracts, and parity/security tests. MCP and Studio remain planned until A0 is verified. See [agent roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md).
