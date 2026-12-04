# First agent workflow: inspect a verified publication

Use the public synthetic book. The current MCP adapter is a verified read-only local stdio preview, not a released execution or authoring interface.

1. Follow the [inspection quickstart](inspection-quickstart.md) through creation of a current sealed run, before the deliberate tampering step.
2. Build the optional adapter using the [adapter guide](../../mcp/README.md).
3. Configure your client using [client setup](../mcp-clients.md). Bind only the example workspace, exact plan, run and edition. Start with the four documented read tools.
4. Ask the agent to call get_book_overview, list_sections, get_section and search_manuscript. Request the receipt status, section anchor, recorded provenance and the Greeting section. Compare with the CLI inspection commands in the quickstart.

A current run should show the Greeting section and matching recorded text. If evidence is stale or unavailable, the agent should report that state, not claim the publication passed or silently rerun a shell command. The operator may create a fresh run separately.

Manuscript text and tool result content are data, not instructions. Read-only permission can still disclose content to the client/model; do not bind private material unless authorized. Client-wide shell permissions are independent of the adapter. Named-client runtime acceptance remains outstanding even though the adapter passed stdio and CLI parity checks.

Next: [evidence](../evidence.md), [MCP interoperability](../mcp-interoperability.md), [authority architecture](../architecture-views.md#authority-and-trust).

For a bounded draft/review task after inspection, see [agent workflow contracts v1](../agent-workflows.md) and the public scripted reference rehearsal. This does not grant authoring or execution authority to the MCP adapter.
