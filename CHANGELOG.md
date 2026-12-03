# Changelog

## 0.1.0 — initial release candidate

- Language-independent source checks, policy profiles and diagnostic baselines.
- Generic command, Go, Python, Node.js and Cargo/Rust example adapters.
- Shared document model and Asciidoctor block extractor.
- Explicit glossary, subject, package and API indexes, plus inline paged-media index anchors and CSS page counters.
- Quality dashboard, content-addressed render cache and PDF raster comparison.
- Unit and integration tests for core features.
- Replaced the Python prototype with a standard-library-only Go binary and embedded native Asciidoctor resources. No Python implementation or compatibility entry points remain.

The source scanner supports a documented AsciiDoc subset. Full inline parsing, native API inventory adapters, more manuscript formats, legacy migrations and consumer PDF page-reference verification are not complete. No claim of production-ready full-format support.
