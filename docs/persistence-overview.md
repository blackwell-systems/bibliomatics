# How jobs survive a restart

The controlled parser manager records job identity, history, reservations and results independently of the process that executes them. The default stores this information on a private local filesystem. Reopening does not automatically rerun abandoned work: interrupted jobs require operator reconciliation.

```mermaid
flowchart TD
  O[Exclusive operator] --> L[Authoritative job ledger]
  L --> S[Durable state generations]
  L --> A[Immutable result artifacts]
  L --> W[Host-local scratch]
  S --> F[Filesystem default]
  S -. Accepted experimental .-> Q[SQLite]
  S -. Accepted local owner .-> P[PostgreSQL]
  S -. Transport contract only .-> Y[DynamoDB]
  A --> R[Local result files]
  A -. Transport contract only .-> Z[S3]
  W --> D[Work and recovery directories]
```

State records what was admitted and what happened. Artifacts retain verified result bytes. Scratch supports temporary execution and recovery; uncertain scratch must not be removed speculatively. Durable acknowledgment must precede a successful response. An uncertain transaction stops dispatch until authoritative state and runtime effects are reconciled.

SQLite is available as a separately built experimental Linux/CGO jobs-only executable, with explicit selection and a dedicated ext4 Docker profile. The internal SQLite rootless Podman integration is not exposed by that executable. PostgreSQL storage, internal local-owner Docker manager, active-attempt disconnect recovery and separate jobs-only executable are accepted experimentally. AWS DynamoDB/S3 request contracts and offline export/inert staging are merged; the bounded AWS session and internal one-way filesystem-to-SQLite cutover passed combined regression and are merged at restricted experimental scope; no live AWS acceptance, cross-host ownership or public migration command.

For exact contracts and evidence: [persistence contract](persistence-contract.md), [provider design](persistence-providers.md), [roadmap](persistence-roadmap.md), [operator recovery](operator-jobs.md).

The separate SQLite Docker profile has passed dedicated ext4 pressure tests. Its page ceiling and conservative headroom diagnostics do not constitute a universal physical storage guarantee. No default CLI selection is enabled.

The optional [SQLite jobs-only executable](../storage/sqlite/CLI-PREVIEW.md) has passed its restricted experimental build and real execution checks. The default CLI still uses filesystem state only. No supported distribution or migration is approved.

PostgreSQL has passed native connection termination, permanent-relation, restricted-role, TLS, local owner-marker and active parser disconnect recovery; see [roadmap](persistence-roadmap.md). The database advisory lock is not distributed runtime fencing.

The [separate PostgreSQL operator](../storage/postgres/CLI-PREVIEW.md) is now a verified experimental jobs-only executable. The default CLI remains filesystem-only; no supported production deployment or migration command.
