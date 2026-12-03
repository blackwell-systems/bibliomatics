# Development handoff

## Verified checkpoint

- Native Go CLI, embedded Asciidoctor resources and isolated Docker audit are operational. [Native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932268) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932132) passed.
- The [public quickstart](docs/quickstart.md) is exercised by [CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47004608149), including expected failures, document parsing, index generation and quality reporting.
- The project is a standalone open-source toolkit licensed under [Apache 2.0](LICENSE). Public documentation, tests, examples and development records must remain independent of individual publication projects.
- No private manuscript content, project identifiers, repository URLs, internal roadmaps or private build reports belong in this repository.

- Semantic snapshot integration at 82493ce passed [native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006067953) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006067812). The final formatting checkpoint commits canonical source and restores the strict formatting gate.

- Parser-backed validation at 02c9086 passed [Docker end-to-end verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006890848): conditional editions, local images, affected entries, parser absence, strict editorial declarations and example execution. Native verification is tracked separately. The source-only scanner remains the default pending complete parity.

## Next work

1. Finish parser-authoritative validation: close editorial/prose provenance gaps, establish renderer asset-base contracts, cover missing optional inputs and interdocument references, migrate the public quickstart, then delete overlapping source-only parsing. No silent fallback.
2. Establish a language-neutral API inventory contract.
3. Expand isolated audit and publishing integration coverage with representative public fixtures.
4. Verify the native binary release workflow and redistribution rights before the first stable release.

Visual smoke tests are not equivalent to approved-baseline regression checks. Automated verification is not editorial approval.

Keep ROADMAP.md, relevant docs and this handoff current using evidence reproducible from the public repository.
