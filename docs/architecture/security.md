# Trust and safety boundaries

Bibliomatics is a trusted-local technical publication toolkit. It is not a general-purpose sandbox and does not grant an agent authority to execute arbitrary code. The root module is standard-library-only. Operator-controlled configuration, local toolchain selection, the source checkout, and review approvals are trust inputs.

## Operation boundaries

| Operation | Boundary | Remaining risk |
| --- | --- | --- |
| Ordinary manuscript parser | Local trusted Docker image, no network, read-only checkout and extractor mounts, non-root host UID when available, no additional capabilities, resource limits, deadline and bounded output | Docker daemon and host are trusted; same checkout files are readable; cleanup depends on daemon responsiveness |
| Controlled parser jobs | Explicit Linux operator authority, staged immutable inputs, restricted Docker or explicitly bound rootless Podman runtime, durable job identity, cancellation and fail-closed reconciliation | Only the reviewed profiles are accepted; runtime/host trust and provisioning limits remain; no public multi-agent execution |
| Source and dependency paths | Root-relative portable paths, reject escapes and symlinks, validate parser-reported paths against consumed sources | Not race-free against a concurrent hostile writer; does not detect arbitrary hard-link aliases |
| Concept and document analysis | Explicit graph, node, event and aggregate snapshot limits | Limits are not a proof of constant memory or CPU consumption |
| Example execution | Explicit registration and opt-in execution, validated working directory, direct argv, timeouts and bounded output | Commands can read or write host files, use network and launch descendants |
| Rendering/cache | Explicit trusted command, staging output and input fingerprints | Renderer and its dependencies are trusted; arbitrary commands are not isolated |
| Parse snapshot reuse | Opt-in operator directory and explicit policy; records bound to root, entry, attributes, image ID, extractor, toolkit and every input digest or absence; atomic writes; never used by release or baseline checks | Records are not authenticated: a writer to the directory can forge one; records hold manuscript text and the absolute checkout path |
| Evidence receipts | Fresh run directory, declared input and output fingerprints, recorded exit status | Not signatures; no inference of undeclared inputs or protection from malicious receipt writers |
| PDF verification | Trusted local PDF inputs and installed verification utilities | External PDF readers are not sandboxed by bibliomatics |
| Read-only shared inspection | Fixed operator binding, explicit capabilities, receipt-bound reads, per-request evidence and response limits; no implicit execution or writes | No hostile-writer isolation, cross-request quotas or transport security; reports can contain sensitive text |
| Publication approval | Never inferred from automated checks | Maintainer must review actual artifacts and authorize any release |

The parser container is not a secure multi-tenant execution service. A root operator runs the parser with UID 0 inside its restricted container. Do not mount credentials, home directories or unrelated source trees. Use disposable checkouts and keep private evidence artifacts private.

Example, evidence-plan and renderer commands inherit the trusted operator's environment. Do not run commands registered by an unreviewed manuscript. Timeout and output limits are not process-tree isolation. Future agent execution must use a separate operator-approved isolation policy as described in [the agent roadmap](../agent-roadmap.md).

## Distribution boundary

The release workflow packages the six native bibliomatics binaries, project Apache-2.0 license, Go toolchain license and PATENTS notice when present, build identity, per-target dependency lists, additional Go source notices and checksums. It does not package Docker images, Ruby gems, browser binaries, Node modules, fonts, PDF utilities or generated consumer publications. The public publishing CI separately installs and records its renderer dependencies. The embedded Ruby and CSS assets are part of the project source and must be included in the source/notice review.

Before any public tag, explicitly review source provenance and redistribution terms for the precise toolchain and packaged files. The existence of license files in an artifact is not a completed legal or license audit. The core package does not include the optional MCP adapter or SDK. The nested adapter has its own pinned module graph and must receive separate distribution and dependency-notice review. The current packaging gate must not be interpreted as legal clearance.

Report security issues privately to the maintainer rather than posting credentials, private manuscript text or executable exploit material in public issue reports.

See [A0 acceptance](../a0-acceptance.md) for the residual risks and required adapter gates. Follow the [security policy](../../SECURITY.md) for private reporting.

G1 precomputed raster previews are read-only, receipt-bound PNG projections, not live PDF execution or a general file server. The next execution boundary is defined in [controlled verification](controlled-verification.md). No execution-enabled agent or browser endpoint exists yet.

The separate controlled parser manager has accepted restricted Docker and explicit rootless Podman foreground profiles, durable recovery, same-engine daemon outage/restart and internal multi-slot resource-envelope tests. These do not establish arbitrary-code isolation or unrestricted whole-host guarantees. The CLI preview is single-slot; MCP and Studio remain read-only. See [controlled verification](controlled-verification.md), [operator jobs](../operator-jobs.md), [parallel execution](parallel-execution.md) and [persistence](../persistence-overview.md).

## Optional durable state providers

The default CLI remains filesystem-only. The separate experimental SQLite Linux/CGO jobs-only executable requires explicit selection and a dedicated ext4 Docker store; the page ceiling and conservative admission headroom do not reserve disk blocks or guarantee whole-host containment. PostgreSQL's accepted internal manager requires the reviewed local owner identity, TLS and restricted database role. Its separate executable and active-attempt connection-loss recovery are not accepted. Do not copy a store, replace an owner marker, reconnect automatically or infer runtime fencing from a database advisory lock. AWS request contracts are not live service or IAM acceptance. Migration staging is nonexecuting and cannot grant another owner authority. See [persistence roadmap](../persistence-roadmap.md). Database administrators and trusted local launchers remain in the trust boundary; no multi-tenant or cross-host execution claim.
