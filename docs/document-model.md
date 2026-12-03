# Common document model

The version 1 JSON contract has format, entry, nodes and diagnostics. Each node has kind, optional id/title/path/line/parent and attributes. Parent is a preceding node index, not a heading ID. Unknown formats are allowed; unknown schema versions are rejected. Paths and source locations are diagnostic metadata.

Asciidoctor integration:

    booktool assets --dir generated-assets
    ruby generated-assets/asciidoc_ast.rb /path/to/book book/book.adoc > document.json
    booktool document --input document.json --registry metadata/coverage.json

Requires Ruby with Asciidoctor installed, or the consumer's existing pinned Docker image. Parse trusted sources; the book should use a read-only mount and disable network access while parsing. The extractor uses real Asciidoctor includes, attributes and block parsing, records source locations, performs conversion to collect parser warnings, and exports block structure. It does not yet export an inline AST or fully enumerate references, index terms, footnotes and inline images. The older source scanner remains in use for prose rules, tagged source checks, explicit concept declarations, examples and dependency discovery.

The document checker detects duplicate block IDs, missing image alt text as reported by the parser, parser warnings and registry rows referencing nonexistent anchors. It does not prove all cross-references are valid, detect generated fallback alt text, or replace manuscript rendering. The Go document package defines a format-neutral JSON contract for future Markdown/LaTeX adapters. No other manuscript format parser is implemented yet.

### Edition-aware extraction

Pass repeated `--attribute NAME[=VALUE]` arguments after the existing ROOT and ENTRY arguments to reproduce edition-specific preprocessing. For example, `--attribute print-edition`. Existing two-argument commands remain valid. URI reads remain disabled. Listing nodes expose the parser-preprocessed text as `attributes.source`; block images expose inherited `attributes.imagesdir` when available. These optional attributes extend the existing version 1 model without changing required fields. They are not a full include provenance map or resolved image filesystem path. Use only synthetic fixtures in this repository; do not transfer private manuscript content. Store parser output from private books locally, not in public reports.
