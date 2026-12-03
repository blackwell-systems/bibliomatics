# Bibliomatics: coordinated pre-release name migration

**Decision:** Bibliomatics is the product name. Positioning: **Agent-native publication engineering.** Build technical publications with the same engineering discipline as software.

The project remains independent of any particular publication, author, publisher, rendering pipeline, or language taught by a book.

**Status:** branding selected; technical migration pending. The current repository is `blackwell-systems/technical-book-toolkit` and the actual executable remains `booktool`. The README uses the new brand while its commands intentionally reflect the current source tree. No stable release exists. The target name is not a claim of trademark clearance or package/domain availability.

## Target identity

| Surface | Current | Target |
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

N1/N2 ordering may be coordinated in one maintenance window; avoid a permanently mixed module identity. Repository rename requires authorized repository settings or an authenticated GitHub administrative client. Do not assume redirects cover every consumer, package, workflow or module import.

## Persisted identities and safety

Do not perform a blind global replacement of internal identifiers. Docker labels, attempt names, systemd unit/slice names, hash domain separators, durable schema versions, evidence fingerprints, protocol names and configuration keys are safety-sensitive. Inventory them and explicitly decide whether to preserve a stable internal identifier or version the contract with tested migration/refusal. Existing job stores and recorded receipts must never be silently reinterpreted or lose idempotency because of branding. Do not delete old state, weaken verification, or automatically migrate uncertain work. Historical commit links and acceptance records must remain accurate.

A new project name does not change the scope of verified capabilities or give MCP/Studio execution authority. The [execution backend roadmap](execution-backends.md) remains the next engineering priority. Use the new branding for subsequent work after the name migration is accepted.
