# Development handoff

## Verified checkpoint

- Native Go CLI, embedded Asciidoctor resources and isolated Docker audit are operational. [Native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932268) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932132) passed.
- The [public quickstart](docs/quickstart.md) is exercised by [CI](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47004608149), including expected failures, document parsing, index generation and quality reporting.
- The project is a standalone open-source toolkit licensed under [Apache 2.0](LICENSE). Public documentation, tests, examples and development records must remain independent of individual publication projects.
- No private manuscript content, project identifiers, repository URLs, internal roadmaps or private build reports belong in this repository.

- Semantic snapshot integration at 82493ce passed [native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006067953) and [Docker integration](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47006067812). The final formatting checkpoint commits canonical source and restores the strict formatting gate.

## Next work

1. Migrate structural checks and dependency discovery to parser authority. Finish asset resolution, raw editorial-marker provenance and inline coverage with self-contained fixtures; do not introduce a silent fallback.
2. Establish a language-neutral API inventory contract.
3. Expand isolated audit and publishing integration coverage with representative public fixtures.
4. Verify the native binary release workflow and redistribution rights before the first stable release.

Visual smoke tests are not equivalent to approved-baseline regression checks. Automated verification is not editorial approval.

Keep ROADMAP.md, relevant docs and this handoff current using evidence reproducible from the public repository.
