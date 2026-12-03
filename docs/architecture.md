# Architecture and repository layout

The toolkit is a single standard-library-first Go executable, not a publishing engine. Consumer books own canonical manuscripts, toolchain and renderer configuration, generated assets, editorial decisions and release workflows.

    cmd/booktool/       unified CLI
    internal/
      config/          typed configuration
      policy/          diagnostic severities and count-aware debt
      workspace/       confined filesystem paths
      validation/      parser-derived policy, registry and example validation
      execution/       runtime adapters and trusted subprocesses
      document/        versioned format-independent semantic model
      concepts/        prerequisite graph and shared ordering checks
      inventory/       language-independent inventory and evidence reconciliation
      goinventory/     installed Go standard-package export-data provider
      indexing/        curated glossary and reference indexes
      evidence/        trusted run receipts and artifact freshness
      quality/         JSON and HTML quality reports
      cache/           content-addressed render cache
      pdfverify/       Poppler/qpdf PDF preflight, link/index checks and comparisons
      visual/          PDF raster verification
      asciidoc/        embedded native Asciidoctor extensions and isolated audit
    tests/fixtures/     synthetic parser inputs
    docs/               contracts and operational guidance

The core communicates with external tools via argv and JSON, not a second general-purpose implementation language. Ruby is intentionally confined to Asciidoctor's native API. Extract embedded assets with booktool assets --dir NEW_DIRECTORY. A consumer may use its pinned Ruby container, Vivliostyle and browser, Poppler, or language-specific runtimes. Those are external runtime requirements, not Go module dependencies.

The parser-backed validation path uses Asciidoctor for structure, active includes, anchors and effective listing text. It checks local images and explicit editorial metadata in Go. The source-only scanner has been removed. Manuscript verification uses the parser snapshot exclusively; raw text inspection is limited to detecting retired editorial comment markers. Full inline AST and complete asset resolution remain unfinished. See [parser-backed validation](parser-validation.md). Explicit editorial registries and versioned inventory reconciliation supply evidence; the quality report cannot grant release approval.

The release version, policy profile, document schema, and consumer rendering design evolve independently. Before the first stable release, optimize interfaces directly without preserving development-era shims. Consumers choose their own adoption schedule and immutable toolkit pins. Execute only trusted manifests; root-path checks and isolated audits do not constitute a sandbox for arbitrary example commands.

## Planned interface architecture

After core acceptance, A0 will extract shared typed application services for CLI, optional MCP and the visual workbench. The local HTTP adapter and optional desktop shell will reuse a single frontend and the same service contracts. No additional UI or protocol dependencies are required by the current core. See [agent roadmap](agent-roadmap.md) and [Studio roadmap](studio-roadmap.md). These interfaces do not exist yet.
