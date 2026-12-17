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

## Reuse parse snapshots

`parse`, `dependencies` and `check` parse the manuscript independently by default, so a `make check` loop that runs all three parses each entry several times. Opt in to reuse with both flags on each command:

```bash
bibliomatics dependencies --root . --entry book/book.adoc --manifest \
  --snapshot-cache build/snapshots --snapshot-policy parse-on-miss
bibliomatics check --root . --report build/diagnostics.json \
  --snapshot-cache build/snapshots --snapshot-policy parse-on-miss
```

There is no implicit policy. `parse-on-miss` reuses a snapshot that is proven current and otherwise parses and stores a new one; use it in ordinary build loops. `require` reuses a proven snapshot and otherwise fails without parsing, so `check` reports the manuscript as unavailable. Use `require` only to assert that reuse happened, for example in CI or a benchmark, because a snapshot is sometimes legitimately not stored (see below). Without the flags nothing changes: every command parses fresh and its report has no new fields. `check` requires `--report` when reuse is requested, so the snapshots used are always recorded. Release checks and baselines are approval inputs and always parse fresh: `check` exits 2 when the flags are combined with `--release`, `--baseline`, `--write-baseline` or a configured `baseline`, before creating the snapshot directory.

Each record holds the raw extractor output, before any destination plan, and is keyed by the format version, the resolved checkout path, the root-relative entry, the exact ordered parser attribute list (configured attributes, then `--attribute` values), the parser image ID resolved from the tag at every use, the embedded extractor's SHA-256, the document schema and the toolkit build. The parse is run against the resolved image ID, so a retagged image cannot change it. Before reuse, the record must decode strictly, match the key, and match its stored snapshot digest. The inputs listed in the record must equal the set derived from the snapshot itself:

- the entry, every consumed include and every `present` include event, with their SHA-256 digests;
- every missing optional include and every missing required include event, which must still be absent;
- every local image target, by digest or absence, because the converter can read images (for example with `data-uri` or inline SVG).

Each input is resolved with the same root confinement and symlink rejection as the checks. Any difference, unreadable or damaged record, or unavailable image identity means no reuse. The snapshot is then decoded and validated exactly like a fresh one, so the commands produce the same findings. Records are written to a temporary file and renamed, so concurrent writers never expose a partial record.

A fresh snapshot is not stored when its binding cannot be established:

- an input mentions a time-dependent intrinsic attribute such as `{localdate}` or `{docdate}`, or an attribute value does, because the output follows the clock or a file time rather than consumed bytes;
- an input changed state during the parse, or any input was modified less than two seconds before the parse started or after it;
- an input is not a confined regular file.

The command still uses its fresh snapshot and reports why it was not stored. Only attribute references such as `{localdate}` (any letter case) prevent storage; a conditional such as `ifdef::localdate[]` is constant and does not. Because of the modification-time guard, a run that starts within two seconds of saving or generating a file parses again, and inputs that a build rewrites before every run (generated includes, for example) never get reuse.

`check` adds a `snapshots` array to its JSON report when reuse is requested. Each item records the entry, `source` (`reused`, `parsed` or `unavailable`), the record key, the image ID, the snapshot SHA-256, the binding SHA-256 (the digest of the record line that holds the key and every input digest), whether it is stored, and the reason a stored record was not used. `parse` and `dependencies` print the same facts to stderr only; their machine-readable output is unchanged and does not record the snapshot. Sealed evidence must therefore rely on the `check` report: when `check` runs inside an evidence plan, declare its report as an artifact so the receipt binds the snapshots used, and do not declare output from `parse` or `dependencies` run with reuse as a sealed artifact. Keep the snapshot directory out of the plan's declared inputs; a run that writes into its own inputs fails as changed.

Expected saving: in the [NP0 profile](../../examples/parsing/README.md#recorded-results), a fresh `parse` of the 2,000-page synthetic fixture took about 2.4 s, almost all in the container, and `dependencies` and `check` each repeat it. Reuse replaces a repeat with a Docker image inspection, hashing every input and reading and decoding the stored snapshot. The NP0 `check-reuse` stage measures the actual difference; no hosted measurement is recorded yet. That harness dates its generated fixtures in the past so every snapshot is stored, which is the best case for reuse.

The directory is a trusted local store with the same trust model as render-cache. Records are checked against current files, not authenticated: anyone who can write to it can forge a consistent record. Records contain the full parsed manuscript text and the absolute checkout path, and are bound to that path, so moving the checkout means parsing again. Do not share it between users, and use a fresh directory or a fresh parse when that cannot be assured. File edits made by another process while a snapshot is being validated are not detected beyond the modification-time guard; the checkout is assumed to have no concurrent writers, as for the other root confinement checks.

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
