# Book configuration

A book owns its configuration, sources, examples and editorial registries. The toolkit validates declared inputs without modifying the manuscript. The default configuration file is `bookcheck.json` in the book root.

```bash
bibliomatics check --root . --run-examples --report build/diagnostics.json
```

See the [runnable quickstart](../quickstart.md) for an entire example repository layout.

## Configuration fields

| Field | Type | Purpose / default |
| --- | --- | --- |
| `schema_version` | integer | Version 1; defaults to 1. |
| `profile` | string | `strict-v1` (default), `standard-v1`, or `compatibility-v1`. |
| `rules` | object | Editorial rule severity overrides; hard integrity rules cannot be weakened. |
| `entries` | string array | Required nonempty list of root-relative manuscript entries. |
| `parser_image` | string | Trusted local Docker image containing Asciidoctor; required for manuscript checks unless overridden by `--parser-image`. |
| `attributes` | object | Asciidoctor document attributes. |
| `listing` | object | Positive line and column limits; defaults to 30 and 72. Optional `scope`: `included` (default) or `tagged`. |
| `prose` | object | Optional `no_em_dash` and `forbidden` terms. |
| `concepts` | string | Root-relative concept registry path. |
| `claims` | string | Root-relative claim/evidence registry path. Rows may carry `verified_binding` (written by `claims promote --document` or `claims bind`) and `tests` (`dir:TestName` links to Go tests that assert the claim). |
| `findings` | string | Root-relative review registry path. |
| `derived_assets` | array | Optional rules mapping generated files a section shows to the inputs they are generated from: `{"pattern": "book/diagrams/generated/{name}-light.svg", "inputs": ["book/diagrams/{name}.svg.tmpl", "book/style/themes/*.css", "cmd/diagrams/*.go"]}`. `{name}` matches one path segment and `*` matches within a segment. Review freshness hashes the inputs, covering every variant. A rule whose input matches no file leaves the figure unresolved, never fresh. List **every** file the generator reads, including shared stylesheets; an omitted input makes changes to it invisible. |
| `example_scope` | string | `files` (default), `directory` or `tree`. When a section includes a file of a registered example, it depends on the example's sources and stdout. With `directory` it also depends on every other file in their directories, such as tests; with `tree`, also every file in their subdirectories, such as `testdata/`. Hidden files and folders (names starting with `.`, such as `.DS_Store`) are skipped unless registered as sources. |
| `reviews` | string | Optional root-relative review record registry (ED5). `check` validates it; `reviews status` reports freshness. Records are not acceptance or approval. |
| `examples` | string | Root-relative example manifest path. |
| `languages` | object | Named runtime adapter configurations. |
| `baseline` | string | Optional reviewed root-relative debt baseline. |
| `planned_destinations` | string | Optional root-relative declaration of future local cross-reference targets. |
| `example_source_suffixes` | string array | Defaults to .go, .py, .rs, .java, .js. |
| `global_dependencies` | string array | Root-relative paths affecting every configured entry. |
| `global_prefixes` | string array | Root-relative path prefixes affecting every configured entry. |

Unknown configuration fields are rejected. The strict profile requires all four registry paths; the standard profile requires findings. See [policies](policies.md). Workspace paths are confined to the trusted book root and symbolic-link paths are rejected.

## Example configuration

```json
{
  "schema_version": 1,
  "profile": "strict-v1",
  "parser_image": "booktool-parser:local",
  "entries": ["book/book.adoc"],
  "attributes": {"codedir": "examples"},
  "concepts": "metadata/concepts.json",
  "claims": "metadata/claims.json",
  "findings": "metadata/findings.json",
  "examples": "metadata/examples.json",
  "languages": {
    "go": {"adapter": "go", "version": "1.27"}
  },
  "listing": {"lines": 30, "columns": 72},
  "prose": {"no_em_dash": true, "forbidden": ["seamless"]},
  "global_prefixes": ["book/style/", "metadata/"],
  "global_dependencies": ["bookcheck.json", "toolkit.lock"]
}
```

Use a canonical manuscript entry for global IDs and prerequisite ordering. Do not list the same included manuscript twice. Use `bibliomatics dependencies --entry PATH` for a standalone preview.

## Editorial registries

### Concepts

A JSON object keyed by concept ID. Each concept has a `defined_at` manuscript anchor and a `requires` prerequisite array. Optional `term` and `definition` fields populate the glossary.

```json
{
  "reader": {
    "defined_at": "reader-interface",
    "requires": [],
    "term": "Reader",
    "definition": "An interface for reading bytes."
  }
}
```

In the manuscript, add the explicit definition marker at its anchor:

```asciidoc
[#reader-interface]
[booktool-defines=reader]
== Reader
```

Attach `[booktool-requires=reader]` to blocks that depend on the concept. The checker validates explicit declarations, definition order and prerequisite cycles using the same engine as [bibliomatics concepts](../concepts.md); it does not infer concepts from prose.

### Claims

A JSON array with `id`, `section`, `claim`, `evidence`, `status` (pending or verified), and `verified_against` when verified. Evidence may be a URL or a reference to recorded tests.

```json
[
  {
    "id": "reader-contract",
    "section": "reader-interface",
    "claim": "Reader reads bytes into a supplied slice.",
    "evidence": "https://pkg.go.dev/io#Reader",
    "status": "pending"
  }
]
```

The checker validates evidence fields and declared statuses, not the truth of a claim or the contents of a URL.

### Review findings

A JSON array with `id`, `section`, `description`, `severity` (must-fix, should-fix, note), `status` (open, resolved, accepted), and `resolution` for resolved or accepted findings.

### Examples

A JSON array with `id`, `sources` (root-relative paths) and either `command` (argv array) or a named `language` with `action` and `args`. Optional fields: `cwd` (default root), `timeout` (default 60 seconds, maximum 600), `stdout` (golden file), and `exit` (default 0).

```json
[
  {
    "id": "reader-demo",
    "sources": ["examples/reader/main.go"],
    "language": "go",
    "action": "run",
    "args": ["./examples/reader"],
    "stdout": "examples/reader/stdout.txt",
    "timeout": 120
  }
]
```

Commands execute only with `--run-examples`. Run only trusted manifests in a controlled environment without secrets. See [language adapters](../adapters.md).

## Verification modes

- Normal checks validate manuscript structure and configured registries. Example execution is opt-in.
- `--release` adds explicit definition-marker requirements, verified claim and substantive review-finding checks according to the selected policy, and mandatory example execution.
- Repeated `--changed PATH` reports affected configured entries as JSON. This is declared source dependency analysis, not a complete renderer dependency graph.

Run [bibliomatics coverage --release](../inventory.md) separately for API references. Rendering, security review and editorial approval remain independent consumer gates.

## Rendering configuration files

Rendering settings are not fields of `bookcheck.json`, which rejects unknown fields. Each rendering command reads its own trusted operator file, passed by path. Plan paths are root-relative; relative paths inside an appearances or units configuration resolve against that file's directory. Unknown fields are rejected in each file. The keys below are specified, with defaults, limits and refusals, in the [rendering guide](../guides/rendering.md).

| File | Passed as | Top-level keys | Specified in |
| --- | --- | --- | --- |
| Batch plan | `render-cache --plan PATH`, with `--workers N` and repeated `--class-limit NAME=N` | `schema_version`, `stages` (`id`, `depends_on`, `class`, `inputs`, `optional_inputs`, `output`, `command`, `identity`, `timeout_seconds`), `classes` (`limit`, `memory_sensitive`), `memory` (`admission_timeout_seconds`, `poll_ms`, `abort_after_seconds`, `abort_level`, `admit_at`), `ports` (`first`, `last`) | [Trusted batch plans](../guides/rendering.md#trusted-batch-plans-candidate) |
| Appearances configuration | `appearances check\|render\|verify --config PATH` | `schema_version`, `renderer` (`dir`, `browser`, `node`, `timeout_seconds`, `driver`: `"cli"` by default or `"driver"`), `port`, `primary`, `appearances` (`name`, `entry`, `output`), `lanes`, `derive` (`"roles"`, driver only), `residue` (`"narrow"` by default or `"full"`, roles only), `mode`, `cli_args`, `verify` (`preflight_manifest`) | [Several appearances from one layout](../guides/rendering.md#several-appearances-from-one-layout-preview) |
| Units configuration | `units check\|render\|verify --config PATH` (`units pages` reads manifests instead) | `schema_version`, `entry`, `split` (`by`, `isolate_index`), `running_strings` (`name`, `from`, `setters`), `page_references`, `local_counters`, `book_counters`, `render` (`viewer_lib`, `browser`, `output`, `cache`, `port`, `workers`, `browsers`, `max_iterations`, `fallback`, `memory_sensitive`, `memory_admit_at`, `timeout_seconds`, `assembly_workers`, `check_scope`), `appearances` (`derive`, `primary`, `appearances`) | [Incremental layout units](../guides/rendering.md#incremental-layout-units-contract-preview) |

In a units configuration with `appearances`, every appearance names its own output and `render.output` is refused. `render.browsers` defaults to 1 and may not exceed `render.workers`, which defaults to 2 concurrent tabs. The diagnostic `render.measure_targets` option was removed: every unit render now measures its destination targets, and a configuration that still sets it is refused as an unknown field. Configurations are trusted input: they name executables and browsers that run with your permissions.

## Parser-backed validation

Both `check` and `dependencies` accept `--parser-image IMAGE` and repeated `--attribute NAME[=VALUE]` flags. Config attributes are passed to Asciidoctor as document attributes; CLI attributes override the corresponding config values. Editorial declarations use `booktool-defines` and `booktool-requires` block attributes instead of comment markers. See [parser-backed validation](../parser-validation.md) for the exact contract. Asciidoctor is the only manuscript parser.

## Supported syntax and limits

The [Asciidoctor integration](../document-model.md) handles conditional editions, tagged and line-range includes, anchors and effective listing source. The validator tracks absent optional includes and resolves conventional local interdocument references; unsupported output mappings remain blocking. See [parser validation](../parser-validation.md) for remaining coverage limits.

Prose checks are heuristics; listing dimensions are measured in source text, not physical print width. By default only listings that an entry includes are measured. Set `"listing": {"scope": "tagged"}` to also measure every `tag::name[]`/`end::name[]` region in the example registry's sources before any prose includes it, for example while examples are prepared ahead of drafting. Such findings name the region (`hello.go:13 (tag wide, not yet included)`) and use the same `listing-size` rule and severity; regions an entry already includes are measured once, at the include site. Includes that select a whole file, wildcards or negated tags count as including every region of that file. Figure alt-text presence does not certify its quality. Use [rendering verification](../rendering.md) to compare actual output, and maintain independent technical and editorial review.

## Planned destinations

A staged publication can declare future local anchors without inventing manuscript content. Set `planned_destinations` to a root-relative JSON file:

```json
{"schema_version":1,"entries":{"book.adoc":["later-topic"]}}
```

Use ordinary AsciiDoc references such as `<<later-topic,Later topic>>`. A declared absent local destination is reported in `pending_references` during draft checking. An unknown destination remains a hard integrity error. Every pending reference blocks `check --release` under the existing non-overridable cross-reference rule. Unused declarations do not block release. A declaration never creates an anchor or satisfies claim, coverage, concept or registry checks. A real anchor resolves the reference automatically. The plan is a tracked dependency; include it in sealed evidence inputs. Entries are separate namespaces; missing interdocument paths and anchors retain strict behavior. Each entry may declare at most 10,000 destinations; the plan file may hold at most 256 entries and 1 MiB, so one shared file can serve many standalone or preview entries.

### Owner labels (schema 2)

To record where each planned target will live, for example its destination chapter, use `schema_version: 2` and an optional `owners` map:

```json
{"schema_version":2,
 "entries":{"book.adoc":["later-topic","appendix-notes"]},
 "owners":{"book.adoc":{"later-topic":{"id":"ch-streams","title":"Streams"}}}}
```

Each owner labels a declared target of the same entry. `id` is required (at most 256 bytes, no control characters) and `title` is optional (at most 1024 bytes). Owners are opaque publication labels: they are never resolved against the manuscript, because the destination is usually not written yet, and they do not affect checking or release. Schema 1 plans keep their exact meaning, and a schema 1 plan with `owners` is rejected. Schema 2 without `owners` behaves exactly like schema 1. Owner labels are recorded in snapshots as `planned_owners`; snapshots from plans without owners are unchanged byte for byte. The draft HTML converter accepts both schemas and ignores owners.

For explicit snapshot extraction, pass `parse --planned-destinations PATH`; the snapshot records the entry's declarations and `document` reports pending reference events. `references` groups those events per target, lists unused declarations and compares a later snapshot with an earlier report (see [CLI reference](cli.md#track-cross-reference-obligations)). The native graph distinguishes `planned_anchor` and `planned_reference` from observed anchors and unknown references. Event counts are not exact macro occurrence counts. For draft HTML with the bundled print-index converter, set the trusted process environment `BOOKTOOL_PLANNED_DESTINATIONS` to the plan file and `BOOKTOOL_PLANNED_ENTRY` to the corresponding entry key. Declared missing local links render as non-clickable text with a forthcoming marker; real links retain their ordinary HTML. Do not set these environment variables for release rendering; run the strict release check and verify actual rendered destinations separately.
