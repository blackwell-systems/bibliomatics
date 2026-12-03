# Parser-backed validation

The toolkit has two explicit verification paths during its transition to parser authority. The source-only path is still the default. The parser-backed path is selected by `--parser-image`; it never falls back to source scanning on a parser failure.

Use a trusted, locally available Docker image containing Ruby and Asciidoctor (2.0.23 is tested in CI). The parser runs through the same read-only, network-disabled boundary as `booktool parse` and `booktool audit`. It does not pull images.

## Verify an edition

```bash
booktool check --root . --parser-image YOUR_LOCAL_PARSER_IMAGE \
  --attribute print-edition --run-examples \
  --report build/diagnostics.json
```

Config attributes are supplied as Asciidoctor attributes; repeated CLI attributes take precedence. Unlike the source-only scanner, the parser evaluates conditional editions and includes, and exposes the effective listing content after tag and line-range selection.

## Discover dependencies

```bash
booktool dependencies --root . --entry book/book.adoc \
  --parser-image YOUR_LOCAL_PARSER_IMAGE --attribute print-edition

booktool check --root . --parser-image YOUR_LOCAL_PARSER_IMAGE \
  --attribute print-edition --changed book/artwork/diagram.svg
```

The dependency set contains the manuscript entry, parser-consumed local includes and resolved local block/inline image paths. It does not include an inactive conditional include. Included code with a configured source suffix is subject to example-manifest coverage checks.

Image paths are interpreted relative to the outer entry's directory plus the effective imagesdir. This matches the intended document-relative HTML asset layout. A consumer that relocates HTML, uses a different asset base, or embeds assets must account for that separately. Nonlocal or ambiguous image paths are blocking in this mode. Missing local images, paths escaping the checkout, and symbolic links are rejected by the Go workspace checks.

The set is not a complete render-cache manifest. Missing optional includes, external resources, font files, stylesheets, toolchain identity, example transitive dependencies and generated renderer inputs need explicit treatment. Do not infer cache validity from this command alone.

## Editorial declarations

The parser-backed path uses explicit AsciiDoc block attributes rather than interpreting comments that Asciidoctor has discarded.

```asciidoc
[#reader]
[booktool-defines=reader]
== Reader

A reader supplies bytes.

[booktool-requires=reader]
This example uses a reader.
```

Multiple concept IDs can be specified as a quoted comma-separated value, e.g. `[booktool-requires="reader,writer"]`. The definitions and prerequisites still reference the normal concept registry. Existing concept ordering and release checks apply.

Old `// defines:` and `// requires:` comment markers are blocking in the parser-backed path, rather than silently ignored. The migration guard is deliberately conservative: it searches active included AsciiDoc files for matching raw lines, even if those particular lines are in a code block or an inactive part of that file. It is not a second structural parser.

## Authority and limits

| Check | Parser-backed authority |
| --- | --- |
| Active include processing and listing content | Asciidoctor |
| Block IDs, catalog anchors and recorded local references | Asciidoctor snapshot, validated in Go |
| Image dependencies | Parser metadata and Go root-confined filesystem checks |
| Listing dimensions | Effective listing text and Go policy |
| Concept declarations | Parsed block metadata and existing Go registry checks |
| Claim and review registries | Go |
| Example execution and manifest coverage | Go |
| Prose conventions | Extracted simple-block source and Go heuristics |

Parser diagnostics are hard integrity findings. The explicit image alt-text presence rule is governed by policy, but parser-generated fallback alt text is not distinguished from author-written text. Prose extraction does not yet cover every list, table, nested block or title. Inline conversion events are not exact occurrence counts, interdocument references are not fully validated, and parser source locations are not exact byte ranges. The parser-backed path must not be presented as complete parity or a publication certificate.

The source-only implementation will be retired only after these gaps are addressed with independent, synthetic regression fixtures. The goal is one parser-authoritative verification path, not two permanent manuscript parsers.
