# Versioned releases

VERSION and CHANGELOG.md define the next release. Tags use vMAJOR.MINOR.PATCH and must equal VERSION. A push of the matching tag invokes the release workflow, which invokes the complete native, isolated-parser and public publishing acceptance CI suites on the tagged tree, then runs shared packaging and publishes only after all pass. No tag is created automatically from a push to main.

The first release candidate is 0.1.0. Complete the core acceptance milestones in [ROADMAP](../../ROADMAP.md) before creating a tag. The project is licensed under [Apache 2.0](../../LICENSE). Before tagging, confirm redistribution rights and applicable third-party notices, including for embedded assets and the Go toolchain. Release artifacts include the project license, Go toolchain license and PATENTS notice when present, additional source notices collected from Go dependency directories and their ancestors, per-target dependency lists, build identity and SHA-256 checksums. The additional notice collection is conservative and is not a legal clearance. The workflow builds native executables with embedded assets and SHA-256 checksums for Linux, macOS and Windows. Cross-compilation does not establish runtime compatibility.

Consumers may pin an exact full Git commit. For released versions, record the resolved immutable commit even if using a human-readable version in documentation. Policy versions, document schema versions and the release version are independent. New policy rules must not silently make existing consumers stricter. Renderer versions and styles remain separate consumer concerns.

## Nonpublishing rehearsal

Every branch push invokes the Versioned binary release workflow as a nonpublishing rehearsal. It calls all three verification suites on the same commit, packages only after all succeed, then downloads the package in a separate job and verifies checksums and identity. Pull requests also run the three standalone verification suites. Manual dispatch on the intended ref follows the same nonpublishing path. Publication remains restricted to a matching version-tag push. Download the toolkit-release artifact and verify SHA256SUMS and BUILD-INFO.txt. Only a matching version-tag push can invoke publication. The packaging job pins Go 1.27.4, verifies each binary's embedded VCS revision, and runs the native Linux amd64 binary's help command; cross-compiled binaries still need target-host testing.

To publish an approved version from a checked-out, verified commit:

    git tag -a v0.1.0 -m 'Bibliomatics v0.1.0'
    git push origin v0.1.0

Never move a published tag. Use a new version for fixes. Release assets do not include private manuscripts or consumer build artifacts.

## Optional MCP adapter candidate

The nested MCP module has a separate nonpublishing workflow. After native host checks pass, it builds six target binaries, emits checksums and commit identity, lists Go modules and target dependencies, and collects third-party notices. A separate job verifies the downloaded candidate. The candidate artifact is `bibliomatics-mcp-candidate`; it is not part of the current core tag publication workflow. Review the dependency notices and obtain explicit release authorization before publishing the adapter. See the [adapter guide](../../mcp/README.md).

## Optional persistence modules

The [SQLite jobs-only preview](../../storage/sqlite/CLI-PREVIEW.md) is separately built and accepted at restricted experimental scope, not part of the core release archives. The [PostgreSQL module](../../storage/postgres/README.md) has accepted storage and internal local-owner integration; its separate CLI and active disconnect recovery remain blocked. The [AWS module](../../storage/aws/README.md) has SDK contract acceptance only. Each optional distribution requires exact source acceptance, dependency and security review, appropriate notices (including SQLite/CGO where applicable), packaging and explicit authorization. Passing the core tag rehearsal does not publish or approve optional adapters. The local Hugo preview likewise has no deployment authorization.
