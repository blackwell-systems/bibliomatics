# Contributing

Use Go 1.27 in development and CI. The core module has no third-party dependencies.

    gofmt -w cmd internal
    go vet ./...
    go test -race ./...
    go build ./cmd/booktool

Keep production runtime code under internal/ and command orchestration under cmd/booktool. Asciidoctor's native Ruby integration and CSS are embedded under internal/asciidoc/assets/. Do not introduce duplicate script entry points or pre-release compatibility shims. Use Go tests and synthetic fixtures; external runtime and parser integration checks run in CI. Consumers own manuscript content, typography, toolchain pins, and release decisions.

Preserve integrity gates, test invalid cases, document behavioral changes, and record verified evidence in HANDOFF.md. Do not copy private manuscript content or reports into public fixtures. No release until licensing and consumer verification are approved.
