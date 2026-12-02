# Development handoff

## Checkpoint

- Core implementation is organized under technical_book_toolkit/; root Python scripts and imports are retained as compatibility entry points. Ruby/CSS integration paths are unchanged. New compatibility tests cover both old and package CLI paths.
- Package reorganization CI passed at [0b43ee8](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/46550013022). Consumer checks passed at [9728b21](https://github.com/blackwell-systems/go-standard-library-book/actions/runs/46584388817), including numeric print index verification. Edition-aware extraction fixtures passed [CI at e1a0425](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/46812646901). The local audit wrapper still needs its own CI and a real Docker smoke test. No legacy manuscripts were modified or executed.
- Policy, diagnostics, language adapters, block extraction, reference indexes, render cache, visual comparison and quality reports exist. Full AsciiDoc inline support and real legacy checkout tests remain incomplete.
- Consumer PDF print-index verification remains a separate gate; a toolkit unit test does not prove page-number correctness.
- No first release tag or license selection yet.

## Next work

1. Verify local audit wrapper in CI and run an isolated Docker smoke test. Retain existing commands.
2. Compare the existing scanner against the real parser; extend inline reference and index extraction.
3. Validate legacy manuscripts in disposable checkouts with exact edition attributes and assets, without modifying those repositories or creating automatic debt baselines.
4. Add configuration schema validation and language-neutral API inventory contract.
5. Release only after consumer verification and license approval. Other manuscript formats and plugins follow actual consumer needs.

Read ROADMAP.md, docs/architecture.md, CONTRIBUTING.md and subsystem docs for authoritative scope. Record exact commits and CI evidence after each change; avoid recording private consumer content here.
