# Parser-backed validation

Asciidoctor is the sole manuscript parser for `check` and `dependencies`. Set `parser_image` in the book configuration or override it with `--parser-image`. Parser absence or failure is blocking; there is no source-parser fallback.

Use a trusted, locally available Docker image containing Ruby and Asciidoctor (2.0.23 is tested in CI). The parser runs through the same read-only, network-disabled boundary as `bibliomatics parse` and `bibliomatics audit`. It does not pull images.

On a Docker VM host, both the checkout and extractor scratch directory must be shared with the active daemon. Set `BIBLIOMATICS_PARSER_TMPDIR` to an existing absolute directory visible to Docker (for example an ignored build directory under a shared checkout). When unset, direct parsing honors the OS temporary directory, including `TMPDIR` on POSIX. Each invocation creates and removes its own private scratch subdirectory. This setting is for the direct CLI parser, not managed parser backends.

If any required parser snapshot is unavailable, `check` stops before dependent registry, example, affected-entry and baseline checks. The diagnostic report retains the blocking cause and sets `check_scope.manuscript_unavailable` to true. Editorial/dependency reports and baseline candidates are not written; previous files, if any, are stale. A valid parsed document still receives all normal checks.

## Verify an edition

```bash
bibliomatics check --root . --parser-image YOUR_LOCAL_PARSER_IMAGE \
  --attribute print-edition --run-examples \
  --report build/diagnostics.json
```

Config attributes are supplied as Asciidoctor attributes; repeated CLI attributes take precedence. The parser evaluates conditional editions and includes, and exposes the effective listing content after tag and line-range selection.

## Discover dependencies

```bash
bibliomatics dependencies --root . --entry book/book.adoc \
  --parser-image YOUR_LOCAL_PARSER_IMAGE --attribute print-edition

bibliomatics check --root . --parser-image YOUR_LOCAL_PARSER_IMAGE \
  --attribute print-edition --changed book/artwork/diagram.svg
```

The dependency set contains the manuscript entry, parser-consumed local includes, resolved local block/inline image paths, missing optional includes and the reachable interdocument reference closure. It does not include an inactive conditional include. Included code with a configured source suffix is subject to example-manifest coverage checks.

Image paths are interpreted relative to the outer entry's directory plus the effective imagesdir. This matches the intended document-relative HTML asset layout. A consumer that relocates HTML, uses a different asset base, or embeds assets must account for that separately. Nonlocal or ambiguous image paths are blocking in this mode. Missing local images, paths escaping the checkout, and symbolic links are rejected by the Go workspace checks.

The set is not a complete render-cache manifest. Missing optional includes are retained as absent invalidation dependencies rather than consumed source. External resources, font files, stylesheets, toolchain identity, example transitive dependencies and generated renderer inputs need explicit treatment. Do not infer cache validity from this command alone.

## Interdocument references

The checker resolves Asciidoctor's conventional source-to-HTML references, such as `xref:guide/next.adoc#target[Next]`, relative to the outer entry's directory. It parses the referenced source using the same parser image and supplied attributes, checks the fragment against that document's own anchor catalog, and follows its references transitively. Each source is parsed at most once per invocation; cycles terminate. A missing file, missing anchor, root escape or unsupported output mapping is blocking.

Target-only documents contribute structural findings and dependency inputs, not concept declarations or example-manifest coverage to the primary manuscript. To enforce their editorial policies, configure them as primary entries. The resolver supports the default `.adoc` to `.html` mapping; custom prefixes/suffixes, arbitrary HTML targets and per-target edition attributes are not inferred. Rendered PDF/HTML destinations remain a separate publication gate.

## Optional inputs

```bash
bibliomatics dependencies --entry book/book.adoc --manifest
```

This returns two sorted arrays, `required` and `missing_optional`. The ordinary dependency array contains both. An active absent `include::file.adoc[opts=optional]` is tracked without treating it as an executed example or a consumed file. When the file appears it becomes a required input in a freshly generated manifest. Inactive conditional includes are not tracked.

Use required paths with `render-cache --input` and absent optional paths with `--optional-input`; regenerate the manifest whenever source or edition attributes change. Optional paths must be root-confined regular files when present. Their absence or content is fingerprinted. See [rendering](../rendering.md).

## Editorial declarations

The validator uses explicit AsciiDoc block attributes rather than interpreting comments that Asciidoctor has discarded.

```asciidoc
[#reader]
[booktool-defines=reader]
== Reader

A reader supplies bytes.

[booktool-requires=reader]
This example uses a reader.
```

Multiple concept IDs can be specified as a quoted comma-separated value, e.g. `[booktool-requires="reader,writer"]`. The definitions and prerequisites still reference the normal concept registry. Existing concept ordering and release checks apply.

Old `// defines:` and `// requires:` comment markers are blocking rather than silently ignored. The migration guard is deliberately conservative: it searches active included AsciiDoc files for matching raw lines, even if those particular lines are in a code block or an inactive part of that file. It is not a second structural parser.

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

Parser diagnostics are hard integrity findings. The explicit image alt-text presence rule is governed by policy, but parser-generated fallback alt text is not distinguished from author-written text. Prose extraction covers simple blocks, list items, ordinary table cells, nested AsciiDoc table documents and raw titles. Specialized conversion contexts still need more coverage. Inline conversion events are not exact occurrence counts. Conventional local interdocument references are resolved; unsupported output mappings remain blocking. Parser source locations are not exact byte ranges. These checks are not a publication certificate.

The redundant source parser has been removed. Continue expanding the semantic extractor and independent synthetic regression fixtures rather than adding a second parser.

## Resource and source boundaries

Parser invocations use an explicit five-minute deadline, a 1 GiB memory/no additional swap limit, two CPUs, 128 processes, and a 128 MiB temporary filesystem in addition to the existing read-only/network-disabled Docker configuration. JSON output is capped at 64 MiB and diagnostics at 1 MiB. Exceeding a cap fails the operation, never produces a truncated successful snapshot. On failure or cancellation, the wrapper attempts removal using Docker's recorded container ID and reports cleanup errors. This is a trusted disposable-checkout boundary, not a hardened hostile-workload sandbox. Docker resource-controller support and a trusted local image are required.

Semantic source paths must refer to the entry or a consumed include. Inline source paths and lines must agree with the owning block when supplied. Include origins must be observed sources; optional missing events must match the missing dependency list. Parser includes reject symlink aliases even when the resolved target remains within the workspace. Missing optional targets with symlink ancestors also fail. Block source positions remain approximate; exact inline offsets and selected-line maps are not claimed.

Snapshots are limited to 250,000 nodes, one million events/anchors/diagnostics per collection, and 64 MiB serialized JSON. The concept analyzer limits registries to 100,000 vertices, 500,000 declared prerequisite edges and one million events. These are fixed supported limits, not guarantees that all inputs below them are cheap.

A full manuscript check allows at most 256 distinct parser attempts, 500,000 aggregate nodes, one million aggregate inline events, 256 MiB of aggregate serialized snapshots, and a 15-minute shared parse/traversal deadline. Exceeding these limits is a blocking finding. Distinct-owner inline anchor collisions and collisions with block IDs are blocking; repeated conversion callbacks from the same owner cannot reliably establish an exact duplicate count. Native parser warnings remain blocking. Exact same-block duplicate occurrence detection is not guaranteed.
