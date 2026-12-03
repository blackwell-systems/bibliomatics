# Roadmap

The native toolkit and its public synthetic verification suite are operational. Prioritize real publishing requirements over expanding the architecture for its own sake.

## Implemented and verified

| Capability | Evidence |
| --- | --- |
| Native Go core and unified CLI | Main-branch Go tests, race checks, vet and cross-compilation |
| Policies, diagnostics, typed configuration | Native regression tests |
| Language adapters and trusted execution | Native command tests and executed Go fixture |
| Semantic document model and edition-aware include extraction | Real Asciidoctor fixtures; parser catalog anchors and inline conversion events |
| Native isolated parser command | Shared Docker audit boundary and semantic snapshot validation |
| Canonical parser-backed checks and dependencies | Real Docker fixtures for both editions, assets, failures and strict editorial declarations |
| Editorial registries and dependency tracking | Parser-derived structure and end-to-end checks |
| Conventional interdocument references and optional inputs | Target-anchor checks, transitive dependency closure and absent-file fingerprints |
| Nested AsciiDoc table traversal, include-directive provenance and deferred inline ownership | Real parser fixtures with source attribution |
| PDF edition consistency and byte reproducibility comparisons | Distinct real PDFs, text/dimension/destination mutations and exact digest checks |
| PDF preflight and named-destination expectations | Real two-page PDF; positive and negative Poppler tests |
| Internal PDF link resolution and numeric print-index reconciliation | Real three-page PDF with qpdf object inspection, ordered decimal labels and explicit column regions |
| Language-neutral inventory reconciliation and Go provider | Synthetic multi-language scope tests and installed standard-library export data |
| Shared concept dependency graph | Deterministic topological layers, explicit events and DOT export |
| Indexes, quality reports, render cache and visual comparison | Native tests and public quickstart |
| Embedded Asciidoctor extensions and isolated audit | Real Docker smoke test |
| Public publishing acceptance | Real Vivliostyle light/dark PDFs, index/links checks, negative regressions and independently finalized identical PDF bytes ([verified run](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47018273313)) |
| Binary release workflow | Implemented; not yet exercised by an approved release tag |

## Core completion: required before MCP implementation

The verified core is operational, not yet release-certified. Finish the following acceptance milestones in order. The agent roadmap is a design contract only until these gates are met.

| ID | Milestone | Exit criteria | Status |
| --- | --- | --- | --- |
| C0 | Release verification and packaging | Full native and Docker suites run on the release ref; the same six-target package job runs on branch pushes and in a nonpublishing rehearsal; checksums, native smoke test and build identity recorded. | Full nonpublishing release workflow on branch pushes; first integrated run pending |
| C1 | Representative public publishing pipeline | Self-contained multi-chapter publication; real inventory, executable examples, concepts, indexes, actual paged-media rendering with named destinations and numeric index verification, two themes, uncached repeat builds and negative regressions. Pin renderer/toolchain; record actual artifacts. | Automated fixture and release gate verified; maintainer review pending |
| C2 | Evidence integrity | Bind reports to source/dependency snapshots, edition, policy and toolchain identity; detect missing, stale, failed and incomplete stages; never infer approval. Test mutations and interrupted builds. | Run-level receipts and bound quality verified on main |
| C3 | Core safety and contract closure | Bound parser output and graph traversal, validate source attribution and duplicate anchors, enforce workspace paths, make unsupported required cases explicit, and audit trust/redistribution boundaries. | Safety limits and provenance verified on main; distribution review recorded |
| C4 | Core acceptance | All required checks pass on the same commit, documentation matches actual commands, package rehearsal succeeds, and real-render artifacts receive explicit maintainer review. | Final acceptance audit recorded; integrated rehearsal and maintainer sign-off pending |

### Scope discipline

Exact inline macro offsets, complete selected-line mapping, promoted API members, additional providers, custom reference mappings, full layout diagnostics and accessibility are tracked as extensions unless required by the supported acceptance fixture or necessary to prevent false verification. Do not claim support outside documented contracts. No second manuscript parser, no generalized renderer, and no model runtime.

## Agent-native milestones: after C4

| ID | Work | Exit criteria |
| --- | --- | --- |
| A0 | Shared typed application services | CLI and future MCP share cancellation-aware operations, typed findings and explicit capability policy; equivalent requests produce equivalent results. |
| A1 | Local read-only MCP | Optional Go SDK module, stdio, fixed operator workspace, bounded snapshot queries, resources and client integration tests; no subprocesses or writes. |
| A2 | Controlled verification | Operator-approved parser/example/render execution, fixed toolchain identities, isolated work, quotas, cancellation, fresh evidence and auditable results. |
| A3 | Agent skills and workflows | Versioned authoring, review and coverage workflows exercised against the public acceptance book. |
| A4 | Evidence and authoring transactions | Reviewable patches, snapshot preconditions, atomic application, human-controlled approvals and recovery. |
| A5 | Agent evaluations | Held-out tasks measuring technical correctness, regressions, permission boundaries, recovery, resource usage and CLI/MCP parity. |
| R0 | Public release | Verified packaging, redistribution review, published contracts and explicit maintainer approval; core and optional MCP may release separately. |

See [MCP and agent roadmap](docs/agent-roadmap.md) for concrete contracts and acceptance tests. MCP implementation begins only after C4. No release tag is created by ordinary development.

See [handoff](HANDOFF.md) for the precise development checkpoint.
