# Core acceptance audit

This is a technical acceptance record, not a publication approval, license opinion or release authorization. MCP implementation remains gated by C4 in [ROADMAP](../ROADMAP.md).

## Inspected baseline

Commit [0ee1b872984a42b0287cf04ad1335b315cc23a96](https://github.com/blackwell-systems/technical-book-toolkit/commit/0ee1b872984a42b0287cf04ad1335b315cc23a96).

- [Native checks and six-target package](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47022653478), [main native verification](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47023044823), [main Docker audit](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47023044771) and [main publishing acceptance](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47023044799) completed successfully.
- [Actual publication artifact](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47023044799/artifacts/15680466177) downloaded and inspected. All 88 artifact entries in the receipt matched their recorded content or directory state. The receipt records 109 input entries; the complete original runner workspace was not independently reconstructed.
- All eight light and eight dark pages rasterized and visually inspected: title, two chapters, listing and admonition, glossary, subject/package/API indexes and printed index. No apparent clipping, overlap or missing glyphs in this small fixture. Whitespace is intentionally generous; this is not a commercial book layout or general layout certification.
- Each PDF has twelve resolved internal links, zero invalid links, and correct printed references (error: 2, 3; Wrapping: 3). The light and repeat final PDFs match SHA-256 d0abc94958425f028c6b49eed11b770f21975999dc6ad22d5a25182a01eb901a. Dark SHA-256 7cb9b32142df677007133720f90a75fbea7dffb69bdfe5977adef00b35d1fd34. Original renderer timestamps differ; finalization is explicit.
- [Actual binary package](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47022653478/artifacts/15680682002) downloaded: all ten SHA256SUMS entries matched, six binaries had the expected OS/architecture file formats, Linux amd64 help executed successfully, and its embedded Go build metadata identifies the baseline commit with vcs.modified=false and Go 1.27.4. The other five binaries were not executed on native target hosts. All sixteen documented commands were checked against the packaged command help.

## Distribution inventory

The inspected source tree has a root Apache-2.0 LICENSE, a single root Go module without external module requirements or go.sum, and three embedded source assets (asciidoc_ast.rb, print_index.rb, print_index.css). Git history traces all three to the native migration commit 732ba0a, with later toolkit-specific edits. That history is evidence of incorporation, not proof of upstream ownership or license provenance. The npm lockfile belongs to the public test fixture, not the distributed executable. No vendored third-party module tree or font files were identified in this source tree. The actual package contains the six binaries, project license, Go license, Go PATENTS, build identity and checksums.

The package revision at cb33d10 adds dependency lists and a conservative collection of Go source notices associated with the dependency directories of all six targets. This accounts for the distinction between no third-party Go modules and source incorporated into the Go distribution. It does not certify exhaustive notice coverage or redistribution rights. The maintainer must confirm ownership/authorization of the embedded assets and project source and review actual release notices before tagging.

## Technical development acceptance

The maintainer authorized proceeding with A0 after the integrated rehearsal and the Studio roadmap checkpoint. This accepts the narrow technical baseline for continued development, not a visual baseline for a production publication, legal clearance, or permission to tag a release.

## Remaining release gates

- Completed: [integrated main rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47024444726) and [candidate rehearsal](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47023963237) passed on cb33d10, including native, Docker, publishing, packaging and downloaded-artifact verification; publication was skipped on the candidate. [Candidate distribution](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47023963237/artifacts/15680832115) retains the additional notices and dependency lists.
- Production publication visual approval remains explicit; no approved visual baselines are generated automatically.
- Maintainer confirmation of redistribution rights and notice adequacy.
- No release tag has been authorized. A0 may proceed; later MCP and Studio milestones retain their own acceptance gates.

The fixture deliberately leaves API coverage incomplete and approved visual baseline comparisons not-run. These are expected negative/absent states; the core must distinguish them from a successful publication approval. See [trust and safety](security.md), [PDF verification](pdf-verification.md), [evidence integrity](evidence.md) and [agent roadmap](agent-roadmap.md) for supported boundaries. Hostile-workload isolation, exhaustive resource-exhaustion resistance, complete layout and accessibility checks, and exact inline offsets are not established by this audit.
