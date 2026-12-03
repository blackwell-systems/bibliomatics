# G0 acceptance record

Status: G0 integration, keyboard and security smoke, and large-snapshot service benchmark verified and merged; broader browser/performance and accessibility review remain preview gates.

## Verified checkpoints

| Checkpoint | Evidence |
| --- | --- |
| Initial embedded Go HTTP workbench | e518a14: [core rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47039705758), [MCP regression](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47039705821) |
| HTTP authorization, direct-service parity, stale withholding, real public-book Chrome navigation | cad9aec: [integrated core rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47040074939), [MCP regression](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47040074810) |

The public-book browser exercise visits overview, two recorded sections, concept relationships, coverage, diagnostics and readiness, then changes a source and verifies stale withholding. It captures overview/readiness screenshots as workflow artifacts. It is not an exhaustive accessibility or visual certification. Only Chrome on the Linux runner has been tested end-to-end for Studio.

| Expanded navigation, keyboard, responsive smoke, hostile markup and malformed/incomplete snapshots | 1c064cc: [integrated rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47041312863); shared decoder regression [MCP](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47041045822) |

## Measured baseline

The navigation and boundary candidate adds nearest-section ancestry and depth, back and previous/next navigation, page size and status filters, keyboard skip/focus behavior, narrow viewport checks, literal malicious markup, incomplete/malformed snapshots, strict JSON decoding and a 20,000-node sealed-snapshot benchmark. Its initial workflow-generation and Go 1.23 benchmark compatibility errors were corrected. The integrated rehearsal succeeded on 1c064cc and was merged.

The benchmark measures shared-service navigation and rare literal search including freshness scans, snapshot decoding and envelope encoding. The Linux CI benchmark (3 iterations, 20,000 nodes, 3,223,540-byte snapshot) measured 35.19 ms and 23,807,480 allocated bytes/op for section navigation, and 38.67 ms and 24,776,850 allocated bytes/op for rare literal search. Allocation volume is not peak heap/RSS. Do not infer browser heap or large-book usability from that number alone.

## Scope

- Fixed workspace and run; no workspace file server, editing, implicit verification, renderer or execution authority.
- Session launch credential, same-origin loopback authorization, bounded shared requests and inert text.
- No continuous freshness monitor; each action rechecks recorded evidence.
- Optional MCP named-client tests remain independent. Neither interface is publicly released.
- G1 requires receipt-bound preview/navigation contracts for index and PDF data. G2 requires A2's separate authorized-operation and isolation contract.

G1 read-only drill-down can proceed against this verified preview. Before public support claims, review screenshots and accessibility across target browsers and measure actual large-publication browser heap and latency.

## G1 verified preview

At 5403a38 the integrated [core rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47079854029) and [MCP rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47079853854) passed. The public browser exercises dependency impact, declaration-to-section navigation, printed-index-to-raster navigation, light/dark page images and stale PDF withholding. Native tests cover image limits and malformed PNGs, wrong receipts, missing reports and denied permissions. The preview relies on trusted generation of sealed rasters; it is not proof of visual or accessibility equivalence. Wider browser accessibility and performance review, named MCP client tests and redistribution review remain outstanding. No public release.
