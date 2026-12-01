# Architecture and repository layout

## System boundary

The toolkit provides deterministic verification, indexing, reporting and rendering support. Consumer books own canonical manuscripts, assets, editorial configuration, runtime locks and release workflows. A passing automated check is not proof of factual correctness or editorial approval.

```text
technical_book_toolkit/  Python implementations
  bookcheck.py           source scanner and registry checks
  policy.py              policy profiles, diagnostics and debt baselines
  adapters.py            language execution adapter contract and implementations
  document.py            versioned common document model
  doccheck.py            structural checks against parsed documents
  indexbook.py           explicit reference index generation
  quality.py             consolidated JSON and HTML reports
  rendercache.py         declared-input render caching
  visualcheck.py         raster comparison of PDF pages
*.py                     stable checkout-based compatibility entry points
asciidoc_ast.rb          Asciidoctor block-model adapter
print_index.rb           Asciidoctor print-index converter
print_index.css          consumer-included paged-media CSS
tests/                   unit and integration tests; synthetic fixtures
docs/                    architecture, contracts and operational guides
.github/workflows/       CI and gated release
VERSION / CHANGELOG.md   release metadata
ROADMAP.md / HANDOFF.md  capabilities, limitations and next actions
```

The root Python files are deliberately retained as compatibility shims, not a second implementation. New Python logic belongs in the package, with relative imports for internal modules. Both root script invocation and python -m technical_book_toolkit.MODULE are supported. Existing Ruby and CSS paths remain stable because consumers reference them directly. Installation packaging and third-party plugin loading are not yet supported.

## Data flow

1. Book configuration selects versioned policy, language adapters, entry points and registries.
2. Source scanning checks the supported syntax subset and gathers declared dependencies and example sources.
3. The manuscript adapter exports the parser's block model and diagnostics; structural checks validate that model and registry anchors.
4. Example execution invokes trusted consumer-declared commands and compares registered outputs.
5. Index generation consumes explicit editorial metadata and document anchors. The separate print index generates inline anchors and delegates physical page numbers to the paged-media renderer.
6. Consumer rendering uses pinned tools and declared inputs; the cache accelerates previews and raster comparison compares candidate PDFs to explicitly approved baselines.
7. The dashboard aggregates evidence; missing checks are not-run, and it cannot grant release approval.

## Compatibility and version boundaries

The release version, policy version, document schema, book renderer and visual design evolve independently. Never change a book's typography or published content as a side effect of validator adoption. Preserve root entry points, report contracts and existing command semantics until a documented breaking release. Prefer additive fields and regression tests. Use compatibility-v1 and explicitly approved debt for legacy adoption; integrity failures cannot be waived.

## Trust boundary

Execute commands only from trusted checkouts, with no unnecessary credentials. Use read-only, network-isolated containers for manuscript parsing where practical. Keep private consumer source and generated artifacts out of the public toolkit; public tests use synthetic fixtures. Neither the validator nor a green CI run establishes technical truth, complete API coverage or author-approved design.

See [configuration](configuration.md), [policies](policies.md), [adapters](adapters.md), [document model](document-model.md), [rendering](rendering.md), [quality](quality.md), [print index](print-index.md) and [releases](releases.md) for subsystem contracts.
