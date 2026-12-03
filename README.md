# Technical Book Toolkit

A standard-library-first Go executable for technical publications maintained as code: manuscript validation, executable examples, structured diagnostics, dependency-aware rendering, indexing and review evidence.

## Build and use

    go build -o build/booktool ./cmd/booktool
    build/booktool --help

Install from an approved pinned commit or released binary. No Python interpreter, package manager, forwarding scripts or toolkit-specific source checkout is required at runtime. Asciidoctor extensions and CSS are embedded in the executable. Rendering and example execution require the explicitly selected external tools; the toolkit is not a sandbox.

Commands:

- check: manuscript, registries, examples and policy
- document: validate format-neutral parsed document JSON
- dependencies: discover declared standalone entry inputs
- index: generate curated reference indexes
- quality: consolidate explicit verification reports
- render-cache: run a cached trusted renderer command
- visual: compare rasterized PDF pages
- audit: isolated Asciidoctor inspection of a disposable checkout
- assets: extract bundled Asciidoctor resources

The toolkit is pre-release. Scanner/parser parity, full inline extraction, a language-neutral inventory contract and legacy-book adoption remain separate milestones. A passing check is not factual or editorial approval.

See [architecture](docs/architecture.md), [configuration](docs/configuration.md), [policies](docs/policies.md), [language adapters](docs/adapters.md), [document model](docs/document-model.md), [indexes and quality](docs/quality.md), [print indexing](docs/print-index.md), [rendering](docs/rendering.md), [disposable audits](docs/legacy-audit.md) and [releases](docs/releases.md).
