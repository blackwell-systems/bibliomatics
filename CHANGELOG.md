# Changelog

## Unreleased — 0.1.0 candidate

- Fix for #51 role-derived appearances: the driver now rewrites role sentinels in the viewer's style rules as well as in inline styles, so list markers and other pseudo-element paint print the appearance's color, and the residue check reads style rules and the computed paint of `::marker`, `::before`, `::after` and `::first-letter` (e8b1db3). As a fail-closed safeguard, `appearances render` scans every role-derived PDF for printed sentinel colors and refuses a leaking appearance, recorded as the `sentinel_scan` gate that `appearances verify` requires and repeats (cbf8c73). `units render` with appearances runs the same scan on every assembled output and `units verify` repeats it (f3fecca). A residue refusal names the remaining sentinel values (2573e6c).
- Documentation: the README, roadmap, documentation indexes, configuration reference and installation requirements now cover the rendering previews (`render-cache --plan`, `appearances`, the renderer driver and `units`), their requirements, known limits and status.
- Fix: `render-cache` no longer creates `.bibliomatics-render-locks/` at the workspace root, which broke consumers that require a clean worktree before proofs. A standalone render now keeps its persistent output lock as `<output>.cache.lock` beside the output's `.cache.json`; a batch still locks the root directory itself without creating a file. An existing legacy directory is honored (its output lock is also taken, never created), so older and newer writers still exclude each other; remove it once no older writer can run. Cache keys and metadata are unchanged. Other platforms keep the transient workspace marker. See [rendering](docs/guides/rendering.md#trusted-batch-plans-candidate).
- Preview for #51: `bibliomatics appearances check|render|verify` renders several appearances of one edition (for example color-only reading themes) from one layout. `check` runs the static appearance contract in standard-library Go and refuses anything it does not understand; `render` preloads an embedded, digest-pinned hook into a supported Vivliostyle CLI (11.6.1 only), prints every derivable appearance from one layout with in-browser geometry, residue and image gates, renders refused appearances separately (or fails with `--no-fallback`), runs `pdf-verify` and edition comparison against the primary output and writes a manifest. `verify` re-checks a manifest (output digests, gates, configuration, renderer and hook identity) without rendering, failing closed. One lane by default; a labeled draft-untagged mode is refused by `--release`. Opt-in research preview: `renderer.driver: "driver"` renders every appearance separately with the unmodified Vivliostyle viewer driven by `bibliomatics` (internal/driver: Chrome over the DevTools pipe, Go post-processing), falling back to the CLI for anything but viewer 2.47.2 on Chrome for Testing 152.0.7977.75 or 159.0.8154.112. With the driver, `derive: "roles"` lays out once with a sentinel palette and derives every appearance by paint role (scoped custom properties, text-stroke and shadow colors, `color-mix()`, `color-scheme`, numeric paint properties and colliding palettes). See [several appearances from one layout](docs/guides/rendering.md#several-appearances-from-one-layout-preview). The hook rewrites AGPL-3.0 CLI code in memory; that needs a licensing review before any release that includes it.
- Preparation for PL3 incremental layout units (#51): `bibliomatics units check` runs the static unit contract on a converted edition without a browser (part boundaries and the isolated print index as forced recto breaks under an evaluated cascade, declared page-reference forms, one continuous decimal folio and no page-label resets or unnumbered blanks, declared running strings and body counters, section-local index anchors, resolvable non-void link targets) and reports the planned units. Research preview: `units render` builds the edition from units on the renderer driver (each unit as a single document, reconciled page numbers, merged structure tree, overlaid folio sheet) and `units verify` re-checks its manifest; the manifest gives the reasons each unit rendered again against the last passing build (`units-state.json` in the cache) and lists any unexplained render. One browser renders the units in concurrent tabs from one server, both started only when a unit must render; the manifest records peak tabs and the browser's sampled memory. Cache entries are named by document digest and pruned to the last passing build; the folio sheet renders in cached 128-page chunks alongside the first reconciliation round. An unchanged edition reuses the last passing output and manifest without rendering or assembling. The contract accepts folios suppressed (`content: none`) on `:blank` and named pages: units render records, per page, whether the renderer generated the folio box and stamps folios only there. A bare `@page :first` rule may suppress margin boxes; units after the first restore them on their own first page. Running strings may declare several setter selectors and `book_counters` run across the edition; their values at each unit boundary are computed statically from the converted edition and set on the unit. The print index may start after a page break (either side); units render renders it for its actual start side. With an `appearances` section, units render lays each unit out once under the PL4 role sentinels and prints it once per appearance (a multi-output cache entry bound to the appearance set), then assembles every appearance from its own prints. Not accepted for real editions. The bundled print-index extension gains `:tbk-index-anchors: section` for edit-stable anchors named `tbk-ix-<section id>-<k>`; the default is unchanged. See [incremental layout units](docs/guides/rendering.md#incremental-layout-units-contract-preview).
- #49 plan scheduling for `render-cache --plan`: dependencies in any order with cycle, unknown and self refusal; resource classes with per-class limits (`classes`, `--class-limit NAME=N`) under the existing `--workers` total; memory-aware admission for memory-sensitive classes (macOS `kern.memorystatus_vm_pressure_level`, Linux pressure stall information or `MemAvailable`) with a bounded wait, fail-closed on an unavailable signal, and optional aborts after sustained pressure at a configurable `abort_level` (warning or critical; new `aborted` status); SIGTERM then SIGKILL to each stage's process group, stopping group members left behind, every descendant recorded while the stage ran (sampled about once a second with its start time, so detached browsers are stopped on macOS too and reused PIDs are never signalled) and, on Linux as a child subreaper, detached orphans; stable per-output `{port}` allocation from a declared range. The report adds class, port, `admission_wait_ms`, `process_group`, `group_stopped`, `orphans_stopped`, `descendants_recorded`, `descendants_stopped`, `survivors` and `process_ownership`. Existing plans keep their cache keys. See [batch plans](docs/guides/rendering.md#trusted-batch-plans-candidate).
- Candidate #49: optional trusted render-cache batch plans, dependency-ordered shared artifacts, a bounded continuous worker pool (a ready stage starts whenever a worker is free), per-stage timing and fingerprint-based restart; full consumer and release verification remain separate.
- Add a manually dispatched [NP0 parser profile](examples/parsing/README.md) for #52: stage timing of the existing Asciidoctor conversion, extraction and `bibliomatics parse` path on the PL0 fixture and include-heavy variants, with container overhead, process-reuse baselines and variant equivalence checks. No measurements are recorded yet; production parsing is unchanged.
- Add opt-in parse snapshot reuse for #49 P1: `parse`, `dependencies` and `check` accept `--snapshot-cache DIR` with an explicit `--snapshot-policy parse-on-miss|require`. A stored snapshot is reused only when the root, entry, ordered attributes, resolved parser image ID, extractor, toolkit build and every consumed, missing and image input are unchanged; otherwise it is reparsed or refused. `check` then requires `--report` and records each snapshot used in a `snapshots` report field. Default behavior and reports are unchanged, and `check` rejects reuse with `--release`, `--baseline`, `--write-baseline` or a configured baseline. See [reusing parse snapshots](docs/architecture/parser-validation.md#reuse-parse-snapshots).
- Add a manually dispatched [NP0 parser profile](examples/parsing/README.md) for #52: stage timing of the existing Asciidoctor conversion, extraction and `bibliomatics parse` path on the PL0 fixture and include-heavy variants, with container overhead, process-reuse baselines and variant equivalence checks. Measured through 2,000 nominal pages (see its README); production parsing is unchanged.
- Add an opt-in [PL0 synthetic pagination benchmark](examples/pagination/README.md) with per-stage timing, process-tree sampling, print-index verification and repeated edition comparisons. Production rendering and acceptance remain unchanged.
- Extend the pagination research harness (#51):
  - progress markers timed on arrival and whole-tree CPU on Linux;
  - spine partitioning by part or chapter, with carried running strings;
  - two-pass and spliced recto-blank reconciliation;
  - independent unit timing, and assembly of units into one PDF;
  - logical-anchor and blank-page raster comparison against the monolithic control;
  - a 48-chapter fixture shape;
  - an unnumbered-blank design option;
  - DevTools CPU profiling;
  - a research-only, digest-checked `offset-walk` renderer patch, with a property test and an exact-equivalence experiment.

  [Measurements](examples/pagination/results/partition/README.md) are recorded. Production rendering, pins and the core are unchanged.

- Revise the README from adoption experience: lead with content-bound claim and review freshness, group the question table by stage, put the build-from-source quickstart before the post-release install options, split claims and reviews into their own adoption step (with dry runs and the revision format), add a section on writers and independent verifiers, and list freshness scope and large-registry access under known limits. Clarify in the configuration reference that `example_scope: directory` covers only files directly in an example's directories.
- Reorganize the README around user questions: a question-to-command table, requirements, a five-step quickstart (including `doctor` and the Studio helper), staged adoption, one consolidated "what a passing result means" section and known limits. Move the publication-engineering rationale, principles and diagrams to [docs/concepts/publication-engineering.md](docs/concepts/publication-engineering.md).

- From consumer evaluation:
  - add `example_scope: "tree"`, so nested example fixtures such as `testdata/` are dependencies;
  - skip hidden files such as `.DS_Store` in directory and tree scope unless they are registered;
  - require test links to name a Go `Test`, `Benchmark`, `Fuzz` or `Example` function;
  - document listing every generator input, binding against one canonical snapshot from a clean checkout, and the attribute limit.
- Reject a malformed `claims promote/bind --revision` up front, naming the expected commit-ID format, and document that registries have no toolkit size limit, and how to fetch registries over 1 MiB remotely (#46).
- Bind verified claims to the content they were verified against. `claims promote --document` and `claims bind` (once, at a named revision, for existing claims) record a section fingerprint and a dependency digest; `claims reopen` removes it. `claims status` reports pending, unbound, fresh, stale, unknown or missing, and staleness never fails `check`. Claims may link Go tests as `"tests": ["dir:TestName"]`: `check` reports a renamed or deleted test under the `claims` rule, and a linked test's package is part of the binding (#15, #41).
- Extend review freshness to section dependencies. Figures resolve through optional `derived_assets` rules to their generator inputs, covering every theme variant from a clean checkout. Included code resolves to its registered example (sources, stdout and, with `example_scope: directory`, tests). `reviews fingerprint` records them, `reviews status` checks them, and `reviews dependencies` shows the mapping. Unresolvable files are reported and never treated as fresh (#15).
- Document every new editorial and review feature beyond the CLI reference. The README question table now covers registry checks, claim transitions, review freshness, section readiness, `lint` and `pdf-review`. A new editorial records guide covers claims, findings, reviews and lint; the PDF guide gains a multi-theme review section; and the MCP README describes review state in section readiness.
- Add `lint`: an advisory, Docker-free report of inline AsciiDoc that Asciidoctor silently rewrites in technical text. It covers arrows, ellipses, double hyphens, character references, symbols, apostrophes, superscript, subscript and emphasis markup inside code spans, backticks that fail to close a code span, and optionally double hyphens in prose. It simulates Asciidoctor's substitution order, honours passthroughs and escapes, and is checked against Asciidoctor 2.0.23 output (#39).
- Join recorded review state into section readiness, Studio and MCP from a sealed `reviews.json` report bound to the snapshot by document fingerprint. Each section gets its review state per role, and the book gets review counts plus reopened and carried-forward findings. These are facts only, with no blockers and no acceptance; the public acceptance example demonstrates a fresh and a stale review (#15).
- Add ED5 review records: an optional `reviews` registry binding each review (role, method, evidence, observed findings) to exact section content through a versioned section fingerprint and shown-file digests; `reviews fingerprint` emits the digests, `reviews status` reports fresh, stale, unknown or missing per section and reopened or carried-forward findings, and `check` and `document --reviews` validate the registry. Records are not acceptance or approval (#15).
- Add `pdf-review`: one advisory report for one entry rendered in several reading themes, covering theme parity, unresolved internal links with external hosts, leaked anchor-shaped IDs, expected text that tolerates line breaks and hyphenation, and print-index pages. Findings are merged across themes, unconfigured checks say so, and `--gate` makes findings fail (#33).
- Add `claims promote` and `claims reopen`: record the author's claim status transitions by editing only the named rows (status and `verified_against` together), preserving every other byte of the registry, refusing the whole request on unknown IDs, wrong statuses or rows that would fail `check`, and writing atomically; `--dry-run` prints the per-row diff (#32).
- Add `document --claims` and `--findings`: the Docker-free document check now applies the same claim and finding integrity rules as `check`, through one shared rule function, so a verified claim without `verified_against` fails before a full `check`. `--registry` is unchanged (#32).
- Add Section readiness and Cross-references captures of the author's manuscript to the README gallery, with permission and provenance, and say "1 event" rather than "1 events" in Studio counts and reference blockers.
- Add ED6 views of the editorial projections: Studio Cross-references and Section readiness views with blocker drill-downs, and read-only MCP tools `get_references` and `get_section_readiness` over the same service operations, covered by browser acceptance and CLI checks (#16).
- Add ED2 section readiness: `inspect --operation section-readiness` joins coverage, claims, findings, diagnostics and pending references onto sections with separate facts, existing-release-rule blockers with actionable IDs, unattributed rows with reasons and book-level facts; no score or inferred approval (#12).
- Add release distribution: GoReleaser archives, `.deb`/`.rpm` packages, a Homebrew cask and Scoop manifest, an install script, and `ghcr.io` parser and CLI images, all built only after the verification suites pass, with every distributed binary checked byte for byte against the verified build.
- Select connected concepts first in the bounded Knowledge Atlas and allow focusing it on any recorded concept, so large concept registries show their relationships (#26).
- Render Studio editorial registry claims and findings as individual fields with neutral status chips and a locate-section action instead of raw JSON, and exercise them in the public fixture (#27).
- Print the findings that make `parse` fail, such as an unresolved cross-reference, instead of exiting silently (#21).
- Limit planned destinations per entry rather than across a whole plan, with errors that name the limit, entry and value (#22).
- Allow explicit per-page `replacement_character_exemptions` for intentional U+FFFD in `pdf-verify` (#23).
- Add opt-in `"listing": {"scope": "tagged"}` to measure tagged example regions before prose includes them (#24).
- Accept intentionally blank pages in `pdf-verify` and edition comparison: Poppler's exact `no word list` line is tolerated only when explained by pages without words, and counted in `empty_page_diagnostics` (#20).
- Allow `+` in generated glossary, subject and API index text, such as `U+0041` or `C++`, by encoding it inside the AsciiDoc passthrough (#19).
- Report concept IDs dropped by unquoted multi-ID markers such as `[booktool-defines=alpha,beta]`, in draft and release mode, and document quoted multi-ID values (#18).
- Add ED1b planned-target ownership: destination plan schema 2 accepts optional opaque owner labels (for example destination chapters), recorded in snapshots as `planned_owners`. `references` reports each declared owner, groups referenced pending targets by owner, and selects by `--owner` or `--unassigned`; comparisons report owner changes without hiding reference transitions. Plans and snapshots without owners are unchanged.
- Refresh the Studio design without adding dependencies: navy and copper tokens from the logo, an inline themed brand mark, a coloured evidence badge (stale and failed evidence are now visually distinct from current) and alert edges on stale findings, status chips, readable field labels and formatted parser identity, denser field grids, a scrolling view strip on narrow screens that keeps the current view visible, and a wider content area. Recorded and verified registry states stay neutral because they are not review or approval; light-mode text meets 4.5:1 contrast. The Knowledge Atlas uses the warning colour only for nonzero counts, and Constellation orbits no longer overlap the title or footer.
- Add ED1 cross-reference obligations: a `references` command and receipt-bound `inspect --operation references` projection that classify parser reference events per target (resolved, pending, unresolved, interdocument, unclassified), name enclosing sections, list unused planned declarations and compare against an earlier report by stable target key (#11). Record the editorial engineering audit, ED1 and ED2 contracts and the maintainer's decisions: ED0 to ED7 naming, a dedicated `references` command, and informational unused declarations (#10).
- Tolerate Poppler's over-length name token warning behind `tolerate_long_names`, and allow explicit per-page `text_bounds_exemptions` for intentional bleed (#8).
- Strengthen the README: a trimmed logo with the Blackwell Systems, Go standard library and license badges below it (release rehearsal and pre-release badges removed), the project's origin with a link to the background article, question rows for `references` and claim verification, the limits of automated review, a fit note for short works and the `tolerate_long_names` limit. Add an authoring-pressure-to-mechanism table to the publication engineering concepts page.
- Extend PDF print-index verification with opt-in labelled/wrapped rows, source-anchor destination resolution and ascending page labels (#8).
- Add explicit Docker host diagnosis and an opt-in synthetic direct-parser scratch mount probe (#8).

- Stop document-dependent validation when a required parser snapshot is unavailable, retain the blocking root cause, and prevent partial baseline or dependency outputs (#5).
- Support explicit Docker-visible direct-parser scratch storage via `BIBLIOMATICS_PARSER_TMPDIR`, preserving private per-invocation cleanup and read-only mounts (#6).

- Accept shared flag metadata, hierarchical help, generated full reference and Bash/Zsh/Fish/PowerShell 7 completion without adding root dependencies.
- Add the local Hugo documentation preview, runnable concept/API/multi-language tutorials and top-level documentation self-verification; no website deployment or automatic editorial approval.
- Accept optional SQLite jobs-only executable with explicit provider selection, dedicated ext4 Docker headroom and exact replay; dependency/distribution review pending.
- Accept PostgreSQL TLS, restricted roles, native transaction-boundary connection termination and internal persistent local-owner manager. Active-parser disconnect recovery and separate PostgreSQL executable remain blocked candidates.

- Add a native standard-library command registry and deterministic JSON/Markdown command catalog, preserving existing handlers and authority checks.

- Verify experimental SQLite-backed durable manager integration with restricted Docker and rootless Podman parser execution, replay and receipt parity, plus actual database exhaustion recovery. Subsequent dedicated ext4 Docker capacity checks and separate explicit SQLite executable are accepted experimentally; broader accounting/distribution remain gated.

- Add an experimental, optional SQLite storage-only module with native conditional transactions, process-death tests and canonical generation metadata checks. Initial storage-only milestone; subsequently integrated. No dependency added to the root module.

- Extracted private host-local scratch and durable-owner query boundaries; added conditional exact-generation commits, explicit uncertainty classification and persistence conformance checks. Existing filesystem formats and execution authority remain unchanged.

- Extracted private immutable artifact storage I/O; preserve exact job-bound result bytes, no-overwrite semantics, staging recovery and artifact-before-success ordering.

- Extracted private filesystem state-generation I/O with canonical byte, revision, exact replay, and crash-boundary regression coverage. Existing state format and owner-lock semantics remain unchanged.

- Coordinated Bibliomatics name migration: repository, Go modules, CLI and optional MCP binary names, packaging and branding.
- Verified restricted Linux foreground operator jobs with Docker (default) or explicit rootless Podman, durable filesystem-backed state, exact replay, immutable parser results, cancellation and fail-closed recovery.
- Internal two-slot runtime, bounded job-store filesystem, supervisor and combined resource-envelope acceptance; public multi-slot scheduling and whole-host containment remain outside scope.
- Accepted same-host Docker/Podman smoke comparison with authenticated image identity and matching input/document digests; no general performance claim.
- Pluggable persistence roadmap: extract state, artifact and scratch boundaries before optional database/object-store adapters; external providers are evaluated and accepted only at documented experimental scopes.

- G1 candidate: receipt-bound section-reference resolution shared by CLI, MCP and Studio; interactive directed concept relationship navigation and editorial/API anchor drill-down.

- Candidate local read-only Studio workbench, embedded in the native CLI with loopback session authorization and shared inspection queries.

- Shared read-only application service with fixed operator binding, capability gates, receipt-bound pagination, bounded document/report queries and typed error/envelope contracts. Added CLI inspection for overview, sections, search, diagnostics, concepts, API coverage, dependency impact, editorial registry and readiness.
- A0 integrated acceptance and public onboarding, architecture and SDK decision documentation. MCP and Studio remain separate milestones.
- Candidate optional MCP stdio adapter using the official Go SDK; operator-bound read-only tools and resources, dependency lock, and interoperability tests. No accepted client support or release yet.

- Parser container CPU/memory/process/temporary-filesystem limits, bounded snapshots and diagnostics, bounded cross-document traversal and concept graph sizes, stricter source provenance and symlink include rejection.

- Run-scoped evidence plans, sealed artifact receipts, content freshness verification, and evidence-bound quality summaries; real publication mutation and cancellation regressions.

- Core-first MCP roadmap; shared native/Docker release verification and nonpublishing package rehearsal.
- Correct print-index term separator handling and explicitly report skipped example execution as incomplete.

- PDF edition comparisons for matching-pagination themes and strict repeat-build byte identity, with separate quality dashboard stages.

- Optional qpdf-backed internal link annotation resolution, ordered numeric print-index reconciliation with explicit column regions, and an opt-in converter destination sidecar.

- Include directive origin, selection and presence metadata; block-attributed inline events and unowned callback counts.
- PDF preflight for page count, named-destination pages, extracted-text expectations, word bounds, replacement characters and optional font policies; separate quality dashboard stages.

- Language-neutral inventory and coverage commands with declaration fingerprints, reviewed exclusions, snapshot-bound indexes and consistent quality reporting.
- Native installed Go standard-library export-data provider for explicit package selections.
- Shared concept graph engine, deterministic prerequisite layers, explicit definition/use locations and Graphviz DOT export.
- Nested AsciiDoc table document traversal and deferred inline owner resolution.

- Conventional interdocument anchor resolution, transitive reference dependencies, optional include provenance, structured dependency manifests and optional-input render-cache invalidation.

- Adopted Apache License 2.0 for the standalone toolkit; release artifacts include license files.

- Unified native Go CLI with zero third-party module dependencies.
- Strict, standard and compatibility policies, typed configuration, diagnostic fingerprints and explicit count-aware debt baselines.
- Parser-derived dependency discovery, concept prerequisites, claim/evidence records and editorial findings.
- Trusted command, Go, Python, Node.js and Cargo/Rust example adapters.
- Versioned semantic document model, embedded Asciidoctor extractor and native isolated parse command.
- Edition-specific consumed include paths, parser-registered anchors, inline conversion events and local inline reference validation.
- Canonical parser-backed check and dependency commands with local image inputs, effective listing checks and parser-native editorial block metadata. Removed redundant Go source parser and migrated the public quickstart.
- Curated glossary, subject, package and API indexes; inline paged-media print-index anchors and CSS page counters.
- JSON/HTML quality reports, content-addressed render cache and PDF raster comparison.
- Read-only isolated Docker audit and native binary release workflow.
- Verified native CI, real Asciidoctor integration, isolated Docker audits and the public synthetic quickstart.
- Public quickstart, CLI and architecture guides with a runnable synthetic book.

No stable release has been tagged. Complete inline/source provenance, additional inventory providers, additional publishing integrations and representative external adoption remain open. See [roadmap](ROADMAP.md).

### Experimental persistence consolidation

- Merge storage-only PostgreSQL, AWS SDK immutable-object/conditional-pointer transport contracts, and offline export/inert staging at their verified scopes. No default backend selector, active migration, live cloud acceptance or production distribution.

- Planned local cross-reference destinations: explicit entry-scoped declarations, pending reference diagnostics, strict release enforcement, graph projection and opt-in draft HTML treatment. No external dependencies.
