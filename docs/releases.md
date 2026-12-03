# Versioned releases

VERSION and CHANGELOG.md define the next release. Tags use vMAJOR.MINOR.PATCH and must equal VERSION. A push of the matching tag invokes the release workflow, which tests the tagged tree, builds native binaries, computes SHA-256 checksums, then creates a GitHub release only after verification succeeds. No tag is created automatically from a push to main.

The first release candidate is 0.1.0. Before tagging, review public licensing and dependency redistribution policy. The project is intended for open-source distribution, but its license is pending selection. Public visibility alone does not grant open-source permissions. The workflow builds native executables with embedded assets and SHA-256 checksums for Linux, macOS and Windows. Cross-compilation does not establish runtime compatibility.

Consumers may pin an exact full Git commit. For released versions, record the resolved immutable commit even if using a human-readable version in documentation. Policy versions, document schema versions and the release version are independent. New policy rules must not silently make existing consumers stricter. Renderer versions and styles remain separate consumer concerns.

To publish an approved version from a checked-out, verified commit:

    git tag -a v0.1.0 -m 'Technical Book Toolkit v0.1.0'
    git push origin v0.1.0

Never move a published tag. Use a new version for fixes. Release assets do not include private manuscripts or consumer build artifacts.
