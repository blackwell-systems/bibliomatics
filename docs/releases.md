# Versioned releases

VERSION and CHANGELOG.md define the next release. Tags use vMAJOR.MINOR.PATCH and must equal VERSION. A push of the matching tag invokes the release workflow, which invokes the complete native, isolated-parser and public publishing acceptance CI suites on the tagged tree, then runs shared packaging and publishes only after all pass. No tag is created automatically from a push to main.

The first release candidate is 0.1.0. Complete the core acceptance milestones in [ROADMAP](../ROADMAP.md) before creating a tag. The project is licensed under [Apache 2.0](../LICENSE). Before tagging, confirm redistribution rights and applicable third-party notices, including for embedded assets and the Go toolchain. Release artifacts include the project license, Go toolchain license and PATENTS notice when present, build identity and SHA-256 checksums. The workflow builds native executables with embedded assets and SHA-256 checksums for Linux, macOS and Windows. Cross-compilation does not establish runtime compatibility.

Consumers may pin an exact full Git commit. For released versions, record the resolved immutable commit even if using a human-readable version in documentation. Policy versions, document schema versions and the release version are independent. New policy rules must not silently make existing consumers stricter. Renderer versions and styles remain separate consumer concerns.

## Nonpublishing rehearsal

Every successful native branch-push run also invokes the shared packaging job. To rehearse the full release path without publishing, manually dispatch the Versioned binary release workflow on the intended ref. It invokes all three verification suites and the identical package job; its publish job is skipped for manual dispatch. Download the toolkit-release artifact and verify SHA256SUMS and BUILD-INFO.txt. Only a matching version-tag push can invoke publication. The packaging job runs the native Linux amd64 binary's help command; cross-compiled binaries still need target-host testing.

To publish an approved version from a checked-out, verified commit:

    git tag -a v0.1.0 -m 'Technical Book Toolkit v0.1.0'
    git push origin v0.1.0

Never move a published tag. Use a new version for fixes. Release assets do not include private manuscripts or consumer build artifacts.
