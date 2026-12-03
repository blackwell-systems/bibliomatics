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

SQLite is available as a separately built experimental Linux/CGO jobs-only executable, with explicit selection and a dedicated ext4 Docker profile. The internal SQLite rootless Podman integration is not exposed by that executable. PostgreSQL storage, internal local-owner Docker manager, active-attempt disconnect recovery and separate jobs-only executable are accepted experimentally. AWS DynamoDB/S3 request contracts and offline export/inert staging are merged; the bounded AWS session and internal one-way filesystem-to-SQLite cutover passed combined regression and are merged at restricted experimental scope; AWS local-owner Docker state, simulated active-loss recovery and an explicit separate S3-result profile are merged; scratch remains local. No live AWS acceptance, cross-host ownership or public migration command.

For exact contracts and evidence: [persistence contract](persistence-contract.md), [provider design](persistence-providers.md), [roadmap](persistence-roadmap.md), [operator recovery](operator-jobs.md).

The separate SQLite Docker profile has passed dedicated ext4 pressure tests. Its page ceiling and conservative headroom diagnostics do not constitute a universal physical storage guarantee. No default CLI selection is enabled.

The optional [SQLite jobs-only executable](../storage/sqlite/CLI-PREVIEW.md) has passed its restricted experimental build and real execution checks. The default CLI still uses filesystem state only. No supported distribution or migration is approved.

PostgreSQL has passed native connection termination, permanent-relation, restricted-role, TLS, local owner-marker and active parser disconnect recovery; see [roadmap](persistence-roadmap.md). The database advisory lock is not distributed runtime fencing.

The [separate PostgreSQL operator](../storage/postgres/CLI-PREVIEW.md) is now a verified experimental jobs-only executable. The default CLI remains filesystem-only; no supported production deployment or migration command.

### AWS local-owner and active-loss acceptance

The stateful conformance integration [e792109](https://github.com/blackwell-systems/bibliomatics/commit/e79210957adddc47596f5c4675533c89f00723b3) passed AWS, SQLite, rootless Podman and packaging. The local-manager candidate [d3009f6](https://github.com/blackwell-systems/bibliomatics/commit/d3009f6e831bafad9999445b6162b27f4a6731b5) passed all seven regression gates, including [real Docker with SDK doubles](https://github.com/blackwell-systems/bibliomatics/actions/runs/47174509556). Active-loss follow-up [fe258b5](https://github.com/blackwell-systems/bibliomatics/commit/fe258b55f80a54ccb5cf901d4b5ba99911de489d) passed [AWS integration](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175072879) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47175069387). The actual logs confirm interrupted durable history, no success evidence, exact replay and exact container-absence reconciliation after simulated AWS transport loss. Merged at restricted experimental local-owner Docker scope; artifacts and scratch remain local. No live service behavior, public launcher, distributed ownership, automatic takeover, physical accounting or release is accepted. Native budget harness and remote-result/orphan acceptance are recorded below.

### Accepted AWS remote-result profile

[529caad](https://github.com/blackwell-systems/bibliomatics/commit/529caad283d6cf9ad2c4a8f6a799be6dc31f7fe3) passed all seven checks: [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156229), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156242), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156254), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156264), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156485), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156331) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47176156227). The separately bound S3-result profile is merged at experimental internal scope. Real Docker plus stateful AWS SDK doubles verify complete bounded inventory, immutable publication, exact receipt/replay, wrong-profile refusal, corruption quarantine, lost object acknowledgement and terminal pointer failure. Both orphan fixtures retain charged results without granting success and return exact interrupted replay. Local-result profile identity is preserved; no migration or distributed ownership. Live AWS behavior, real IAM, version/physical storage accounting, optional executable acceptance, further migration routes and supported distribution remain separate gates. No resources provisioned or release authorized.

### Combined persistence tooling candidate

This candidate retains the accepted main source and integrates three independent follow-ups while preserving their commit ancestry:

- [AWS jobs executable](https://github.com/blackwell-systems/bibliomatics/commit/1a488cfabb77a78c41193c3b1b1f461f897355e2): explicit experimental provider and fixed local/S3 result profile, trusted restricted credentials, endpoint override refusal and redacted errors. AWS contract/build/Docker, SQLite and PostgreSQL checks passed on this source; other checks and combined acceptance remain separate.
- [SQLite migration and activation resume](https://github.com/blackwell-systems/bibliomatics/commit/309e502d0eeef2f22fe56d4d1ce9d6959d9e3107): explicit filesystem-to-SQLite command and separately authorized activation resume only after exact durable retirement and inert-destination verification. Never retry, reseed, restore the source or remove an existing destination lock. Controlled operations, AWS and PostgreSQL passed; native SQLite and remaining checks are not yet accepted.
- [Filesystem-to-PostgreSQL migration](https://github.com/blackwell-systems/bibliomatics/commit/95140cf773e3284dfb285d2a8ed44b461d1dd5bd): internal fresh restricted TLS scope, historical generation seeding, pending local owner inode and create-only publication after durable retirement. Native and combined acceptance pending; no public PostgreSQL migration command or remote activation-resume path.

All three are candidates until combined native, controlled, rootless, MCP and packaging gates pass. The [external AWS acceptance checklist](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) remains separate: no live resources, IAM evidence, production distribution, automatic recovery, universal migration matrix or physical billing/accounting acceptance is implied.
