# Technical Book Toolkit

Reusable tooling for technical books maintained as code: manuscript validation, runnable example verification, concept and evidence registries, review tracking, dependency-aware previews, and reproducible publishing.

The toolkit is language-agnostic; language-specific API inventories and book-specific editorial policies belong in consumer repositories. Canonical manuscripts, examples, and publishing assets stay with each book.

## Status

Early development. The first milestone is a tested command-line validator and a consumer integration. Publishing adapters, visual regression and full AsciiDoc AST validation are separate milestones. No publishing or external service access is performed by the validator.

## Design principles

- Prefer deterministic, machine-readable checks and useful file/line diagnostics.
- Separate structural checks from editorial judgments; a passing check does not certify technical accuracy.
- Separate book-specific configuration from reusable code.
- Pin toolkit releases or commits in consumers.
- Run commands declared by trusted book repositories only; do not run untrusted manifests with secrets.

See subsequent implementation and tests for supported commands and limitations.
