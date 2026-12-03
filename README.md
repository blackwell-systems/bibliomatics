# Technical Book Toolkit

Reusable tooling for technical books maintained as code: manuscript validation, runnable example verification, concept and evidence registries, review tracking, dependency-aware previews, and reproducible publishing.

The toolkit is language-agnostic; language-specific API inventories and book-specific editorial policies belong in consumer repositories. Canonical manuscripts, examples, and publishing assets stay with each book.

## Status

Early development. The toolkit includes a validator with versioned policies, language adapters, a render cache, PDF visual comparison and an initial Asciidoctor block model. Full inline AST validation, broader format adapters and release orchestration remain future milestones. No publishing or external service access is performed by the validator.

## Design principles

- Prefer deterministic, machine-readable checks and useful file/line diagnostics.
- Separate structural checks from editorial judgments; a passing check does not certify technical accuracy.
- Separate book-specific configuration from reusable code.
- Pin toolkit releases or commits in consumers.
- Run commands declared by trusted book repositories only; do not run untrusted manifests with secrets.

See subsequent implementation and tests for supported commands and limitations.

## Repository and development

All runtime code lives in `technical_book_toolkit/`; invoke commands with `python -m technical_book_toolkit.MODULE`. Ruby and CSS assets live in `technical_book_toolkit/assets/`. For a consumer checkout, put the pinned toolkit checkout on `PYTHONPATH`. No pre-release compatibility shims are supported. Run `python -m unittest discover -s tests -v` from the repository root. See [architecture](docs/architecture.md), [contributing](CONTRIBUTING.md) and [development handoff](HANDOFF.md).

## Documentation

- [Configuration](docs/configuration.md)
- [Versioned policies](docs/policies.md)
- [Language adapters](docs/adapters.md)
- [Document model](docs/document-model.md)
- [Rendering and visual comparison](docs/rendering.md)

- [Quality reporting and indexes](docs/quality.md)
- [Releases](docs/releases.md)
- [Roadmap](ROADMAP.md)

- [Paged-media print index](docs/print-index.md)
