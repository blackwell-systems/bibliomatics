# CLI reference

The native binary is `bibliomatics`. Run `bibliomatics --help` or `bibliomatics COMMAND --help` for the authoritative list of flags. All examples assume the binary is on PATH and commands run from a trusted book checkout unless otherwise specified.

## Command overview

| Command | Required inputs | Output |
| --- | --- | --- |
| `check` | Book root containing configuration and declared sources | Diagnostics; optional JSON report |
| `doctor` | Docker host; optionally a trusted local parser image | Structured diagnostics and actionable fixes |
| `parse` | Trusted checkout, entry, local Docker image | Semantic document JSON; optional output file |
| `document` | Version 1 document JSON | Structural findings, optional JSON report, or consumed include paths |
| `claims` | Claims registry; claim IDs to promote, reopen or bind; a snapshot to bind or report against | The same registry with only the named rows changed and a per-row diff, or a claim freshness report |
| `reviews` | Document snapshot, section anchors; review registry for status | Section and file digests for a review record, or a freshness report per review, section and finding |
| `lint` | Document snapshot | Advisory report of inline constructs Asciidoctor rewrites in technical text; exit 1 only with `--gate` |
| `references` | Parser-backed document JSON; optional destination plan or prior reference report | Per-target cross-reference report or baseline comparison JSON |
| `dependencies` | Book configuration and standalone entry | JSON path array or required/missing-optional manifest |
| `concepts` | Document snapshot, concept registry, report path | Graph JSON and optional DOT |
| `inventory` | Inventory JSON or explicit Go standard package selection | Fingerprints or raw inventory JSON |
| `coverage` | Inventory, plan, document snapshot and report path | Reconciliation report and release exit status |
| `index` | Document JSON, concept object, subject array, JSON destination | Curated indexes; optional AsciiDoc |
| `serve` | Fixed workspace, evidence plan/run, edition and read authority | Local read-only Studio preview |
| `jobs` | Linux, fixed operator parser binding, private store and explicit parse authority | Durable foreground job management and result inspection |
| `inspect` | Fixed workspace, evidence plan/run, optional snapshot and offset | Bounded section metadata from current evidence |
| `evidence` | Trusted verification plan, workspace and fresh run directory | Completed receipt and current/stale/failed/incomplete result |
| `quality` | JSON and HTML destinations; report directory or evidence plan/run | Standalone summary; bound mode rejects noncurrent evidence |
| `render-cache` | Declared inputs, output, identity, renderer argv | Rendered file and cache metadata |
| `appearances` | Trusted appearances configuration naming each appearance's converted entry HTML and output; a supported renderer installation for `render` | Static contract report, or one PDF per appearance with a verification manifest |
| `units` | Trusted units configuration naming the converted edition, its boundaries, running strings, declared page references and counters, and optionally render settings and appearances | Static unit contract report (`check`); research preview: one assembled PDF per edition or per appearance, with a manifest (`render`), manifest re-check (`verify`), and for development the pages a build can have changed (`pages`) |
| `pdf-verify` | PDF and expectation manifest | PDF preflight JSON, optional link and print-index checks, and verification exit status |
| `pdf-review` | Review manifest naming one entry's PDF in each reading theme | Advisory review JSON with per-check states and findings merged across themes; exit 1 only with `--gate` |
| `pdf-compare` | Distinct reference and candidate PDFs, explicit edition or bytes mode | Comparison JSON; optional report file |
| `visual` | Reference and candidate PDF paths | Comparison JSON; optional report file |
| `audit` | Prepared checkout, entry, local Docker image | Structural audit JSON |
| `assets` | New destination directory | Embedded parser, converter and stylesheet |
| `commands` | None; optional format | Static JSON or Markdown command/flag catalog |
| `completion` | Explicit shell or candidate request | Shell completion script or static candidates |

## Discover commands

```bash
bibliomatics commands
bibliomatics commands --format markdown
bibliomatics commands --format reference
```

The version-1 JSON catalog lists command names, summaries, groups, conservative authority categories and known subcommands. Discovery performs no workspace reads, execution, or capability grants. Flag metadata is derived from the same standard-library registrations used during execution, including type, default text, usage and repeatability. Action-specific validation remains owned by the handlers; metadata does not infer conditional requirements, accepted combinations or runtime permissions. Use `bibliomatics help jobs run` for hierarchical help or the existing `bibliomatics jobs run --help` path. The [generated command catalog](command-catalog.md) is checked for drift in CI.

## Shell completion

Generate a script from a reviewed binary, then source it in Bash:

```bash
bibliomatics completion --shell bash > bibliomatics.bash
source ./bibliomatics.bash
```

The script completes registered command, action and flag names only. It does not read workspace data, complete values, infer credentials or run verification. It stops at positional arguments and `--`. Zsh, Fish and PowerShell 7 wrappers can also be generated with `--shell zsh`, `--shell fish`, or `--shell powershell`. These wrappers invoke the metadata-only candidate matcher with already-tokenized arguments, not a publication command. CI checks syntax, matcher behavior and real interpreter adapters; wider interactive terminal/platform acceptance remains separate. Source reviewed scripts using the corresponding shell. Regenerate after changing binary versions.

## Diagnose the direct parser environment

```bash
bibliomatics doctor
bibliomatics doctor --parser-image booktool-parser:local --report build/doctor.json
```

Host-only mode diagnoses CLI availability, Docker context and engine reachability, and missing executables referenced by the active Docker config's `credsStore` and `credHelpers`. It uses DOCKER_CONFIG when set; otherwise it uses the home directory's .docker/config.json. It does not invoke credential helpers, read credentials from helpers, print authentication fields, pull images, or edit configuration. A stale Docker Desktop helper after moving to Colima is actionable: install the required helper or review and update the stale config setting yourself. The selected context is reported; DOCKER_HOST may override it and its value is not printed.

With an explicit trusted local parser image, doctor additionally checks the image exists and runs the existing read-only, network-disabled, resource-bounded parser on a disposable synthetic document inside the effective parser scratch directory. It exercises both the synthetic root and extractor mounts, then cleans up. For a mount failure set BIBLIOMATICS_PARSER_TMPDIR to an existing absolute path visible to the active Docker VM. The probe does not access or certify a real manuscript checkout. A missing image is a failure only when explicitly requested; prepare the image separately. Requested failures return nonzero and include a one-line fix in stderr and the structured JSON report. Skipped checks are explicit; host-only success is not parser-mount acceptance. This command is separate from the optional controlled Podman job preflight.

## Check a manuscript

```bash
bibliomatics check --root . --run-examples --report build/diagnostics.json
bibliomatics check --root . --run-examples --release
bibliomatics check --changed book/chapter.adoc --changed examples/demo.go
```

`--config` is root-relative (default `bookcheck.json`). Examples execute only with `--run-examples`; release checks require execution. Repeat `--changed` for multiple paths; affected entries are emitted as JSON in addition to validation. `--baseline` selects an approved root-relative baseline. `--write-baseline` writes a new candidate, never overwrites one, and cannot be combined with release checking.

Both `check` and `dependencies` require `parser_image` in the configuration or a `--parser-image IMAGE` override. Repeat `--attribute NAME[=VALUE]` for edition selection. This requires a trusted local Docker image containing Asciidoctor. Failure to parse is blocking; there is no fallback. See [parser-backed validation](../parser-validation.md) for the marker convention, image base and limitations.

To parse each entry once across `parse`, `dependencies` and `check`, pass `--snapshot-cache DIR` with an explicit `--snapshot-policy` of `parse-on-miss` or `require`. A stored snapshot is reused only when the root, entry, attributes, resolved parser image ID, extractor, toolkit build and every consumed or absent input are unchanged. `check` then requires `--report` and records the snapshots it used there. Use `parse-on-miss` in build loops and `require` only to assert reuse. Release checks, `--baseline`, `--write-baseline` and a configured baseline reject the flags. Sealed evidence must rely on the `check` report, not on `parse` or `dependencies` output produced with reuse. See [reusing parse snapshots](../architecture/parser-validation.md#reuse-parse-snapshots).

See [configuration](configuration.md) and [policies](policies.md).

## Inspect documents and dependencies

Use the isolated parser when a local trusted Asciidoctor image is available:

```bash
bibliomatics parse --root . --entry book/book.adoc \
  --image YOUR_LOCAL_PARSER_IMAGE --output build/document.json
bibliomatics document --input build/document.json --includes
```

`--attribute` is repeatable for edition selection. Include provenance is not a complete renderer dependency graph. `parse` returns nonzero on recorded findings, prints each finding (such as an unresolved cross-reference) to stderr and still writes the snapshot for inspection; full snapshots may contain private content. See [document model](../document-model.md).

The equivalent extraction can be performed explicitly in a controlled Ruby environment:

```bash
bibliomatics assets --dir build/asciidoc-assets
ruby build/asciidoc-assets/asciidoc_ast.rb . book/book.adoc > build/document.json

bibliomatics document --input build/document.json \
  --claims metadata/claims.json --findings metadata/findings.json \
  --registry metadata/coverage.json \
  --report build/document-check.json

bibliomatics dependencies --root . --entry book/sample.adoc
```

Create the parent directory before extracting assets. The asset destination itself must not exist. Ruby and Asciidoctor are required for the parser invocation, not for validating existing document JSON. `--registry` is repeatable and checks only that each row's `section` names an existing anchor. `--claims` and `--findings` take one typed registry each and apply the same integrity rules as `check`: required fields, valid statuses, unique IDs, known section anchors, `verified_against` on every verified claim and a resolution on every closed finding. They never apply release rules, so pending claims and open findings pass. This makes `document` a cheap, Docker-free pre-commit check for anything `check` would block in a registry. Use `dependencies --manifest` for separate required and missing optional arrays; default output includes both. Dependency discovery is not a full renderer dependency graph.

## Lint inline substitution traps

Some ordinary-looking inline AsciiDoc is valid and produces no warning, yet renders different technical text from what the author wrote. `lint` finds these constructs in a parsed snapshot, without Docker:

```bash
bibliomatics lint --document build/document.json [--prose-dashes] [--report build/lint.json] [--gate]
```

It simulates Asciidoctor 2.0's normal inline substitutions in their real order: passthrough extraction, then the quote pass (bold, curved quotes, code, italic, highlight, superscript, subscript), then replacements. It reports what lands inside code, plus backticks that fail to close a code span. Each finding gives the file, line and column, the construct, what it renders as, and a suggested fix. Every rule was checked against Asciidoctor 2.0.23 output.

| Construct | Example in a code span | Renders as |
| --- | --- | --- |
| unclosed-code | `` `Widget`'s ``, `` `Reader`s `` | A backtick followed by an apostrophe, quote, letter or digit does not close the span. The span extends to a later backtick (with a curly apostrophe) or never forms, leaving literal backticks. |
| character-reference | `a&amp;b`, `&lt;`, `&#169;` | The referenced character instead of the spelled reference |
| arrow | `<-ch`, `a->b`, `x <= y`, `a => b` | U+2190, U+2192, U+21D0, U+21D2 |
| ellipsis | `./...`, `f(args...)` | U+2026 and a zero-width space |
| double-hyphen | `build--run`, `a -- b` (not `--flag`) | U+2014 em dash |
| mark-symbol | `(C)`, `(R)`, `(TM)` | U+00A9, U+00AE, U+2122 |
| apostrophe | `it's`, `x'y` (not `'a'`) | U+2019 |
| superscript, subscript | `x^2^`, `/a~1b/m~0n` | Superscript or subscript without the marks |
| strong, emphasis, mark | `**kwargs**`, `__init__`, `*p*`, `#x#` | Bold, italic or highlighted text without the marks. A `*` in one code span can also pair with a `*` in a later one. |

Protected forms report nothing:
- literal monospace (`` `+x <= y+` ``);
- the other passthroughs (`+...+`, `++...++`, `+++...+++`, `$$...$$`, `pass:[...]`);
- a backslash escape (`` `x \<= y` ``).

Markup and replacements in prose are treated as intended formatting. With `--prose-dashes`, double hyphens in prose that render as em dashes are also reported, for projects that disallow em dashes.

Monospaced table cells (`m|`) are scanned as code. Listings and literal blocks are not scanned, since substitutions do not apply there by default, but their titles are.

The command exits 0 with findings (advisory) unless `--gate` is given. It is a separate command rather than a `check` rule because adding a rule changes the policy signature, which would invalidate existing check baselines.

Limits:
- Block-level `subs` overrides, attribute substitution and custom extensions are not modelled.
- A block title is reported at its block's line.
- A table cell's column counts from the start of the cell.

## Record claim status transitions

Hand-editing a claims registry makes it easy to set `status: "verified"` without `verified_against`, which `check` then blocks. `claims promote` makes the valid transition the easy one:

```bash
bibliomatics claims promote --registry metadata/claims.json \
  --ids alpha-claim,beta-claim \
  --verified-against "Library v1.2 docs and source; review at <revision or URL>" --dry-run
bibliomatics claims reopen --registry metadata/claims.json --ids beta-claim
```

`promote` sets `status` to `verified` and `verified_against` together on pending claims. `reopen` sets verified claims back to `pending` and removes their `verified_against` value, which stays in version control history. Both refuse the whole request, writing nothing, when an ID is unknown or repeated, a claim is not in the expected status, `--verified-against` is empty, or an edited row would fail `check`'s claim rules.

Only the named rows change. Key order, unknown fields, spacing, escapes and the trailing newline are preserved everywhere else, and the file is replaced atomically. Each changed row is printed as a line diff; `--dry-run` prints the diff without writing. The registry path is resolved inside `--root` (default `.`). The command records the author's status; it is not review or approval, and it does not check section anchors (run `document --claims` or `check` for that).

### Bind verified claims to their content

A verified claim can record what it was verified against. That way, later edits elsewhere never require re-establishing it:

```bash
bibliomatics claims promote --registry metadata/claims.json --ids alpha-claim \
  --verified-against "Library v1.2 docs; review at <URL>" \
  --document build/document.json --config bookcheck.json --revision 0123abc
bibliomatics claims bind --registry metadata/claims.json --document build/document.json \
  --config bookcheck.json --revision 0123abc --all-verified --dry-run
bibliomatics claims status --registry metadata/claims.json --document build/document.json \
  --config bookcheck.json --report build/claim-status.json
```

**The binding.** `verified_binding` holds a binding version, the revision label, the claim's section fingerprint (`section-content-v1`) and one digest over every file the claim depends on. Those files are the section's [dependencies](#record-reviews-of-exact-content-ed5) plus every file in the package of each linked test.
- `promote --document` records the binding together with the status.
- `bind` records it for claims that are already verified. Use it once to adopt bindings for existing claims, at the revision whose content you state was verified. `--all-verified` binds every verified claim without a binding, and `--rebind` replaces existing ones.
- Both refuse, writing nothing, if any dependency or linked test cannot be resolved or read.
- `--revision` must be a commit ID of 7 to 64 lowercase hexadecimal characters, such as `git rev-parse --short HEAD`; anything else is rejected before the registry is read.
- `reopen` removes the binding, and promoting without `--document` drops a stale one.

**Status.** `claims status` reports each claim as:
- `pending`;
- `unbound`: verified without a binding;
- `fresh`;
- `stale`: its section's content or a dependency changed since verification;
- `unknown`: a dependency cannot be resolved or read now;
- `missing`: its section no longer exists.

It also reports whether each linked test still exists, and writes a report bound to the snapshot by `document_fingerprint`. Staleness is reported, never enforced: it does not fail `check` or `check --release`.

A claim is bound to its whole section, so any edit in that section makes its claims stale. Edits elsewhere do not.

**Use one canonical snapshot.** Bind claims and check their status against the same kind of snapshot, normally the default edition. A snapshot parsed with other attributes, such as a dark theme, can show different image paths, which no `derived_assets` rule may match, and then reports false staleness. Run `claims status` from a clean checkout: in `directory` or `tree` scope an untracked file in an example directory is still a dependency, unless it is hidden.

**Test links (#41).** An optional `"tests": ["examples/widget:TestZeroWidget"]` names Go tests that assert a claim. Each link is a root-relative package directory and a `Test`, `Benchmark`, `Fuzz` or `Example` function name; a subtest path such as `TestZero/empty` is checked by its top-level function. A linked test is checked for existence only: a test that exists but fails still counts as found.
- `document --claims` checks the link syntax.
- `check` and `claims status` check that each test function still exists, and `check` reports a renamed or deleted test under the `claims` rule.
- Linking never promotes a claim, and tests are not run here.

## Record reviews of exact content (ED5)

A review record states that a review of a given role and method looked at exact section content and observed some findings. It is stored in an optional registry configured as `reviews` in `bookcheck.json`:

```json
[{
  "id": "review-alpha-technical-1",
  "revision": "0123abc",
  "role": "technical",
  "method": "ai-assisted",
  "evidence": "https://example.com/review/1",
  "sections": [{"anchor": "sec-alpha", "version": "section-content-v1", "sha256": "<from reviews fingerprint>"}],
  "assets": [{"path": "book/figures/alpha.svg", "sha256": "<from reviews fingerprint>"}],
  "findings": [{"id": "alpha-wording", "observed": "open"}]
}]
```

Never type the digests. Produce them from the snapshot of the reviewed revision:

```bash
bibliomatics reviews fingerprint --document build/document.json --sections sec-alpha,sec-beta \
  --root . --config bookcheck.json
bibliomatics reviews status --document build/document.json --reviews metadata/reviews.json \
  --findings metadata/findings.json --root . --config bookcheck.json --sections sec-alpha,sec-beta,sec-gamma
bibliomatics reviews dependencies --document build/document.json --root . --config bookcheck.json
```

**What a fingerprint covers.** A section's `section-content-v1` fingerprint covers its heading and the blocks whose nearest enclosing section it is: their raw prose and listing source, titles, styles, IDs, inline cross-reference and index events, and the resolved path of each image. It excludes line numbers, node positions, source file paths and nested sections. An edit therefore changes only the section it is in, and moving content elsewhere in the file changes nothing. Because images count by resolved path, a section fingerprints the same from the whole book and from a standalone entry that includes it.

**Prefer explicit anchors.** Title-derived IDs (those starting with `_`) change when the title changes. They can also name a different section in another entry, for example a repeated "Further reading" heading. `fingerprint` warns about them.

**Dependencies.** A section also depends on files that are not in its text. With `--root` and `--config`, these are resolved automatically and recorded in `assets`:
- **Images it shows.** When a `derived_assets` rule matches a generated image, the dependency is that rule's declared inputs, such as the template, every theme stylesheet and the generator, instead of the generated file. This covers every variant of a themed figure and works in a clean checkout.
- **Code files it includes.** Each include directive is placed in the section of the nearest preceding block in its file. An included file that belongs to a registered example brings in that example's sources and expected output. `"example_scope": "directory"` adds the other files in their directories, such as tests, and `"tree"` also adds files in subdirectories, such as `testdata/`. Both skip hidden files (such as `.DS_Store`) unless they are registered.

`reviews dependencies --document D --root R --config C` lists every section's dependencies. It also lists every shown or included file that cannot be resolved, with a reason; an unresolvable file is never dropped. `fingerprint` fails, listing them, when any dependency cannot be resolved or hashed.

**Freshness.** `status` reports each reviewed section as:
- `fresh`: the content and every dependency match;
- `stale`: the content or a dependency changed;
- `unknown`: a dependency was not recorded, cannot be read now or cannot be resolved, or the fingerprint version differs;
- `missing`: the section no longer exists, for example because it was renamed. This is history, not an error.

Requested sections no review covers are `not-reviewed`. Only changed sections become stale; nothing else is invalidated. Each section reports its latest review per role, and an overall `state` that is the least current of those, so a fresh layout review never hides a stale technical one.

**Findings.** The current status of a finding stays in the findings registry. A review only records what it observed, and `status` derives each finding's history in registry order:
- *reopened*: it was observed resolved or accepted, then open later, either by a later review or by the registry now;
- *carried forward*: it was observed open by two or more reviews.

**Validation.** `check`, and `document --reviews` together with `--findings`, apply the same rules:
- unique IDs;
- a lowercase hexadecimal `revision`, which is a label only (the fingerprint is the binding);
- non-empty `role` and `evidence`;
- `method` of `human`, `ai-assisted` or `automated`;
- every anchor that still exists is a section (an anchor that has disappeared is reported `missing`), with a current fingerprint version and well-formed digests;
- every cited finding present in the findings registry; close a finding rather than delete it. A review may cite any finding it observed, including one recorded against another section;
- no unknown fields.

Staleness never fails `check`; changed content is ordinary editing.

**Readiness.** To show review state in section readiness, Studio and MCP, seal the report in the evidence plan: add the review registry to the plan's inputs, run `reviews status ... --report {output}/reviews.json`, and list `reviews.json` among the required artifacts.
- **What readiness adds:** each anchored section gains `reviews` (its least current state and the latest review per role), and book-level facts gain `reviews` (sections by state, reviewed anchors no longer present, and reopened and carried-forward findings).
- **Snapshot check:** a report made from a different snapshot is `inconsistent` and not joined.
- **What stays the same:** review state never adds blockers or changes `acceptance`, which stays `not-recorded`. Without the artifact the output is unchanged.

**What a record is not.** A record is a statement by whoever wrote it. The method is not authenticated, and an `ai-assisted` or `human` review is not acceptance or approval. Section acceptance is not implemented yet.

## Track cross-reference obligations

`references` groups the parser's cross-reference events by destination and classifies each local target as `resolved` (an actual anchor exists), `pending` (declared in the [destination plan](configuration.md) but not yet written) or `unresolved`. Interdocument and empty-target references are listed separately and excluded from local totals.

```bash
bibliomatics parse --root . --entry book.adoc --image YOUR_LOCAL_PARSER_IMAGE \
  --planned-destinations metadata/destinations.json --output build/document.json
bibliomatics references --input build/document.json --report build/references.json
bibliomatics references --input build/document.json --class pending
bibliomatics references --input build/document.json --baseline baseline/references.json
```

Each target reports its event count, the number of distinct owner blocks, up to 20 sources (path, line, precision and enclosing section) with an explicit `truncated` flag, and where it is defined. Resolved targets name their enclosing section when one node defines them; pending targets report `owner_state: "undeclared"`. Declared targets with no references remain listed as pending with zero events and are counted in `unused_planned`; they are informational, not findings. `--target` and `--class` restrict the listed targets; totals always describe the whole snapshot. Use `--planned-destinations` only for a snapshot that records none.

With a [schema 2 destination plan](configuration.md#owner-labels-schema-2), declared targets carry their owner label in `declared_owner`, pending targets with an owner report `owner_state: "declared"`, and the report adds `pending_by_owner`: referenced pending targets and their events grouped by owner, plus a count of unreferenced declarations per owner, with unassigned declarations first. `--owner ID` lists the targets of one owner, for example one destination chapter, and `--unassigned` lists declared targets without an owner. Reports from plans without owners are unchanged.

Events are deduplicated parser conversion events, not macro occurrences: two identical references in one block count once. Source locations have block precision at best. Totals reconcile with the native graph's reference edges and with `document`'s pending references.

`--baseline` compares the current snapshot with an unfiltered earlier report by stable target key and emits a comparison instead of the report. Transitions are `newly_resolved`, `regressed`, `now_pending`, `now_unresolved`, `new`, `removed` (references deleted, which is not resolution) and `changed` (declaration only). Each change also reports `before_owner` and `after_owner`. An owner change never hides a reference transition: a target that is resolved and moved to another owner is still `newly_resolved`, and `changed` is used only when references are unchanged. The first comparison after adopting owners therefore lists every newly owned target as `changed`; refresh the baseline once after adoption. Reports from different entries, from filtered selections, or with the same identity but different content are rejected rather than partially compared. Identity is a content fingerprint of the decoded snapshot, not a source-control revision. `--fail-on-regression` returns 1 when any target regressed. The command never changes `check` results; release mode still blocks every pending reference.

The same projection is available from sealed evidence with `inspect --operation references` (optional exact `--filter TARGET`), where the identity is the receipt digest and edition.

To adopt it in CI, record a reviewed report as the baseline (`references --report baseline/references.json`), list that file as an input in the trusted evidence plan so its bytes are sealed with the run, and compare each new snapshot with `--baseline baseline/references.json --fail-on-regression`. Refresh the baseline deliberately, in an ordinary reviewed change, when targets are intentionally removed. Scripts that read `pending_references` from `check` or `document` reports keep working unchanged. Migrate them to `references` only after confirming equivalent results, since `references` adds per-target grouping and the other classes rather than replacing the release gate.

## Section readiness

`inspect --operation section-readiness` joins the current sealed run's coverage, claims, findings, diagnostics and pending references onto the manuscript's sections. It reads `document.json` plus whichever of `coverage.json`, `editorial.json` and `diagnostics.json` the receipt recorded, and needs the sections, coverage, diagnostics and editorial read grants.

```bash
bibliomatics inspect --plan verification.json --run-dir build/run-001 --operation section-readiness
bibliomatics inspect --plan verification.json --run-dir build/run-001 --operation section-readiness --filter pkg-bufio-split
```

Each section reports separate facts: coverage counts by status (drafted, reviewed, complete and so on), claims by status (`verified` is the author's recorded status, not review), findings by status, diagnostics by disposition, and pending reference events. `acceptance` is always `not-recorded`; there is no section approval before ED5. There is no score and no ready flag.

Blockers use the existing release rules: coverage rows not `complete` or `excluded`, claims not `verified`, open findings other than notes, blocking diagnostics, stale baseline entries, and each pending reference target. Each blocker carries an ID you can act on: an API declaration ID, a claim or finding ID, a diagnostic fingerprint or a reference target. A section lists at most 20 blockers with the full `count` and a `truncated` flag. Across sections, unattributed rows and book-level facts, the blocker total equals what release mode reports.

Attribution and its limits:

- A row attaches to the **nearest enclosing section** of the anchor it names. Parents do not include their subsections; use `parent_section` to roll up. Section identity is the anchor; sections without an ID are `local`, and duplicate section anchors are `ambiguous`.
- Rows naming a missing, duplicate, catalog-only or out-of-section anchor are listed under `unattributed` with the reason, never dropped.
- Unplanned and excluded coverage, diagnostics without an anchor, stale baseline entries and examples are book-level. Examples have no section attribution (`attribution: "unsupported"`), and rendered PDF evidence is reported only as the receipt's book-level quality `stages`, never copied into sections.
- Coverage joins only when its recorded document fingerprint matches the snapshot; otherwise the source is `inconsistent` and nothing is joined. Claims, findings and diagnostics are bound to the snapshot by the receipt.
- A report that was not recorded is `not-run`; editorial registries keep their own states (`unavailable`, `policy-off`, `not-configured`). Stale or incomplete evidence withholds every section fact.

### Resuming work from the report (for agents)

1. Run `section-readiness` with `--filter SECTION_ANCHOR` for the section you are working on and read `blockers`.
2. Open each blocker through the existing operation for its kind: `coverage-search --filter ID`, `editorial-registry`, `diagnostics`, or `references --filter TARGET`.
3. Fix the source or registry in your editor, then rerun the trusted evidence plan to seal a new run.
4. Run `section-readiness` again on the new receipt and confirm the blocker is gone. Blockers never disappear because a status was changed without evidence; claim and coverage states are what the author recorded.

## Analyze concepts and API coverage

```bash
bibliomatics concepts --document build/document.json \
  --registry metadata/concepts.json --report build/concepts.json --dot build/concepts.dot --release

bibliomatics inventory --go-package io --go-package strings --output build/inventory.json
bibliomatics inventory --input build/inventory.json
bibliomatics coverage --inventory build/inventory.json --plan metadata/coverage-plan.json \
  --document build/document.json --report build/coverage.json --release
```

The generic inventory command validates any conforming language-neutral inventory and emits declaration fingerprints. The Go provider generates a bounded inventory of explicitly selected standard-library packages using the installed Go toolchain. Coverage release mode requires every item complete or reviewed-excluded. See [concept graphs](../concepts.md) and [inventory contracts](../inventory.md).

## Index and summarize

```bash
bibliomatics index --input build/document.json \
  --concepts metadata/concepts.json --subjects metadata/subjects.json \
  --coverage build/coverage.json --json build/indexes.json \
  --adoc build/indexes.adoc

bibliomatics quality --build-dir build \
  --json build/quality.json --html build/quality.html
```

Coverage is optional for indexing; if supplied it must be the reconciliation report for the same document snapshot. Unbound quality reports describe supplied artifacts; a missing report is not-run. The unbound summary is not an enforcement gate. Bound quality mode rejects stale, failed and incomplete receipts but does not approve publication. See [quality reports](../quality.md).

## Render and compare

```bash
bibliomatics render-cache --root . \
  --input book/chapter.adoc --input book/style \
  --output build/chapter.pdf --identity 'renderer=v1;fonts=v1' \
  -- renderer book/chapter.adoc -o '{output}'

bibliomatics pdf-verify --input build/chapter.pdf --manifest metadata/pdf-checks.json \
  --report build/pdf-light.json

bibliomatics pdf-compare --mode edition --reference build/light.pdf --candidate build/dark.pdf \
  --report build/edition-comparison.json

bibliomatics pdf-compare --mode bytes --reference build/first.pdf --candidate build/second.pdf \
  --report build/reproducibility.json

bibliomatics visual --reference approved.pdf --candidate build/chapter.pdf \
  --dpi 96 --channel-threshold 0 --allowed-changed-fraction 0 \
  --report build/visual-light.json
```

For trusted multi-output batch plans, use `render-cache --plan PATH --workers N` (default one worker) and repeated `--class-limit NAME=N` to override a declared resource class limit; see [batch plans](../guides/rendering.md#trusted-batch-plans-candidate) for dependencies in any order, resource classes, memory-aware admission and aborts, process ownership and stable `{port}` allocation. The batch emits stage-status JSON (status, class, port, admission wait, process group and stopped processes per stage), not verification evidence.

`visual` compares page ranges (`--method ranges`, the default: 32 pages at a time as uncompressed PPM, compared byte by byte) or the whole document as PNG (`--method legacy`); both give the same report. `--workers N` (default 2) compares that many ranges at once, a second or later range only at or below `--memory-admit-at normal|warning` host memory pressure, never at critical pressure, and one at a time without a pressure signal; ranges are reported in page order, so the report equals a sequential one. `--reference-cache DIR` keeps the reference's page raster digests, so pages the candidate reproduces need no reference raster. `visual`, `pdf-compare` and `pdf-verify` accept `--receipts DIR`: a result is stored under a key of the check, its parameters, every input PDF's SHA-256, the executable's SHA-256 and the Poppler and qpdf versions, and reused only when that key is equal; `--fresh` runs the check anyway and stores the new result. `pdf-compare --reference-cache DIR` reuses the reference's edition snapshot. For development only, `visual --pages` (a list such as `5-12,40`, or the JSON that `units pages` writes) compares just those pages; the report's `scope` is then `targeted`, with `checked_pages` and `unchecked_pages`, and never counts as release or approval evidence. See the [verification performance design](../architecture/verification-performance-design.md).

Use repeated `--optional-input PATH` to fingerprint absent or present optional files. Here `renderer` is a placeholder for your actual trusted rendering executable. Declare all relevant inputs and an accurate toolchain identity; `--force` bypasses the cache. Visual comparison requires Poppler's `pdftoppm`. See [rendering](../rendering.md) and [PDF preflight](../pdf-verification.md).

### Render several appearances from one layout

```bash
bibliomatics appearances check --config appearances.json --report build/appearances-contract.json
bibliomatics appearances render --config appearances.json --manifest build/appearances.json
bibliomatics appearances verify --config appearances.json --manifest build/appearances.json --release
```

`check` runs the static appearance contract without a browser and exits 0 when every appearance can be derived from the primary layout, 1 when at least one must be rendered separately (the report says which and why) and 2 on a usage or input error. `render` lays the primary appearance out once, prints every derivable appearance from that layout, renders refused appearances separately unless `--no-fallback` is given, runs the production gates (up to `--gate-workers N` at once, default 2, a second or later gate only at or below `--memory-admit-at normal|warning` host memory pressure) and writes the manifest. It exits 0 when every appearance was produced and every gate passed, 1 otherwise, and 2 on a usage or configuration error. `--release` refuses the draft-untagged mode. `verify` re-checks a manifest without rendering, for example after a render-cache hit: every output must exist with its recorded SHA-256 and size, every gate must have passed (a `not-run` preflight is accepted only when no preflight manifest is configured), every derived output needs a passed edition comparison, and the manifest must name the current configuration, renderer and embedded hook and loader. It exits 0 when everything matches, 1 with findings otherwise and 2 on a usage error; `--release` also refuses a draft manifest. See [several appearances from one layout](../guides/rendering.md#several-appearances-from-one-layout-preview) for the configuration, gates and limits.

### Check an edition for incremental layout units

```bash
bibliomatics units check --config units.json --report build/units-contract.json
```

`check` runs the static contract for [incremental layout units](../architecture/incremental-units-design.md) on a converted edition, without a browser: part boundaries and the print index must be forced recto breaks, page-number generated content must use declared forms, the folio must be one continuous decimal margin box on every page, running strings and body counters must be declared, index occurrence anchors must be section-local, and every fragment link must reach a non-void element. It exits 0 when the edition can be built from units, 1 when it cannot (the report lists every refusal and the planned units) and 2 on a usage or input error. `render` and `verify` are a research preview on the renderer driver, not yet accepted; see the rendering guide. For development, `units pages --manifest NEW [--previous LAST] [--appearance NAME] [--out PATH]` lists the output pages whose raster can differ from the last fully verified build (every page when there is no previous build), as input for `visual --pages`. See [incremental layout units](../guides/rendering.md#incremental-layout-units-contract-preview).

### Review one entry across reading themes

`pdf-review` combines the mechanical checks a reviewer repeats for one entry rendered in several themes. It produces one advisory JSON report:

```bash
bibliomatics pdf-review --manifest build/review/chapter.json --report build/review/chapter-review.json
```

```json
{
  "schema_version": 1,
  "themes": [{"name": "light", "pdf": "build/chapter-light.pdf"}, {"name": "dark", "pdf": "build/chapter-dark.pdf"}],
  "links": true,
  "raw_id_pattern": "\\b(?:sec|fig|listing)-[a-z0-9-]+\\b",
  "raw_id_allow": [],
  "expected_text": ["Read-only", "io.Reader"],
  "print_index": {"first_numbered_page": 1, "first_label": 1, "entries": [{"page": 9, "term": "Reader", "destinations": ["sec-reader"]}]}
}
```

| Check | When it runs | What it reports |
| --- | --- | --- |
| Parity (`parity`) | always | For each theme after the first: page count, page sizes, named destinations, and extracted text on each page compared with the first theme. Only colors should differ. |
| Links (`links`) | `links: true` | Internal links whose destination does not resolve; counts of resolved internal and external links; external links grouped by host in `external_hosts`. |
| Raw IDs (`raw-ids`) | `raw_id_pattern` | Anchor-shaped IDs leaking into extracted text, once per page. An ID broken at a line-end hyphen is still found. Exact matches listed in `raw_id_allow` are ignored. |
| Expected text (`expected-text`) | `expected_text` | Terms that do not appear anywhere in the entry. A term may break across lines at a space, after a hyphen (`Read-` / `only`), at a soft hyphenation break inside a word, or after `.` or `/`. |
| Print index (`print-index`) | `print_index` | Index rows whose printed page labels differ from their destinations, in the [`pdf-verify` print-index format](../pdf-verification.md). |

Set `"destination_mode": "source-anchor"` when the renderer writes a per-render file name into destination names (Vivliostyle's `viv-id-` names do this). Parity then compares destinations by the source anchor each name encodes. Set `"tolerate_long_names": true` to accept Poppler's over-length name warning, as in `pdf-verify`.

Every content check runs on every theme. A finding that appears identically in several themes is reported once, listing those themes. A defect in only one theme names only that theme, and usually also appears as a `parity` difference on the same page.

Each check's `state` is `checked` or `not-configured`, so an unconfigured check is never reported as passing. `passed` is true only when there are no findings.

The command exits 0 with findings (advisory) unless `--gate` is given, when findings exit 1. Unreadable inputs and tool failures always exit nonzero. It reads the PDFs, never modifies them (their digests are compared before and after), and works offline. It needs Poppler and qpdf.

Limits: it uses text extraction only, so it makes no judgment of visual quality, color or layout. Text split across a page break is not matched. Index rows must be listed explicitly. Reconciling navigation labels with the references projection, inventory chips derived from coverage, and figure contact sheets are not implemented yet.

## Audit a prepared checkout

```bash
bibliomatics audit --root /path/to/disposable-copy \
  --entry book/book.adoc --image YOUR_LOCAL_PARSER_IMAGE \
  --attribute edition=light
```

Requires a POSIX host with Docker and a locally available trusted Ruby/Asciidoctor image. The audit mounts the book read-only, disables networking and does not pull an image or execute book example commands. Use [audit guidance](../legacy-audit.md) before operating on private books.

## Exit status and reporting

| Status | Meaning |
| --- | --- |
| 0 | Command completed successfully under its own contract. A quality summary may still contain failed or missing stages; bound mode requires current evidence. |
| 1 | Blocking findings, a failed comparison, or an execution/data error (depending on command). |
| 2 | Invalid CLI usage; for audit, also parser or execution failure. |

Do not use a report's mere existence as a success condition. Check the command's exit status, preserve diagnostics, use a fresh report directory, and inspect report content. A successful cache hit does not certify rendering correctness, and a successful example execution is not proof of the prose surrounding it.

## Verification evidence

Use `bibliomatics evidence run --root . --plan verification.json --run-dir build/run-001` and `bibliomatics evidence verify` with the same options. See [evidence integrity](../evidence.md) for the trusted command and snapshot contract.

## Read-only inspection

Use `bibliomatics inspect --plan verification.json --run-dir build/run-001 --limit 50` to list section metadata from the sealed `document.json`. Use the returned `evidence.receipt_sha256` as `--snapshot` and `next_offset` as `--offset` to continue. A stale or incomplete receipt returns no section data and exit 1. This does not parse or render the manuscript. See [application services](../services.md).

The default operation remains `sections`. Other inspection operations use the same fixed evidence plan and run:

```bash
bibliomatics inspect --plan verification.json --run-dir build/run-001 --operation overview
bibliomatics inspect --plan verification.json --run-dir build/run-001 --operation section \
  --snapshot RECEIPT_DIGEST --node-index 2
bibliomatics inspect --plan verification.json --run-dir build/run-001 --operation search --query error
bibliomatics inspect --plan verification.json --run-dir build/run-001 --operation coverage --filter unplanned
```

Additional operations: `diagnostics` (disposition), `concepts` (concept ID), `concept-edges` (incident concept ID), `dependencies` (required or missing_optional) and `editorial` (claims or findings rule). Use a returned cursor for continuation; do not combine it with section offsets. Section metadata allows 1–100 rows and other pages allow 1–50. Content/search cursors are under data.next_cursor. All text is untrusted; no query runs the parser or reads an arbitrary manuscript file.

Use `--edition LABEL` to require the expected receipt edition. The `concept-layers` and `concept-findings` operations inspect graph layers and recorded findings. `editorial-registry` reads the sealed projection from `check --editorial-report PATH`; include that artifact in the trusted evidence plan. `readiness` lists blockers from the current quality report but never grants approval or certifies full release scope.

Use `check --dependency-report PATH` to record the entry dependency graph during verification. Include the report as `dependency-graph.json` in the sealed run. `inspect --operation dependency-impact --filter chapters/example.adoc` matches the label against that graph (not the filesystem). `inspect --envelope` emits the common versioned service envelope instead of the legacy projection. No changed-file query executes a parser or checks arbitrary files.

Use `--operation evidence` or `--operation quality` for read-only inspection of bound evidence and quality results. For a runnable first sealed run, see the [inspection quickstart](../inspection-quickstart.md).

## Local browser workbench (development preview)

`bibliomatics serve --root . --plan verification.json --run-dir build/run-001 --edition light --allow all-read` starts a loopback-only read-only Studio session. Open the private URL printed by the command. See [Studio](../studio.md) for security and usage.

G1 verified read-only operations: `inspect --operation section-reference --snapshot RECEIPT_SHA256 --filter ANCHOR`; `inspect --operation pdf-index --filter light`; `inspect --operation pdf-destinations --filter dark`; `inspect --operation pdf-comparison`. Supply the usual root, plan, run directory and expected edition. See [Studio](../studio.md) for recorded PDF conventions and limits.

Additional G1 read-only operations: `inspect --operation dependency-edges --filter book.adoc`, `inspect --operation coverage-search --filter errors.New`, and `inspect --operation pdf-preview --filter both --snapshot RECEIPT_SHA256 --node-index 2`. The last command emits base64-encoded sealed raster data, not PDF bytes. Prefer Studio for visual review. Each command also requires the usual operator-bound plan/run options.

## Controlled parser jobs (Linux operator verified preview)

See [operator jobs](../operator-jobs.md) for explicit image/root/allowlist binding, initialization, foreground execution, idempotent replay, result inspection and conservative recovery. This is separate from `inspect`, `evidence run`, and the read-only MCP and Studio interfaces.

## Optional database operator builds

This reference describes the default binary and its generated catalog. The separately built [SQLite jobs-only preview](../../storage/sqlite/CLI-PREVIEW.md) shares the foreground handler but adds explicit `--state-provider sqlite`; that flag is intentionally absent from the default catalog. PostgreSQL has accepted internal local-owner integration and the [separate jobs-only executable](../../storage/postgres/CLI-PREVIEW.md). See [provider status](../persistence-roadmap.md). Runtime `--backend` does not select persistence. No default driver dependency, implicit fallback or supported migration.


### Native knowledge graph preview (K6 candidate)

Use `inspect --operation knowledge-overview` with the usual trusted plan/run binding. Copy the receipt SHA-256 and graph digest from the result into `--snapshot` and `--graph-digest` for `knowledge-nodes`, `knowledge-neighborhood` or `knowledge-impact`. Nodes accept `--offset` and `--limit`; neighborhood requires `--start-kind`, `--start-key`, `--direction`, with `--start-namespace` for entry-scoped identities and optional `--predicate`, `--max-edges`, `--max-hops`, `--max-bytes` and `--limit`. Impact uses `--filter` for one canonical dependency label. These are read-only, bounded projections. No historical snapshot comparison, complete semantic graph or release approval is implied. See [knowledge graph roadmap](../knowledge-graph-roadmap.md).

The supplemental `inspect --operation knowledge-coverage` candidate uses the same base graph/receipt identities and `--offset`/`--limit` (max 64) to return recorded API declaration dispositions and anchor relationships. Its separate overlay digest is not valid for base-graph traversal. Coverage is not verification or release approval. Acceptance pending.

The supplemental `knowledge-editorial` operation uses the same receipt/base digest and bounded page arguments. Registry availability, record identity and recorded status are explicit. An unresolved anchor is only unresolved in the selected entry. The overlay does not authenticate a claim or approval. Acceptance pending; neither supplement has new MCP tools yet.

G2 candidate: `serve --job-binding /absolute/private/binding.json --allow-jobs supervise` opts into a single existing Linux Docker parser job owner in addition to the usual inspection binding. See [Studio job supervision](../studio.md). Without both flags no execution owner is opened. The job credential is separate and must be kept private. Browser and lifecycle acceptance pending.

Native `inspect --operation knowledge-atlas --snapshot RECEIPT_SHA256 --graph-digest GRAPH_SHA256` uses fixed projection limits (32 nodes, 128 edges; no explicit --limit) and selects connected concepts before isolated ones. Add `--start-kind concept --start-key ID` to project the nearest prerequisite neighborhood of one recorded concept; the result names it in `focus`, and an unknown concept is rejected. The A3 rehearsal adds actual CLI checks for Atlas and coverage overlay parity on the public sealed fixture. Acceptance pending for the CLI correction.


For staged manuscripts, `check` reads the optional `planned_destinations` configuration; `parse --planned-destinations PATH` attaches the same declared entry-local plan to the semantic snapshot. See [configuration](configuration.md#planned-destinations). Unknown targets remain hard failures and `check --release` rejects pending references.
