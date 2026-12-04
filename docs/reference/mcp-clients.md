# Configure a local MCP client

**Development preview.** These examples use the published client configuration formats reviewed on 2026-12-02, but do not establish named-client compatibility. See the [verification matrix](../mcp-interoperability.md). Start with the synthetic public example, not a private manuscript.

MCP is optional. If your agent already has authorized terminal access, the [CLI-first agent workflow](../getting-started/first-agent-workflow.md) requires no adapter. This guide is for clients that benefit from read-only tool integration; connecting MCP does not grant file editing or job execution.

## Prepare Bibliomatics

Follow the [inspection quickstart](../inspection-quickstart.md) through the creation of a current run, before the deliberate tampering exercise. Build the adapter using the [source-build guide](../../mcp/README.md). If you previously tampered with the example run, create a fresh run and adjust the run directory below.

The examples assume the repository is located at /absolute/path/to/bibliomatics. Replace that placeholder everywhere, including the executable path. On Windows use the absolute native executable path with .exe, and escape backslashes in JSON or TOML strings. If your agent runs inside WSL, a dev container, or on another machine, both the binary and the bound workspace must exist in that execution environment. Do not bind a broad home directory.

The server requires no API key. The agent client and model service may have their own authentication and data handling requirements. Read-only access is still disclosure of manuscript data to the client.

## Claude Code

From the intended project directory, use the local-scope registration command. The double dash separates client options from server arguments.

```bash
claude mcp add --transport stdio bibliomatics -- \
  /absolute/path/to/bibliomatics/build/bibliomatics-mcp \
  --root /absolute/path/to/bibliomatics \
  --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo \
  --edition quickstart \
  --allow get_book_overview,list_sections,get_section,search_manuscript
claude mcp list
```

Review the connection in the client's MCP panel. See the [Claude Code MCP documentation](https://code.claude.com/docs/en/mcp) for scope, configuration and lifecycle behavior.

## Codex CLI

```bash
codex mcp add bibliomatics -- \
  /absolute/path/to/bibliomatics/build/bibliomatics-mcp \
  --root /absolute/path/to/bibliomatics \
  --plan examples/quickstart/verification.json \
  --run-dir build/inspection-demo \
  --edition quickstart \
  --allow get_book_overview,list_sections,get_section,search_manuscript
codex mcp list
```

See the [Codex MCP configuration documentation](https://developers.openai.com/codex/mcp). Inspect the resulting configuration; registering a server is not proof that a tool call succeeded.

## Cursor

Merge this entry into the local project's .cursor/mcp.json or the appropriate user configuration. Do not replace unrelated existing entries.

```json
{
  "mcpServers": {
    "bibliomatics": {
      "command": "/absolute/path/to/bibliomatics/build/bibliomatics-mcp",
      "args": [
        "--root", "/absolute/path/to/bibliomatics",
        "--plan", "examples/quickstart/verification.json",
        "--run-dir", "build/inspection-demo",
        "--edition", "quickstart",
        "--allow", "get_book_overview,list_sections,get_section,search_manuscript"
      ]
    }
  }
}
```

See the [Cursor coding-agent MCP guide](https://cursor.com/guides/coding-agent-mcp). Review the server and enable only the required tools.

## VS Code with Copilot

Use the intended Copilot session's MCP server setup in the Agent Customizations editor. The current native Copilot configuration uses a top-level mcpServers object, rather than the legacy editor-managed servers object. Select the appropriate user or workspace configuration destination, and merge the following entry:

```json
{
  "mcpServers": {
    "bibliomatics": {
      "type": "stdio",
      "command": "/absolute/path/to/bibliomatics/build/bibliomatics-mcp",
      "args": [
        "--root", "/absolute/path/to/bibliomatics",
        "--plan", "examples/quickstart/verification.json",
        "--run-dir", "build/inspection-demo",
        "--edition", "quickstart",
        "--allow", "get_book_overview,list_sections,get_section,search_manuscript"
      ],
      "tools": ["get_book_overview", "list_sections", "get_section", "search_manuscript"]
    }
  }
}
```

See the [VS Code MCP configuration reference](https://code.visualstudio.com/docs/agents/reference/mcp-configuration) for current destination and harness distinctions. The adapter's startup allowlist is enforced independently of client-side visibility and approval settings.

## First useful interaction

Ask the agent to call get_book_overview and list_sections, and report the entry, receipt status and section anchors. Ask for the Greeting section using its node index and receipt digest. Then ask it to search for greeting. A current receipt should return the recorded text and provenance; it is not approval to publish.

If verification is stale or unavailable, the agent should report that state and ask the operator to create a fresh run. It must not invoke an unrelated shell tool to bypass the read-only contract. The adapter does not provide run_examples or publishing tools. Client-wide shell permissions remain separate.

## Troubleshooting

Run the binary with --help from the actual client execution environment to check its path. Use the CLI's inspect command with the same root, plan, run directory and edition to diagnose evidence problems. A stdio server started directly may appear to wait because it is reading protocol messages. Do not redirect stderr into stdout. Review the client connection logs and its trust settings. See [general troubleshooting](../troubleshooting.md).

Record the client version, OS and architecture, exact toolkit commit and observed discovery and call results when reporting integration problems. Remove private manuscript content and paths from reports.
