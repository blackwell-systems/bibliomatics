# Optional Bibliomatics MCP adapter

**Verified local stdio development preview; not yet publicly released.** The separate module uses the official Go MCP SDK v1.9.0. The root module remains dependency-free. The adapter is local stdio only and routes operations to the same read-only inspection service as the CLI. It is optional: shell-capable agents can use the CLI and ordinary editor/Git workflows without MCP. See the [first agent workflow](../docs/getting-started/first-agent-workflow.md).

Build from the reviewed checkout with the CI toolchain (Go 1.27.4):

```bash
cd mcp
go build -mod=readonly -o ../build/bibliomatics-mcp ./cmd/bibliomatics-mcp
```

First create a current run with the root CLI, following the [inspection quickstart](../docs/inspection-quickstart.md). Configure your client to launch the adapter with an absolute executable path and the following arguments, replacing the workspace path:

```json
{
  "command": "/absolute/path/to/build/bibliomatics-mcp",
  "args": [
    "--root", "/absolute/path/to/bibliomatics",
    "--plan", "examples/quickstart/verification.json",
    "--run-dir", "build/inspection-demo",
    "--edition", "quickstart",
    "--allow", "get_book_overview,list_sections,get_section,search_manuscript"
  ]
}
```

Use a fresh current run before deliberately tampering with its reports. The configuration is an illustrative command/arguments object, not a verified configuration for any named client. The operator can explicitly select all read tools with `--allow all-read`. No execution, writes or publishing operations are registered. The client cannot change the bound workspace, plan, run or edition.

Fixed overview, evidence and quality resource URIs are registered only when the corresponding tools are enabled. Receipt-scoped section and concept resource templates are also registered when the matching tools are allowed. Use `booktool://workspace/receipts/{receipt}/sections/{node}` with the receipt digest and decimal node index, or `booktool://workspace/receipts/{receipt}/concepts/{id}` with unpadded base64url UTF-8 concept ID. They return the first bounded page; use the corresponding tool with its cursor for continuation. Wrong receipt identities fail closed. No URI opens a filesystem path. Results include the versioned shared-service envelope as structured content and JSON text. Non-current evidence is an inspection result, not permission to rebuild. Errors contain safe classified messages. All text is untrusted.

Limits: 64 KiB inbound protocol frame, 8 KiB tool arguments, 2 MiB encoded result before protocol representation, one concurrent service call, 30-second cooperative query deadline, plus core evidence limits. No remote server, multi-tenant sandbox or named-client compatibility claim.

See the [SDK decision](../docs/decisions/0001-mcp-sdk.md) and [A1 roadmap](../docs/agent-roadmap.md). The pinned module lock is committed; CI checks it with go mod tidy and go mod verify. SDK client subprocess tests cover current and legacy protocol revisions, structured results, resources, parity and denial/stale behavior. CI exercises the actual stdio executable on Linux, macOS and Windows and compares every tool response with the CLI envelope on the small real book on Linux. The original 23-tool catalog passed native Linux/macOS/Windows checks and public fixture CLI parity ([47090973260](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973260)). The subsequent 27-tool graph-enabled checkpoint passed the native host matrix, packaging and package verification ([47202770239](https://github.com/blackwell-systems/bibliomatics/actions/runs/47202770239)) and merged at 86127b7. The optional candidate packaging job builds six targets and emits checksums, build identity, module/dependency lists and a conservative license-notice inventory, gated on the native host matrix. The six-target package and independent stdio/resource checks passed. Named-client runtime testing, applicable official stdio conformance if available, and redistribution review remain acceptance work.

Candidate artifacts are separate from core releases. The `bibliomatics-mcp-candidate` workflow artifact is not a public release; verify `SHA256SUMS` and the commit in `BUILD-INFO.txt` before trying it. See [release policy](../docs/releases.md).

An independent standard-library JSON-RPC client additionally checks the legacy wire handshake, tool discovery, malformed and duplicate arguments, bounded frames, clean stdout and shutdown. The [official conformance server harness](https://github.com/modelcontextprotocol/conformance) currently accepts an HTTP URL; it does not directly exercise this local stdio executable. Do not treat SDK-client or raw-wire tests as official harness certification. See [MCP interoperability](../docs/mcp-interoperability.md).

For copy-and-paste configuration examples for Claude Code, Codex, Cursor and VS Code, see [client setup](../docs/mcp-clients.md). Their configuration formats have been reviewed against upstream docs; named-client runtime tests are still outstanding.

G1 adds `resolve_section_reference`, `get_print_index`, `get_pdf_destinations`, and `compare_pdf_editions` to the explicit tool catalog; `all-read` includes the new read-rendered capability. No binary PDF resource is exposed. The added tools passed the native matrix and CLI parity checks; the small quickstart intentionally lacks PDF reports.

G1 dependency-edge and scoped API declaration-search tools are part of the verified 23-tool catalog. Local raster preview is intentionally not an MCP tool: agents can inspect recorded index and edition metadata without receiving page image bytes. Named-client runtime and redistribution gates are unchanged.

The controlled parser manager is internally verified but not exposed by this adapter. No MCP execution, job mutation or recovery tools exist. Manuscript edits, A4 proposals, review decisions and revision application are not registered tools. Read permissions cannot grant execution authority. See [controlled verification](../docs/controlled-verification.md).


### Editorial engineering (ED6 read-only preview)

Two additional read-only tools expose the same service operations as `inspect` and Studio:

- `get_references` (`references`) classifies recorded cross-reference events per destination: resolved, pending (declared but not yet written, with any declared owner label), unresolved, interdocument and unclassified. Optional exact `filter` target, `limit` and `cursor`.
- `get_section_readiness` (`section-readiness`) reports per-section recorded facts and existing-release-rule blockers with actionable IDs, plus unattributed rows and book-level facts. Optional exact section-anchor `filter`, `limit` and `cursor`. It requires the sections, coverage, diagnostics and editorial grants; it never returns a score or approval. When the receipt includes a sealed review report (ED5), each section also carries its recorded review state per role, and book-level facts list reopened and carried-forward findings. These are recorded facts, never acceptance.

Baseline comparison of references stays a CLI operation, because it takes a local report path and the adapter accepts no paths.

### Native knowledge graph (K6 accepted read-only preview)

Four additional read-only tools: `get_knowledge_overview`, `list_knowledge_nodes`, `get_knowledge_neighborhood`, `get_knowledge_impact`. Obtain the current receipt digest and graph digest from overview. Use both with subsequent calls; node labels come from canonical paging. Neighborhood takes `start_kind`, `start_key`, optional `start_namespace`, `direction`, optional `predicate`, and explicit optional limits. Impact accepts one relative dependency label as `filter`. These are bounded projections, not verification or release approval. Explicit graph-tool allowlisting grants combined component reads internally but no additional tool registration. No graph execution or arbitrary file access. See [roadmap](../docs/knowledge-graph-roadmap.md). Native/packaging acceptance passed at the graph checkpoint; named-client runtime and redistribution review remain outstanding.
