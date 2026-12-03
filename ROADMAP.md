# Roadmap

The native toolkit and its first strict consumer are operational. Prioritize real publishing requirements over expanding the architecture for its own sake.

## Implemented and verified

| Capability | Evidence |
| --- | --- |
| Native Go core and unified CLI | Main-branch Go tests, race checks, vet and cross-compilation |
| Policies, diagnostics, typed configuration | Native regression tests |
| Language adapters and trusted execution | Native command tests and executed Go fixture |
| Common document model and edition-aware extraction | Real Asciidoctor integration |
| Source scanner, editorial registries and dependency tracking | Documented syntax subset and end-to-end checks |
| Indexes, quality reports, render cache and visual comparison | Native tests and strict consumer pipeline |
| Embedded Asciidoctor extensions and isolated audit | Real Docker smoke test |
| New standard-library consumer adoption | Main-branch CI, PDF rendering and numeric print-index checks |
| Binary release workflow | Implemented; not yet exercised by an approved release tag |

## Next milestones

| Priority | Work | Completion criteria |
| --- | --- | --- |
| 1 | Scanner/parser parity | Explicit behavior for edition conditionals, imagesdir, multi-tag and line-range includes; regression fixtures and no silent integrity gaps. |
| 2 | Inline document extraction | Verified inline cross-references, index terms, footnotes and inline image metadata. |
| 3 | Language-neutral inventory contract | Versioned inventory and reconciliation data; tested Go consumer integration without Go-specific policy in the generic core. |
| 4 | Legacy manuscript audits | Read-only reports against actual disposable consumer checkouts; no changes to published books. |
| 5 | First stable release | Approved license, documented contracts, exercised binary release workflow and verified consumer integration. |

Other manuscript formats and further language integrations are demand-driven. Full publishing orchestration and editorial approval remain consumer responsibilities.

See [handoff](HANDOFF.md) for the precise development checkpoint.
