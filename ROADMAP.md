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
| Indexes, quality reports, render cache and visual comparison | Native tests and public quickstart |
| Embedded Asciidoctor extensions and isolated audit | Real Docker smoke test |
| Binary release workflow | Implemented; not yet exercised by an approved release tag |

## Next milestones

| Priority | Work | Completion criteria |
| --- | --- | --- |
| 1 | Semantic coverage | Expand nested-block provenance and reference output mappings; verify renderer asset-base contracts. |
| 2 | Complete inline and source provenance | Basic inline conversion events are implemented; establish complete coverage of nested contexts, titles, accurate source positions, duplicate IDs and title/inline capture. |
| 3 | Language-neutral inventory contract | Versioned inventory and reconciliation data; tested standalone inventory fixtures without language-specific policy in the generic core. |
| 4 | Legacy manuscript audits | Read-only assessment of representative disposable checkouts; no mutation of source. |
| 5 | First stable release | Documented contracts, redistribution-rights review, exercised binary release workflow and independently reproducible integration tests. Apache 2.0 licensing is in place. |

Other manuscript formats and further language integrations are demand-driven. Full publishing orchestration and editorial approval remain consumer responsibilities.

See [handoff](HANDOFF.md) for the precise development checkpoint.
