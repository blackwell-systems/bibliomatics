# Development handoff

## Checkpoint

- Package-only runtime layout: no root Python shims; all CLI modules, including legacy_audit, live under technical_book_toolkit/. Ruby/CSS resources live under technical_book_toolkit/assets/. Tests and smoke CI use canonical paths. This pre-release change requires fresh CI and updating the new standard-library consumer before advancing its pin. Published books remain untouched.
- Package reorganization CI passed at [0b43ee8](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/46550013022). Consumer checks passed at [9728b21](https://github.com/blackwell-systems/go-standard-library-book/actions/runs/46584388817), including numeric print index verification. Edition-aware extraction fixtures passed [CI at e1a0425](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/46812646901). The local audit wrapper's mocked unit tests passed [CI at c26faba6](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/46813002815). A separate real Docker smoke workflow was added at [f63ad67](https://github.com/blackwell-systems/technical-book-toolkit/commit/f63ad67ca3459afd5a669c173c69030d47498292); execution is not yet verified. It builds a synthetic Ruby 3.3 / Asciidoctor 2.0.23 parser image and checks edition selection, missing-include diagnostics, listing redaction and source preservation. No legacy manuscripts were modified or executed.
- Policy, diagnostics, language adapters, block extraction, reference indexes, render cache, visual comparison and quality reports exist. Full AsciiDoc inline support and real legacy checkout tests remain incomplete.
- Consumer PDF print-index verification remains a separate gate; a toolkit unit test does not prove page-number correctness.
- No first release tag or license selection yet.

## Next work

1. Verify the real Docker smoke workflow in GitHub Actions; diagnose any failure before moving to legacy checkouts. The mocked audit tests already passed. Use canonical package commands.
2. Compare the existing scanner against the real parser; extend inline reference and index extraction.
3. Validate legacy manuscripts in disposable checkouts with exact edition attributes and assets, without modifying those repositories or creating automatic debt baselines.
4. Add configuration schema validation and language-neutral API inventory contract.
5. Release only after consumer verification and license approval. Other manuscript formats and plugins follow actual consumer needs.

Read ROADMAP.md, docs/architecture.md, CONTRIBUTING.md and subsystem docs for authoritative scope. Record exact commits and CI evidence after each change; avoid recording private consumer content here.
