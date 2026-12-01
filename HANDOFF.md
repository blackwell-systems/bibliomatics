# Development handoff

## Checkpoint

- Core implementation is organized under technical_book_toolkit/; root Python scripts and imports are retained as compatibility entry points. Ruby/CSS integration paths are unchanged. New compatibility tests cover both old and package CLI paths.
- Last verified pre-reorganization CI: [7d20bbe](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/46549035713). The package reorganization needs its own CI verification.
- Policy, diagnostics, language adapters, block extraction, reference indexes, render cache, visual comparison and quality reports exist. Full AsciiDoc inline support and real legacy checkout tests remain incomplete.
- Consumer PDF print-index verification remains a separate gate; a toolkit unit test does not prove page-number correctness.
- No first release tag or license selection yet.

## Next work

1. Verify package reorganization in CI and consumer adoption. Retain existing commands.
2. Add edition-aware parser fixtures and extraction of parser-preprocessed listing sources and image attributes; then compare the existing scanner against the real parser.
3. Validate legacy manuscripts in disposable checkouts with exact edition attributes and assets, without modifying those repositories or creating automatic debt baselines.
4. Add configuration schema validation and language-neutral API inventory contract.
5. Release only after consumer verification and license approval. Other manuscript formats and plugins follow actual consumer needs.

Read ROADMAP.md, docs/architecture.md, CONTRIBUTING.md and subsystem docs for authoritative scope. Record exact commits and CI evidence after each change; avoid recording private consumer content here.
