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
| Binary release workflow | Implemented; not yet exercised by an approved release tag |

## Next milestones

| Priority | Work | Completion criteria |
| --- | --- | --- |
| 1 | Semantic coverage | Expand exact nested-source and selected-line mappings, reference output mappings and renderer asset-base contracts. |
| 2 | Complete inline and source provenance | Block-attributed inline events and unowned callback counts are implemented; close exact macro locations, duplicate IDs and specialized contexts. |
| 3 | Inventory provider depth | Source-level deprecation metadata, promoted members, additional languages and explicit target matrices; validate inventory completeness within documented provider scope. |
| 4 | Rendered publication verification | Renderer-integrated print-index verification, broader annotation/action support, figure and listing layout diagnostics, accessibility, and independent renderer build rehearsals. |
| 5 | Comprehensive public publishing demonstration | Integrate concepts, real inventory coverage, example execution, rendering and reviewed visual comparisons in self-contained fixtures. |
| 6 | First stable release | Documented contracts, redistribution-rights review, exercised binary release workflow and independently reproducible integration tests. Apache 2.0 licensing is in place. |

Other manuscript formats and further language integrations are demand-driven. Full publishing orchestration and editorial approval remain consumer responsibilities.

See [handoff](HANDOFF.md) for the precise development checkpoint.
