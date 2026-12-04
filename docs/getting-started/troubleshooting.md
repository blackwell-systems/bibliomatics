# Troubleshooting

Start with the exact command and exit status. Retain the diagnostic report; do not remove a check or update a fingerprint just to turn a failure green.

| Symptom | What to check |
| --- | --- |
| Binary cannot run | Confirm OS/architecture and executable permissions. For source builds use the CI-pinned Go toolchain; see [releases](../releases.md). |
| Parser image required or unavailable | Set the configured local image or appropriate parser flag. Confirm Docker is running and the local tag exists; see [quickstart](quickstart.md). The parser does not pull an image automatically. |
| Example runtime version mismatch | Install the declared runtime or deliberately revise and review the configuration. See [adapters](../adapters.md). |
| Golden output differs | Run the reviewed example, investigate actual behavior, and correct code or expected output only after review. |
| Missing registry or unknown anchor | Check configuration paths and the parser-produced anchor catalog; use [configuration](../configuration.md) and [document model](../document-model.md). |
| No completed receipt | Run the reviewed plan in a fresh directory. An interrupted directory is not a successful run. |
| Evidence is stale | Read the findings, remeasure toolchain identity, review changed inputs/artifacts and run the plan in a new directory. Do not edit receipt digests. |
| Inspection says unavailable | The current receipt lacks the requested artifact or semantic parser identity. Include the appropriate report in the trusted plan and regenerate evidence. |
| Stale cursor or wrong edition | Start again from a current page with the correct operator-selected edition; do not reuse a cursor from another receipt, filter or operation. |
| Inspection limit exceeded | Reduce the page size where relevant, or review snapshot/report size. Whole-run verification has its own byte budget; smaller pages do not bypass it. |
| Quality shows incomplete or not-run | A report or required stage was not executed/supplied. See [quality](../quality.md); current evidence does not imply all stages pass. |
| PDF verifier cannot run | Install the required utilities for your checks, including Poppler and qpdf where needed; see [PDF verification](../pdf-verification.md). |

| Studio will not load or refuses a request | Check the launch URL, session binding, loopback origin and current evidence; do not bypass authorization. See [Studio](../studio.md). |
| Controlled parser job is interrupted or quarantined | Stop dispatch and use the documented operator reconciliation procedure; never rerun uncertain work automatically. See [operator jobs](../operator-jobs.md). |
| Podman preflight rejects a host | Review rootless owner service, runtime identity, cgroup and storage requirements in [Podman setup](../podman-operator-setup.md). Do not disable a safety check. |
| PostgreSQL store cannot be opened by default CLI | Internal local-owner preview only; its separate CLI and active disconnect recovery are blocked. Do not replace the local binding marker or change the deployment to bypass refusal. See [persistence roadmap](../persistence-roadmap.md). |
| SQLite store cannot be opened by the default CLI | Use the separate [SQLite jobs-only executable](../../storage/sqlite/CLI-PREVIEW.md) only for stores initialized with its dedicated ext4 Docker profile. Do not rename state, silently convert or recreate a store. See [persistence](../persistence-overview.md). |

## Ask for help

For a reproducible bug, include the reviewed toolkit commit, operating system and architecture, tool versions, exact command, exit code and a minimal synthetic fixture. State expected and observed behavior. Remove private manuscript text, environment variables, credentials and absolute private paths. Use the repository's issue tracker for ordinary bugs, and the [security policy](../../SECURITY.md) for vulnerabilities.

The [optional MCP adapter](../../mcp/README.md) is a development candidate, not a released interface. [Studio](../studio.md) is a verified local read-only browser preview. For MCP testing use the documented source-build and explicit operator binding; consult the CI results before claiming client compatibility. See the [roadmap](../../ROADMAP.md).
