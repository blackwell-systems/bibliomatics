# Development handoff

## Verified checkpoint

- Native Go CLI, embedded Asciidoctor resources and isolated Docker audit are operational. [Native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932268) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932132) passed.
- The [public quickstart](docs/quickstart.md) is exercised by [CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47004608149), including expected failures, document parsing, index generation and quality reporting.
- The project is a standalone open-source toolkit licensed under [Apache 2.0](LICENSE). Public documentation, tests, examples and development records must remain independent of individual publication projects.
- No private manuscript content, project identifiers, repository URLs, internal roadmaps or private build reports belong in this repository.

- Semantic snapshot integration at 82493ce passed [native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006067953) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006067812). The final formatting checkpoint commits canonical source and restores the strict formatting gate.

- Parser-backed validation at 02c9086 passed [Docker end-to-end verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006890848): conditional editions, local images, affected entries, parser absence, strict editorial declarations and example execution. Native verification is tracked separately. That checkpoint established the parser-backed path.

- Canonical parser migration at 54953e9 passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47007445830) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47007445779). The redundant source scanner and its tests are removed. The public quickstart uses parser-native metadata and a local parser image. Expanded negative tests are tracked in the subsequent checkpoint.

- Dependency closure and optional-input caching at b35436e passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47008312175) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47008312200). Conventional interdocument anchors, cyclic/transitive references, absent optional inputs, affected-entry analysis and cache invalidation are verified. Custom reference mappings and full nested provenance remain open.

- Nested semantic extraction and language-neutral inventory at 1e036ff passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47009248687) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47009248722). Shared concept graph at ae842c7 passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47009573434) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47009573380).

- Installed Go export-data provider, nested extraction, concept graph and validated coverage reports at 0334b8f passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47010112987) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47010113179). The formatting checkpoint restores strict gofmt verification. The generic API inventory contract and shared concept analyzer are operational; the Go provider has explicit scope limitations documented in docs/inventory.md.

- Include-directive and block-level inline provenance, PDF preflight and dashboard stages at 3ce20a8 passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47011508724) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47011508685), including real Poppler positive and negative cases. The final formatting checkpoint restores strict gofmt verification. Exact inline offsets, complete hyperlink-annotation inspection, print-index mappings and visual layout verification remain open.

- PDF internal link resolution, ordered print-index number checks, two-column extraction and converter destination sidecar at 4904744 passed [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47012851353) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47012851319). The synthetic PDF exercises actual qpdf and Poppler output. The final formatting checkpoint restores strict gofmt verification. Actual paged-media renderer integration, automatic index row discovery, nondecimal numbering and link hitbox association remain open.

- Edition consistency and byte comparison at ebc876b passed [main native CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47014060272) and [main Docker CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47014060197).

## Next work

Core first; no MCP implementation until C4 in ROADMAP.md.

1. C0 shared package rehearsal passed on [native CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47015168756), and [Docker CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47015168862) passed on the same implementation. Full manual release rehearsal remains to be exercised; no tag. The following checkpoint also corrects print-index comma separators and records check scope so skipped examples cannot appear as passed.
2. C1: [real renderer run 47017701073](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47017701073) produced three eight-page PDFs, passed index numbers, internal links, edition consistency and repeat visual comparison, and correctly rejected incomplete coverage and wrong print-index numbers. Raw repeat bytes differed at six positions; Info dates differed. [Publishing run 47018273313](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47018273313) at ab54e4f passed the fixed-date qpdf finalization, locked npm dependencies, exact browser/Go pins, all three raw-to-final raster and content comparisons, and strict repeat-build byte equality of final PDFs. Raw byte mismatch remains recorded. Each edition had 8 pages, 12 resolved internal links and 2 correct print-index entries. Independent raw render metadata remains nondeterministic. The release workflow now requires this public acceptance job. Runner OS packages and fonts remain version-recorded rather than digest-pinned; actual artifacts require maintainer review. No visual approval inferred.
3. C2: bind verification evidence to current inputs and toolchain, distinguish stale and incomplete reports.
4. C3: close critical provenance and execution-boundary gaps and review redistribution rights.
5. C4: verify the complete acceptance fixture, review actual artifacts and rehearse packages. Only then begin A0 shared application services and the optional MCP roadmap.

Visual smoke tests are not equivalent to approved-baseline regression checks. Automated verification is not editorial approval.

Keep ROADMAP.md, relevant docs and this handoff current using evidence reproducible from the public repository.
