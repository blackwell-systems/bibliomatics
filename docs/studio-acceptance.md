# G0 acceptance record

Status: initial Studio development preview verified and merged; final G0 acceptance remains open.

## Verified checkpoints

| Checkpoint | Evidence |
| --- | --- |
| Initial embedded Go HTTP workbench | e518a14: [core rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47039705758), [MCP regression](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47039705821) |
| HTTP authorization, direct-service parity, stale withholding, real public-book Chrome navigation | cad9aec: [integrated core rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47040074939), [MCP regression](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47040074810) |

The public-book browser exercise visits overview, two recorded sections, concept relationships, coverage, diagnostics and readiness, then changes a source and verifies stale withholding. It captures overview/readiness screenshots as workflow artifacts. It is not an exhaustive accessibility or visual certification. Only Chrome on the Linux runner has been tested end-to-end for Studio.

## Remaining verification

The navigation and boundary candidate adds nearest-section ancestry and depth, back and previous/next navigation, page size and status filters, keyboard skip/focus behavior, narrow viewport checks, literal malicious markup, incomplete/malformed snapshots, strict JSON decoding and a 20,000-node sealed-snapshot benchmark. Its initial workflow-generation and Go 1.23 benchmark compatibility errors were corrected. Verify the latest integrated core and MCP runs before promoting these changes.

The benchmark measures shared-service navigation and rare literal search including freshness scans, snapshot decoding and envelope encoding. Report actual elapsed time and allocated bytes/op from CI; allocation volume is not peak heap/RSS. Do not infer browser heap or large-book usability from that number alone.

## Scope

- Fixed workspace and run; no workspace file server, editing, implicit verification, renderer or execution authority.
- Session launch credential, same-origin loopback authorization, bounded shared requests and inert text.
- No continuous freshness monitor; each action rechecks recorded evidence.
- Optional MCP named-client tests remain independent. Neither interface is publicly released.
- G1 requires receipt-bound preview/navigation contracts for index and PDF data. G2 requires A2's separate authorized-operation and isolation contract.

Final acceptance requires verified candidate integration, review of screenshot and keyboard behavior, and measured large-publication service/browser performance with the remaining limitations stated.
