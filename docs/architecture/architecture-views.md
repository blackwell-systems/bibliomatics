# Architecture views

Start here for a conceptual map of the system. The [implementation architecture](architecture.md) describes packages and detailed contracts. Solid paths show implemented or verified preview behavior; dashed paths show experimental or planned work as labelled.

## System context

```mermaid
flowchart LR
  A[Author and editor] --> W[Publication workspace]
  CI[Trusted CI] --> B[Bibliomatics CLI]
  W --> B
  B --> T[Selected parser and language runtimes]
  B --> R[Consumer renderer and PDF tools]
  B --> E[Recorded verification evidence]
  E --> I[Read-only inspection]
  I --> A
  I --> G[Agent via optional MCP]
  E --> H[Human review and release decision]
```

Bibliomatics works alongside Git, editors and existing renderers. It does not own the manuscript or release decision.

For how a prepared edition becomes verified PDFs (render-cache scheduling, `units`, `appearances`, the renderer driver, PDF checks and receipts), and where each shortcut is checked against an independent render, see the [rendering and verification pipeline](architecture.md#rendering-and-verification-pipeline).

## Component architecture

```mermaid
flowchart TD
  W[Declared workspace inputs] --> P[Parser-derived semantic snapshot]
  P --> V[Validation and policy]
  P --> C[Concept graph]
  P --> D[Dependency analysis]
  P --> I[Inventory and coverage]
  W --> X[Trusted example and rendering plans]
  V --> E[Evidence and quality]
  C --> E
  D --> E
  I --> E
  X --> E
  E --> S[Shared inspection service]
  S --> CLI[CLI]
  S --> UI[Studio preview]
  S --> MCP[MCP preview]
```

## Controlled execution

```mermaid
flowchart TD
  O[Trusted Linux operator] --> A[Admission and input identity]
  A --> L[Durable ledger and reservations]
  L --> W[Immutable staged inputs]
  W --> R[Restricted parser backend]
  R --> D[Docker default]
  R --> P[Explicit rootless Podman]
  D --> V[Validate result]
  P --> V
  V --> I[Immutable result]
  I --> S[Durable terminal success]
  R --> U[Uncertain attempt]
  U --> Q[Stop and reconcile]
```

Only the reviewed parser profile has this isolation contract. Registered example and renderer commands follow the separate trusted-local model. The public operator is a foreground single-slot preview; internal parallel verification is not public scheduling.

## Persistence

See [how jobs survive a restart](../persistence-overview.md) for the ledger, state, artifact and scratch boundaries. The default is local filesystem. The separate SQLite jobs-only executable and the internal PostgreSQL local-owner manager are verified experimental alternatives. PostgreSQL CLI and active-attempt recovery are blocked; DynamoDB/S3 are transport contracts only. See the [current persistence roadmap](../persistence-roadmap.md).

## Authority and trust

```mermaid
flowchart TD
  M[Untrusted manuscript and reports] --> I[Inert structured inspection]
  G[Agent with explicit read allowance] --> I
  I --> E[Receipt-bound findings]
  O[Trusted operator] --> X[Explicit permitted execution]
  X --> E
  G -. Planned reviewed proposals .-> H[Human review]
  E --> H
  H --> A[Human-controlled edits and approvals]
  A --> P[Publication decision]
```

Read access does not grant execution, write, editing or publication authority. A green check is evidence, not approval. See [security](security.md), [agent roadmap](../agent-roadmap.md) and [evidence](../evidence.md).
