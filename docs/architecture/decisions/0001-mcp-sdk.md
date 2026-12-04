# ADR 0001: Use the official Go MCP SDK in an optional module

**Status:** Accepted design decision; implementation pending A1.

## Context

The core is a standard-library-only Go module with verified shared inspection services. A local stdio adapter could be written using Go's JSON, I/O and concurrency primitives, but MCP protocol negotiation, schema handling, evolving semantics and client interoperability would become ongoing project obligations. The toolkit is a publishing product, not a general-purpose protocol SDK.

## Decision

Use the [official Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk) in a nested optional module. Pin a reviewed version and checksums when implementing A1. Build a separate native executable from the same core revision. Keep the root CLI independently dependency-free; no SDK imports in the root module. Use the shared service for authorization, snapshot identity, result semantics and limits; protocol annotations are not authorization.

## Alternatives considered

| Option | Tradeoff |
| --- | --- |
| Hand-written stdio protocol | Zero additional dependencies, but the project must maintain protocol semantics and verify interoperability independently. |
| SDK in root module | Simplest module arrangement, but adds dependencies to every core consumer. |
| SDK in optional module (selected) | Independent core, mature protocol implementation and simpler distribution; requires explicit cross-module CI and licensing review. |

## Acceptance

Test the negotiated revisions with an independent SDK client and applicable [official conformance scenarios](https://github.com/modelcontextprotocol/conformance). Test installation and real configurations for target clients, including Claude Code, Codex, Cursor and VS Code, before advertising support. Publish target-host smoke results, checksums and dependency notices. Keep stdout protocol-only, limit concurrency and request size, apply deadlines and deny arbitrary paths, writes and execution.

No current client compatibility or SDK version is asserted. Reconsider the decision only with measured interoperability, maintenance and distribution evidence.
