# Architecture and repository layout

The toolkit is a single standard-library-first Go executable, not a publishing engine. Consumer books own canonical manuscripts, toolchain and renderer configuration, generated assets, editorial decisions and release workflows.

    cmd/booktool/       unified CLI
    internal/
      config/          typed configuration
      policy/          diagnostic severities and count-aware debt
      workspace/       confined filesystem paths
      validation/      source scanning, registry and example validation
      execution/       runtime adapters and trusted subprocesses
      document/        versioned format-independent block model
      indexing/        curated glossary and reference indexes
      quality/         JSON and HTML quality reports
      cache/           content-addressed render cache
      visual/          PDF raster verification
      asciidoc/        embedded native Asciidoctor extensions and isolated audit
    tests/fixtures/     synthetic parser inputs
    docs/               contracts and operational guidance

The core communicates with external tools via argv and JSON, not a second general-purpose implementation language. Ruby is intentionally confined to Asciidoctor's native API. Extract embedded assets with booktool assets --dir NEW_DIRECTORY. A consumer may use its pinned Ruby container, Vivliostyle and browser, Poppler, or language-specific runtimes. Those are external runtime requirements, not Go module dependencies.

Source checks and the real Asciidoctor block model are complementary today; conditional includes, full inline AST support and complete parser parity remain unfinished. Explicit editorial registries and a consumer inventory report supply evidence; the quality report cannot grant release approval.

The release version, policy profile, document schema, and consumer rendering design evolve independently. Before the first stable release, optimize interfaces directly without preserving development-era shims. Existing books stay pinned and unchanged until an explicit, verified adoption decision. Execute only trusted manifests; root-path checks and isolated audits do not constitute a sandbox for arbitrary example commands.
