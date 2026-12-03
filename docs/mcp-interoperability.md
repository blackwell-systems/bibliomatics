# MCP interoperability and acceptance

The optional MCP adapter is a local stdio server using the pinned official Go SDK. It is not a remote HTTP service and does not expose authentication, execution, mutation or publication capabilities.

## Evidence

- Linux and macOS native SDK-client tests, and Linux real-book parity for all 17 tools: [47038430306](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47038430306).
- Windows initially failed the formatting gate because checkout line endings were not fixed; explicit LF rules restored the native matrix on [47038592621](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47038592621).
- SDK client subprocess tests explicitly request protocol revisions 2025-11-25 and 2026-07-28. Section/concept resources, independent raw JSON-RPC stdio framing and shutdown, malformed arguments and oversized frames passed on all three native hosts and the package verification job ([47039016331](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47039016331)). The core rehearsal also passed. Client configuration documentation passed both workflows on 51db3d4; named-client runtime tests remain outstanding.

## Official conformance scope

The upstream [conformance framework](https://github.com/modelcontextprotocol/conformance) documents server testing via an HTTP URL. Its full server requirement sets include HTTP transport and OAuth-related requirements outside this adapter's deliberately local stdio scope. Do not start a production HTTP service, expand authority, mark scenarios as expected failures, or claim a conformance tier to obtain a green badge.

The relevant acceptance evidence for this stdio adapter is real transport-level testing against the SDK and an independent JSON-RPC client, plus actual target-client tests. Track upstream stdio support and apply applicable official scenarios when they can exercise the shipped interface directly. A future HTTP adapter needs its own threat model and conformance gates.

## Named clients

Target clients are Claude Code, Codex, Cursor and VS Code. These are targets, not compatibility claims. The [adapter guide](../mcp/README.md) contains startup requirements, and [client configuration examples](mcp-clients.md) cover the four target clients. These examples were checked against upstream documentation, not live client executions. Verify the exact client version, OS, config location, protocol revision if observable, tool discovery, an overview/section query, a denied operation and stale receipt behavior before recording a successful integration. Do not require an API key or upload manuscript data just to run a protocol smoke test; a client's own model usage has separate requirements.

| Client | Verified version / OS | Status |
| --- | --- | --- |
| Claude Code | Not recorded | Pending |
| Codex | Not recorded | Pending |
| Cursor | Not recorded | Pending |
| VS Code | Not recorded | Pending |

## Distribution

The optional candidate workflow rehearses six cross-compiled binaries and verifies their checksums and commit identity separately from the core release bundle. The native host matrix does not execute every architecture. Redistribution review and explicit publication authorization remain required.
