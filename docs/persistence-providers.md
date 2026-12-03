# Persistence providers: P3–P5 implementation decisions

Status: design/evaluation, not a supported adapter or a public API. P0–P2 filesystem implementation and initial conformance are accepted. The P3a SQLite prototype is a separate candidate; provider-specific acceptance and integration remain outstanding. The core's standard-library-only filesystem default and single-host runtime ownership remain unchanged.

## Selection and delivery order

| Provider | Role | Decision |
| --- | --- | --- |
| Filesystem | Default state/artifacts | Preserve existing format and exclusive local ownership |
| SQLite | Optional local state | First second-provider candidate, because one bounded canonical generation fits one transaction and the local owner can remain unchanged |
| PostgreSQL | Optional shared state | First relational service evaluation; use the same full-generation contract, not a distributed executor |
| DynamoDB | Optional AWS state | Separate generation-pointer design required; do not claim drop-in support |
| S3 | Optional immutable artifacts | First remote artifact candidate, independently of state provider |

Select a driver only after the provider-facing context-aware transaction/session interface and conformance requirements are reviewed. Optional modules pin driver/SDK versions, checksums, redistribution notices and independent packaging. No driver or SDK in the root module. No transport can choose a backend, credentials or an endpoint.

## P3: state persistence

### Common protocol

Each explicitly provisioned scope has immutable store identity, configuration identity, canonical generation bytes, exact generation digest, and monotonic revision. A writer must hold the current owner authority. Compare expected revision, digest and owner identity in the same native transaction that publishes a successor. A stale revision, wrong digest or owner rejects the mutation. Validate canonical bytes and core ledger invariants independently on reads. Initialization requires explicit create-only behavior; never treat missing data in an existing store as a new store.

A database commit error or cancelled context after dispatch is unknown unless definitive nonpublication can be established. Stop dispatch; reacquire or verify owner authority, perform a bounded authoritative read, verify exact old/new identity, and reconcile local runtime effects before permitting any new work. A database lock or token alone cannot stop a container. No automatic ownership transfer after timeout. Use a fixed trusted deployment identity and retain the local runtime scope lock for initial adapters; do not support cross-host failover.

### SQLite

Store the canonical envelope as a BLOB in a single generation row. Retain a private local directory and the independent never-unlinked owner lock; do not use network-mounted SQLite. Candidate durability configuration: rollback journal with synchronous=EXTRA or WAL with synchronous=FULL, selecting and verifying one mode explicitly. The former is a conservative first experiment; measure journal overhead. Verify settings on each relevant connection. Use a native transaction for conditional replacement, reject unexpected row counts, validate exact readback. Represent the full unsigned revision range without silent signed-integer truncation (fixed-width encoding or explicit bounds with refusal and documented migration limits).

Actual acceptance: a real SQLite database under the optional driver, separate process owner contention, process termination before/after transaction commit, journal recovery, read-only/ENOSPC denial, wrong config and same-revision wrong digest, cancellation/lost-response classification, maximum-size envelope, unchanged canonical bytes and receipts, capacity and physical journal accounting. Run the existing runtime acceptance against the real adapter before public selection. Reference: [SQLite atomic commit](https://sqlite.org/atomiccommit.html), [synchronous and journal settings](https://www.sqlite.org/pragma.html#pragma_synchronous).

### PostgreSQL

Use a bounded canonical bytea generation row per store, with explicit create-only initialization and conditional UPDATE over scope, revision, digest, and owner identity. Use a native transaction with durable commit configuration, bound query/connection deadlines, and primary/authoritative reads for outcome resolution. Do not read an asynchronous replica to resolve ambiguity. Verify deployment durability assumptions; do not infer failover durability from a successful statement. Retain local runtime fencing and prevent other hosts from acquiring execution authority. Test real service restart, terminated connection during commit, lock contention, corruption, capacity and explicit refusal on ownership change. Do not share a live operator across hosts in this phase.

### DynamoDB

DynamoDB's 400 KB item limit and 4 MB transaction aggregate limit are smaller than Bibliomatics' existing 8 MiB state envelope ([AWS constraints](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/Constraints.html)). Storing a full generation directly in one item or transaction cannot implement the current contract for all valid inputs.

Evaluate immutable generation payloads (bounded chunks with a verified manifest, or an immutable object) published before an atomic conditional pointer update. The pointer binds configuration, revision, owner and full payload digest. Use strongly consistent pointer reads in the selected single-region scope and verify every byte/chunk before accepting it. Partial uploads may leave unreferenced generations; never promote them, never automatically delete them during ambiguous commits, and account for retained bytes. No global-table/multi-region authority claim. Test real service conditional conflicts, payload limits, missing/corrupt chunks, throttling, lost responses and pointer/payload consistency; local emulators are supplementary, not cloud acceptance.

## P4: immutable S3 artifacts

A result is still canonical job-bound bytes, not a new publication receipt. Use an operator-pinned account/region/bucket/prefix and stable job-to-digest mapping. Prefer a single bounded PutObject with If-None-Match: * and SHA-256 integrity verification; enforce conditional writes by bucket policy and deny deletion/overwriting to the execution role. Object key or ETag alone is not a trusted content digest. Verify actual retrieved bytes and exact expected length before making a terminal success reference durable. On unknown upload outcome, resolve by bounded authoritative read of the exact expected object, never resubmit execution. Equal-byte object existence can resolve physical publication but cannot authorize a new job success. No automatic orphan garbage collection, lifecycle expiration of referenced evidence, or public arbitrary URLs.

State and S3 are not one distributed transaction: write immutable result first; commit its reference only after verified publication; retain/account for unreferenced objects after interruption. Reject absent, malformed, mutated or unexpected inventory. Test real bucket conditional writes, lost acknowledgments, checksum mismatch, missing objects, forbidden overwrite/delete, prefix isolation, quotas/retention, and state commit failure after successful object publication. References: [conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html), [enforcing conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes-enforce.html), [PutObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html).

## P5: explicit selection and offline migration

Do not switch a populated store's backend by editing a config flag. Each store identity binds state backend, artifact backend, deployment scope and canonical configuration. Separate trusted launcher selection from job requests. Require independently accepted adapter combinations before exposing selection.

First implement an offline, read-only export from an exclusively owned, verified, quiescent source. Refuse active jobs, unresolved runtime intent, uncertain commits, quarantine or unaccounted scratch. Export a versioned manifest of canonical generation and artifact bytes, their lengths/digests, configuration identity and source backend identity. Do not export credentials or runtime locks. Export must not mutate source or implicitly approve a migration. A later import requires a new empty destination, bounded validation, exact byte/digest checks, explicit operator authorization, durable artifact publication before state, and source/destination receipt and replay parity. Keep destination nonexecuting until reviewed cutover. No automatic source deletion or rollback by reenabling two owners. A failed import leaves destination unavailable; original remains authoritative until explicit cutover.

Acceptance: wrong manifest/schema/config, duplicate entries, altered bytes, partial destination, interruption at every publication boundary, insufficient capacity, source lock contention, interrupted job refusal, exact idempotency/history preservation, receipt equality, no dual execution authority and documented recovery. Migration tests must use actual accepted providers.

## Gates

P2 conformance and provider-facing ownership/transaction contract review are prerequisites to P3/P4 integration. P3/P4 real-provider tests and P5 explicit cutover acceptance precede a public selection API. Direct OCI and public multi-host scheduling are separate projects.

### P3a/P3b implementation checkpoint

The isolated Linux/CGO SQLite prototype now uses go-sqlite3 v1.14.32 in a separate module, pinned and verified in its dedicated CI. It preserves full unsigned revisions and validates metadata against canonical core bytes. The P3b candidate keeps the manager's stable parent owner lock, uses a distinct provider lock in the reserved state-provider-sqlite-v1 subdirectory, and closes the provider before releasing parent ownership. Default opens refuse the provider namespace and provider opens refuse filesystem generations. The factory is a trusted internal acceptance seam, not public selection. Actual Docker and rootless owner-service integration and a disposable 32 MiB ext4 ENOSPC fixture are candidates awaiting CI. Physical manager demand accounting must separately include SQLite pages, journals, scratch and artifacts; no combined envelope is claimed. No cloud adapters or migration implementation yet.

P3a storage-only acceptance completed on 33a4f01 (SQLite 47143374916, operations 47143374860, packaging 47143375092, MCP 47143375050). The isolated SQLite module is merged as an experimental storage-only implementation. P3b Docker and pressure workflow 47144690151 passed; latest Podman and packaging remain pending at recording. PostgreSQL candidate c16edbf and immutable payload/pointer candidate 29585d5 are on independent branches; no cloud-provider acceptance or migration cutover.

P3b acceptance: e47d1ba passed [SQLite, real Docker and ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47144690151), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47144689859) and [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47144689970). Manager implementation 35ba062 passed [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47144258327) and [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47144259125); subsequent changes are test/workflow/docs only. This is experimental manager integration with the same restricted profiles and local artifact/scratch storage. No CLI selection or integrated bounded-store demand claim. No release. Other provider candidates and P5 remain unaccepted.

## Consolidated experimental persistence checkpoint

| Component | Verified scope | Outstanding |
| --- | --- | --- |
| SQLite | Internal foreground Docker/Podman manager and native ENOSPC recovery | Combined page/journal capacity accounting, public selection, distribution review |
| PostgreSQL | [Locked module and native database tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47146212377), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47146212285) | Manager integration, connection/server death, role/TLS and dependency review |
| DynamoDB/S3 | [SDK request-contract and pinned dependencies](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353469), [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147353528) | Actual AWS tests, IAM, deployment identity, retained/orphan accounting and manager integration |
| Offline migration | [Export and inert staging controlled tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057709), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057703), [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47147057575) | Provider import, source retirement, explicit activation and exact cutover parity |

These implementations are merged as experimental, bounded-scope components, not selectable production backends. The default is unchanged. Combined-main regressions are a separate gate. No AWS resources provisioned, no automatic retries of uncertain effects, no multi-host ownership and no release. See [migration staging](persistence-migration.md).

### SQLite dedicated-mount checkpoint

[8063684](https://github.com/blackwell-systems/bibliomatics/commit/80636844749b8019dbba98f0a7d055a41a33347f) passed [SQLite and actual ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857604), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857618), [rootless Podman regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857655), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857621) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857607). The separate internal Docker profile binds a dedicated ext4 mount, 32 MiB logical database page ceiling and conservative additional 128 MiB admission headroom. The pressure fixture checks refusal, exact replay and fresh admission after space is reclaimed. This is not a physical reservation, universal journal bound, or whole-host capacity guarantee. The previous unbounded internal Podman profile remains unchanged. Public selection and distribution review remain gated.

### Optional SQLite operator executable

The separate Linux/CGO `bibliomatics-sqlite` jobs-only executable is merged at experimental scope. It shares the standard CLI operator implementation and requires `--state-provider sqlite` for every action. The default executable remains standard-library-only and refuses the reserved SQLite namespace. It supports the reviewed dedicated ext4 Docker profile only, not Podman, MCP, Studio, automatic conversion or fallback. [Build and operator instructions](../storage/sqlite/CLI-PREVIEW.md). [SQLite/native executable and pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864791), [integrated packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864863), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158864754), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158718430) and [rootless regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47158718589) passed. The last two runs tested the shared execution source before the repeatable metadata-only follow-up. Distribution and dependency/security review remain outstanding; no release authorized.

### PostgreSQL verified storage-only hardening

[1c79446](https://github.com/blackwell-systems/bibliomatics/commit/1c79446550b1d24b7beba06446fc667e730c44b9) passed [native PostgreSQL tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47159902658) and [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47159902657). The native logs confirm actual backend termination before/after commit, permanent relation validation, restricted-role refusal and TLS certificate hostname verification on the disposable service. The new ConnectRestricted entry point enforces the TLS and role prerequisites; the original Connect remains storage-only. Deployment, server restart, full role/security review, runtime reconciliation and manager integration are still separate gates. No external service was provisioned.

### Accepted PostgreSQL local-owner checkpoint

The internal local-owner integration e8e39e8 passed [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192218), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192214), [SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192305), [rootless regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191913), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162192105) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47162191722). Merged at restricted local-owner scope. Wrong deployment/copy and missing marker refusal verified. Active-attempt connection-loss recovery remains a separate candidate (17ca185); two gofmt gates failed before runtime tests, corrected using local gofmt reproduction. Optional PostgreSQL executable candidate c098967 requires explicit selection and trusted verified TLS configuration, with redacted driver errors and actual executable acceptance pending. Neither candidate grants distributed failover or production support. No external resource provisioning or release.
