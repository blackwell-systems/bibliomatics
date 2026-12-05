# Document model

The format-independent JSON model separates source parsing from verification. The Asciidoctor integration uses the actual Ruby parser rather than reproducing AsciiDoc semantics in Go.

## Produce a snapshot

For trusted, prepared checkouts and an already available local Docker image containing Ruby and Asciidoctor:

```bash
bibliomatics parse --root . --entry book/book.adoc \
  --image YOUR_LOCAL_PARSER_IMAGE --attribute print-edition \
  --output build/document.json
bibliomatics document --input build/document.json --registry metadata/claims.json
```

The parse command shares the read-only, network-disabled Docker execution path with the audit command. Image pulling is prohibited. It emits the full document snapshot, which can contain private manuscript text; do not publish private snapshots. Parser findings result in a nonzero exit status even if a snapshot was written. Use `audit` for a redacted structural summary.

Alternatively, extract the bundled resources and run the Ruby parser in a controlled environment with Asciidoctor installed:

```bash
bibliomatics assets --dir generated-assets
ruby generated-assets/asciidoc_ast.rb /path/to/book book/book.adoc > document.json
```

The semantic instrumentation is tested against Asciidoctor 2.0.23. Other versions have not been established as equivalent.

## Version 1 contract

| Field | Meaning |
| --- | --- |
| schema_version | 1 |
| format | Manuscript format identifier |
| entry | Root-relative manuscript entry |
| nodes | Ordered block nodes with kind, ID, title, location, preceding parent index and attributes |
| diagnostics | Parser severity and message |
| parser | Name and version of semantic snapshot producer |
| includes | Unique root-relative paths of successfully consumed local includes, including code and text files |
| missing_optional_includes | Unique root-relative paths of active optional includes that were absent |
| anchors | Unique IDs registered in the parser reference catalog, including inline anchors |
| inline | Semantic conversion events attached to the nearest indexed block, with source_path, source_line and source_precision when available |
| include_events | Parser-resolved directive paths, originating path/line, selection attributes and presence state |
| unowned_inline | Counts of conversion callbacks that could not be assigned to an indexed owner, by kind |

Parser identity, includes, anchors and inline events form an all-or-nothing semantic extension. Missing optional include provenance is recorded by the current extractor. A block-only model can still be used for format-independent structural checks; requesting parser include provenance from a block-only model is an error.

Inline events include kind, owner (block index), optional ID and target, and attributes. The extractor records local and interdocument xrefs, anchors, links, image metadata, index terms and footnotes from actual HTML5 conversion callbacks. Events may be deduplicated and do not represent exact occurrence counts, byte offsets, or a complete inline AST. Block attribution is explicitly marked `block`; it gives the containing block location, not the macro's exact line. If the parser has no source cursor, attribution is `unknown`. Unowned conversion callbacks are counted rather than silently omitted; they are diagnostic metadata, not verified references. Include events record directive selection attributes as received by the parser, not exact selected-line mappings or a claim that a present file was consumed. Use `includes` for consumed files. The root document and nested AsciiDoc table documents have indexed ownership; deferred owner resolution retains events emitted before block indexing, including early title substitutions. Events from transient parser objects or specialized conversion contexts may still be incomplete.

Document checks validate block IDs, catalog anchors, local inline xrefs, alt-text presence, unresolved recorded footnote references, registry anchors and parser warnings. The standalone document command does not verify interdocument targets; the manuscript checker resolves them using additional parser snapshots. Asciidoctor-generated alt text may still be present even when an author supplied none.

## Edition-specific includes

Pass repeated `--attribute NAME[=VALUE]` flags to select the edition. The parser observes actual include processing, including non-AsciiDoc code and text files. Conditional branches not consumed do not enter the include list. Listing nodes retain parser-preprocessed source, including tag and line-range selection; image metadata includes target and inherited imagesdir.

```bash
bibliomatics document --input build/document.json --includes
```

This returns the entry and consumed include paths as JSON. It is **not a complete render-cache input set**: image files, optional missing includes, transitive reference targets, styles, fonts, generated assets and external inputs require separate handling. Use `bibliomatics dependencies --manifest` for the manuscript dependency closure. A changed attribute set requires a fresh snapshot.

## Authority and remaining work

Asciidoctor owns parsed block structure, effective listing text, consumed include paths and registered anchors. The `check` and `dependencies` commands use this model exclusively. Configure `parser_image` or pass `--parser-image`. No fallback is permitted. See [parser-backed validation](../parser-validation.md) for the distinct editorial declaration contract and current verification limits.

URI reads are disabled. The extractor is for trusted sources and is not a host filesystem sandbox; use the isolated Docker path for inspection. The parser instrumentation rejects successfully consumed include paths outside the selected book root, but this does not constitute a guarantee that no outside data was read before rejection.

The [nested fixture](../../tests/fixtures/asciidoc/nested/) verifies nested listings, list items and title/cell references. The public [semantic fixture](../../tests/fixtures/asciidoc/semantic/) exercises conditional editions, multi-tag includes, inline anchors, references, images, index terms and footnotes. Complete inline capture, exact source provenance, and complete asset resolution remain in development.


Optional planned destination declarations are recorded separately from observed anchors. Pending local references are exposed in document reports and projected as declared planned-anchor nodes with observed incoming reference edges. They do not satisfy any registry anchor check; release checking rejects unresolved planned references. See [configuration](../reference/configuration.md#planned-destinations).
