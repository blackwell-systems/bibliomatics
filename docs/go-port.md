# Native Go port

Decision: replace Python with a single standard-library-first Go executable before the first release. Ruby remains only for the Asciidoctor-native parser and print-index integration. Do not preserve Python command interfaces or introduce production dual execution.

The branch is transitional. The Python implementation and tests remain temporarily as the behavioral oracle, not a supported second implementation. Delete them and the old CI once the native commands and consumer gates pass. Existing agents books stay pinned and unchanged.

## Port order

1. Typed document model, document validation, embedded resources, native CLI and real-parser CI.
2. Policy, diagnostics, baseline integrity and configuration schema.
3. Language adapters, process execution, manuscript scanner, registry and example checks.
4. Indexes, API inventory contract, quality reports.
5. Render cache, visual comparison, isolated legacy audit, preview orchestration.
6. Native binary release artifacts, full consumer pilot and exact print-index checks; remove Python only after verification.

Each port must include positive and negative regression cases, preserving integrity gates rather than reproducing incidental CLI syntax. No Python fallbacks in the native binary. Ruby/Asciidoctor and renderer dependencies remain explicit external runtime requirements. Cross-compilation proves buildability, not runtime support.

Current initial commands:

    go build -o booktool ./cmd/booktool
    ./booktool assets --dir ./generated-assets
    ./booktool document --input document.json --registry metadata/coverage.json --report build/document-check.json

The release remains blocked by incomplete feature parity, consumer verification, visual approval and licensing. Do not tag this branch.
