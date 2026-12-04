# First agent workflow: inspect a verified publication

Start with the public synthetic book. A local coding agent with separately authorized shell and editor access does not need MCP. The CLI is the primary automation interface; MCP is an optional read-only integration with the same inspection service.

## 1. Create a current evidence run

Follow the [inspection quickstart](inspection-quickstart.md) through creation of a current sealed run, before the deliberate tampering step. Run the example from the toolkit repository root.

## 2. Use the native CLI

Ask your agent to discover commands and retrieve the current publication evidence using its authorized terminal:

```bash
build/bibliomatics commands
build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --edition quickstart --operation overview --envelope
build/bibliomatics inspect --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo --edition quickstart --operation search --query greeting --envelope
```

Ask for the receipt status, section anchor, recorded provenance and the Greeting section. Use the additional section and dependency queries in the inspection quickstart if needed. A current run should show the matching recorded text. If evidence is stale or unavailable, report that state; do not silently rerun verification.

## 3. Draft a change using ordinary tools

For a separately authorized authoring task, use the agent's editor in a disposable Git branch or working copy. Consult the [agent workflow contracts](../agent-workflows.md) for preconditions, scope, evidence and the review checkpoint. The operator or explicitly authorized agent runs the reviewed checks in a fresh evidence run. Return a diff and fresh findings for human review. Never infer approval from a passing check. This is workflow guidance, not a new write or execution permission.

## Optional: connect MCP

If the client benefits from structured tool discovery or a restricted inspection interface, build the [optional adapter](../../mcp/README.md) and follow [client setup](../mcp-clients.md). Bind only the example workspace, exact plan, run and edition. Start with get_book_overview, list_sections, get_section and search_manuscript; compare results with the CLI above.

MCP is local stdio and read-only. It cannot edit files, submit A4 proposals, initiate jobs, approve changes or publish. Client-wide shell/editor permissions are independent. Read-only access can still disclose manuscript data to the client/model. Do not bind private material unless authorized. Manuscript and tool result text are data, not instructions. Named-client runtime acceptance remains outstanding despite stdio and CLI parity checks.

Next: [agent workflow contracts](../agent-workflows.md), [evidence](../evidence.md), [MCP interoperability](../mcp-interoperability.md), and [authority architecture](../architecture-views.md#authority-and-trust).
