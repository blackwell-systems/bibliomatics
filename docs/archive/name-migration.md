# Bibliomatics: coordinated pre-release name migration

**Decision:** Bibliomatics is the product name. Positioning: **Agent-native publication engineering.** Build technical publications with the same engineering discipline as software.

The project remains independent of any particular publication, author, publisher, rendering pipeline, or language taught by a book.

**Status:** the maintainer renamed the GitHub repository in place to `blackwell-systems/bibliomatics`; the source migration candidate changes both Go module paths, CLI and optional MCP command directories, binary names, workflows, and active documentation. The source and repository migration is merged; subsequent renamed core and optional MCP packaging passed on the operator checkpoint 1157608 ([core](https://github.com/blackwell-systems/bibliomatics/actions/runs/47132236674), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47132236818)). No stable release exists. The target name is not a claim of trademark clearance or package/domain availability.

## Target identity

| Surface | Former identity | New identity |
| --- | --- | --- |
| Product | Technical Book Toolkit / Booktool | Bibliomatics |
| Repository | blackwell-systems/technical-book-toolkit | blackwell-systems/bibliomatics |
| Root Go module | github.com/blackwell-systems/technical-book-toolkit | github.com/blackwell-systems/bibliomatics |
| Core executable | booktool | bibliomatics |
| Optional MCP executable | booktool-mcp | bibliomatics-mcp |
| Workbench | Booktool Studio | Bibliomatics Studio |
| Optional nested module | existing repository path + /mcp | new repository path + /mcp |

Use the full executable name rather than a shortened alias. Before the first public release, prefer a coherent transition to the final names over permanent development-era compatibility shims.

## Migration sequence

| ID | Work | Required result |
| --- | --- | --- |
| N0 | Inventory references and acceptance gates | Enumerate source paths, root and nested modules, import paths, CLI help and tests, MCP client identifiers, Studio, artifacts, build scripts, CI, examples, docs, operational state, and historical evidence. Record canonical old/new names and distinguish public identifiers from versioned protocol/state constants. |
| N1 | Coordinated source migration | Rename command directories and binaries, Go modules and imports, generated names and release assets, CI build targets, examples, installation/quickstart and client guides. Update command parity and navigation tests. Keep Apache 2.0 and historical evidence attribution. |
| N2 | Rename GitHub repository in place | Preserve repository ID, history, issues, branches and settings; update clone URLs, local remotes, badges and integrations. Verify new repository and module paths resolve. Do not create a competing replacement repository. |
| N3 | Rehearse and accept | Fresh checkout builds core and optional adapter independently; all native, parser, operations, publishing, MCP and distribution gates pass; binary names, checksums, docs and help agree. No release tag without explicit maintainer approval. |

N0 inventory ran successfully at f13edd6: 276 tracked paths, 185 affected text paths and 780 matching lines. N2 repository rename was performed by the maintainer, preserving the repository ID 1478607500. N1 source migration follows that rename as an atomic candidate; N3 exact-head checks must pass before merging. Repository rename requires authorized repository settings or an authenticated GitHub administrative client. Do not assume redirects cover every consumer, package, workflow or module import.

## Inventory and review gate (N0)

Run `bash scripts/name-migration-inventory.sh /absolute/new/output-directory` from a clean checkout. It enumerates all tracked paths and matching text lines, produces a token frequency table and an affected-file inventory, and never writes inside the checkout. The dedicated read-only CI workflow publishes the exact inventory as an artifact; it does not push changes or rename the repository. Classify each remaining name by purpose before source migration. Preserve the old repository slug in historical evidence links, and preserve stable internal domain separators, manuscript attributes, cgroup names, runtime labels and resource URI schemes unless a separate tested migration is approved. Public CLI and binary names are distinct from those identities.

## Persisted identities and safety

Do not perform a blind global replacement of internal identifiers. Docker labels, attempt names, systemd unit/slice names, hash domain separators, durable schema versions, evidence fingerprints, protocol names and configuration keys are safety-sensitive. Inventory them and explicitly decide whether to preserve a stable internal identifier or version the contract with tested migration/refusal. Existing job stores and recorded receipts must never be silently reinterpreted or lose idempotency because of branding. Do not delete old state, weaken verification, or automatically migrate uncertain work. Historical commit links and acceptance records must remain accurate.

A new project name does not change the scope of verified capabilities or give MCP/Studio execution authority. The primary [execution backend phase](../execution-backends.md) is accepted. The subsequent [pluggable persistence](persistence-roadmap.md) engineering phase is complete at bounded experimental scope; preserve stable internal identifiers and the new branding.
