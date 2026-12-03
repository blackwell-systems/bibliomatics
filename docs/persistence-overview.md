# How jobs survive a restart

The controlled parser manager records job identity, history, reservations and results independently of the process that executes them. The default stores this information on a private local filesystem. Reopening does not automatically rerun abandoned work: interrupted jobs require operator reconciliation.

```mermaid
flowchart TD
  O[Exclusive operator] --> L[Authoritative job ledger]
  L --> S[Durable state generations]
  L --> A[Immutable result artifacts]
  L --> W[Host-local scratch]
  S --> F[Filesystem default]
  S -. Experimental internal integration .-> Q[SQLite]
  A --> R[Local result files]
  W --> D[Work and recovery directories]
```

State records what was admitted and what happened. Artifacts retain verified result bytes. Scratch supports temporary execution and recovery; uncertain scratch must not be removed speculatively. Durable acknowledgment must precede a successful response. An uncertain transaction stops dispatch until authoritative state and runtime effects are reconciled.

SQLite has passed experimental internal manager tests with Docker and rootless Podman. It is not a public backend choice. PostgreSQL storage-only and DynamoDB/S3 request-contract implementations are merged as experimental modules; no cross-host ownership or cloud deployment is accepted. Offline export and inert migration staging are merged; activation and public selection require explicit safe cutover.

For exact contracts and evidence: [persistence contract](persistence-contract.md), [provider design](persistence-providers.md), [roadmap](persistence-roadmap.md), [operator recovery](operator-jobs.md).

A separate internal SQLite Docker profile has passed dedicated ext4 pressure tests. Its page ceiling and conservative headroom diagnostics do not constitute a universal physical storage guarantee. No default CLI selection is enabled.

The optional [SQLite jobs-only executable](../storage/sqlite/CLI-PREVIEW.md) has passed its restricted experimental build and real execution checks. The default CLI still uses filesystem state only. No supported distribution or migration is approved.

PostgreSQL storage-only hardening has now passed native connection-termination, permanent-relation, restricted-role and verified TLS acceptance. The database advisory lock is not distributed runtime fencing.
