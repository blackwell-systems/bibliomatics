# Contributing

Use Go 1.27 in development and CI. The core module has no third-party dependencies.

    gofmt -w cmd internal
    go vet ./...
    go test -race ./...
    CGO_ENABLED=0 go build -trimpath -buildvcs=true ./cmd/bibliomatics
    bash scripts/verify-reproducible-build.sh

Keep production runtime code under internal/ and command orchestration under cmd/bibliomatics. Asciidoctor's native Ruby integration and CSS are embedded under internal/asciidoc/assets/. Do not introduce duplicate script entry points or pre-release compatibility shims. Use Go tests and synthetic fixtures; external runtime and parser integration checks run in CI. Consumers own manuscript content, typography, toolchain pins, and release decisions.

Preserve integrity gates, test invalid cases, document behavioral changes, and record verified evidence in HANDOFF.md. Keep this project independent of individual books and publishers. Use self-contained synthetic or appropriately licensed public fixtures. Do not include private project names, repository links, manuscript content, build reports or internal roadmaps anywhere in public documentation, source, tests, commit messages or CI artifacts. The one exception is the README's Studio screenshots of the author's own Go standard library reference in `assets/screenshots/book/`, published with the author's explicit permission on 2026-12-07 and limited to the views listed in its provenance; it does not extend to any other private material. Contributions are accepted under the [Apache License, Version 2.0](LICENSE). Preserve applicable third-party copyright and license notices, and submit only material you have the right to contribute. Release verification and redistribution-rights review remain mandatory.

## Documentation and review

Follow [documentation maintenance](docs/documentation.md) and [agent guidance](AGENTS.md). Update the relevant guides, README status, command help, diagrams and changelog in the same changeset. For new commands add runnable examples and keep the native documentation navigation test passing. Explain the scope, safety limits and verification evidence in a pull request; use the [security policy](SECURITY.md) for vulnerability reports.
