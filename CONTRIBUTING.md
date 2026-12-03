# Contributing

The repository is currently a source-checkout toolkit, not an installed distribution. The first release and license selection remain pending; do not assume public visibility grants redistribution rights.

## Development

Use Python 3.12. From the repository root:

    python -m unittest discover -s tests -v

To exercise parser and index integrations, install Ruby and the CI-pinned Asciidoctor version:

    gem install asciidoctor -v 2.0.23 --no-document --user-install
    TEST_ASCIIDOCTOR=1 python -m unittest discover -s tests -v

Go, Node and Cargo/Rust runtimes are needed to exercise their actual execution tests. CI provisions them; inspect skipped tests when reporting a local result. Poppler is required for real PDF raster comparisons. The consuming book runs its own renderer and PDF-index verification.

## Change conventions

- Add Python implementation under technical_book_toolkit/ and runtime assets under technical_book_toolkit/assets/. Use package-qualified imports and module commands; do not add duplicate root scripts.
- Add a focused regression test, using synthetic fixtures under tests/fixtures/ for parser cases.
- Document configuration, schema or public behavior changes in the corresponding docs/ guide.
- Before the first stable release, improve interfaces directly rather than retaining obsolete entry points. After release, document intentional breaking changes.
- Never weaken an integrity or executed-example gate to make a check green.
- Record exact verification scope; skipped tests, self-comparison and static review are not equivalent to end-to-end verification.
- Update ROADMAP.md and HANDOFF.md when milestone status changes. Keep CHANGELOG.md current.

Consumer repositories pin immutable commits. Test adoption without changing existing manuscripts, themes or release behavior. Do not copy private manuscripts, graphics or logs into public fixtures. Use the documented gated release procedure only after approval.
