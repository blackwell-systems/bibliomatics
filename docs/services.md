# Application services (A0, in progress)

The first read-only slice in internal/service binds a service instance to an operator-selected workspace, evidence plan, run and explicit allowlist of read capabilities. The CLI's evidence verification, bound quality and inspect command invoke this layer. There is no HTTP/MCP adapter or execution service yet.

| Operation | Permission | Result |
| --- | --- | --- |
| Evidence | read_evidence | Existing evidence verification result |
| Quality | read_quality | Existing bound stage summary |
| Sections | read_sections | Versioned section metadata page |

Typed errors distinguish invalid input, denial, unavailable data, stale snapshot identity, cancellation and infrastructure errors. Ordinary stale/failed/incomplete evidence is structured data rather than an infrastructure exception. Adapters must decide how much diagnostic detail to disclose; current error text is trusted-local CLI information, not a remotely safe error payload.

Sections reads only document.json inside the bound artifact directory after checking the receipt, then verifies the receipt again before returning. It requires a semantic parser snapshot and does not infer precise source positions or return raw source contents. Section node indices are stable within the receipt, not across edits. Limit 1–100; a continuation supplies the previous receipt digest and offset. No arbitrary file path, shell command, or write is accepted by a query. Oversized section fields fail rather than truncate silently.

Evidence hashing supports context cancellation between reads. Section iteration checks cancellation; existing JSON decode and quality summary internals are synchronous and not preemptible. Each query rechecks declared inputs and artifacts. Large-book caching, full response budgets, diagnostics/concept/coverage queries, and general operation-service extraction remain A0 work; benchmark before adding caching that could weaken freshness. Trusted local race and receipt limitations remain unchanged. Do not treat this slice as a hardened multi-tenant service.
