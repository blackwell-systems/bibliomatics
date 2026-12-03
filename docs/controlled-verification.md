# Controlled verification — A2 implementation plan

Status: A2.0–A2.2 internal parser-only checkpoints verified and merged at 5dc3f02. Operator-facing interfaces are the next milestone. No execution-enabled public interface exists.

## First supported operation

Start with an operator-registered, fixed parser-only verification plan on the public fixture. Restrict the first executor to a tested Linux container backend with a fixed image identity. Do not expose arbitrary command arrays, host shell execution, renderer commands, registered examples or writable manuscript mounts through MCP or Studio.

An operator explicitly starts an execution-enabled service with a reviewed configuration outside manuscript control. Inspection authority alone never grants execution. The first release may retain only the read-only interfaces if the execution gates cannot be met.

## Shared operation architecture

```mermaid
flowchart TD
  CLI[Operator CLI] --> M[Operation manager]
  MCP[MCP: future explicit tool] -.-> M
  GUI[Studio G2: future visible action] -.-> M
  M --> A[Capability and fixed plan authorization]
  A --> Q[Bounded admission and durable run identity]
  Q --> S[Disposable input snapshot]
  S --> X[Restricted executor]
  X --> E[Staged artifacts and terminal job record]
  E --> V[Evidence verification]
  V --> R[Read-only inspection of selected run]
  E -.-> H[Human review; no automatic approval]
```

The manager is a separate service boundary from read-only Inspection. Transport adapters must delegate; they must not call the existing CLI evidence command or execute user text.

## Request and authorization contract

A proposed versioned start request contains only the registered operation ID, expected input identity, and an idempotency key. The operator's registration supplies a fixed workspace, plan identity, image, argv, input allowlist, output namespace, resource limits and network policy. The client cannot submit paths, commands, environment, toolchain identities or credentials. Unknown operation IDs or fields fail closed. Validate authority before creating directories, acquiring work slots or starting processes.

Keep parser, check, example execution, index generation, render and PDF verification privileges distinct. A read-only session cannot opt itself into execution, and a manuscript cannot modify the registered plan. Any operator-changed plan or toolchain identity invalidates prior authorization; a receipt is not an authorization credential.

## Job lifecycle and recovery

```mermaid
stateDiagram-v2
  [*] --> queued: authorized admission
  queued --> running: slot acquired
  queued --> canceled: canceled before start
  running --> succeeded: exit and evidence checks pass
  running --> failed: execution or evidence failure
  running --> canceled: cancellation confirmed
  running --> interrupted: owner lost or recovery required
  queued --> interrupted: manager restart
  succeeded --> [*]
  failed --> [*]
  canceled --> [*]
  interrupted --> [*]
```

Use immutable job identities and explicit terminal states. Persist admission and state transitions before reporting success. Scope idempotency keys to the fixed binding/operation, reject reuse for different parameters, and return the original job for exact replay. Bound concurrent runs, queued work, retained job count, artifact bytes and output log size. Only the operator selects a successful new run for later inspection; no automatic replacement of the currently bound run, approval of release or Git action.

Cancellation is a request until the executor confirms termination. Record a failed/interrupted cleanup rather than claiming canceled when descendants may still run. On restart, reconcile only jobs owned by this manager and never retry an uncertain operation automatically. Job records, staging directories and secrets are outside manuscript-controlled paths. Do not claim power-loss durability or concurrent-writer protection without demonstrating it.

## Executor boundary

Use disposable input copies validated against the admitted fingerprint; do not bind the host workspace or home directory writable. Reject symlinks and nonregular files; verify the copied inputs and verify relevant source state again before labeling evidence current. Treat the parser container and Docker daemon as trust dependencies, not a multi-tenant sandbox. Require no network, no host sockets, no credentials, no elevated capabilities, a read-only root filesystem where supported, explicit bounded writable scratch and output, CPU/memory/PID/deadline limits, and a reliable cancellation/cleanup mechanism. Capture bounded stdout/stderr without returning raw environment or absolute private paths.

Disk and output quotas require enforcement during execution, not just checking the final result. If the backend cannot enforce a configured boundary or prove process cleanup, do not enable that operation. A plain Go exec.CommandContext timeout is insufficient for hostile descendants. The existing CLI's trusted execution behavior remains explicitly outside this new boundary.

## Incremental delivery

| Phase | Implementation | Exit gate |
| --- | --- | --- |
| A2.0 | Versioned operation definitions, authority and job state model; no executor or transport exposure | Denial, strict decoding, idempotency, terminal states and recovery tests |
| A2.1 | Fixed parser-only isolated executor and staged output | Actual public fixture, verified input snapshot and image identity, no network or host writes; quotas and cleanup tested |
| A2.2 | Durable run admission/status/cancel/log inspection, CLI first | Concurrency, replay, changed input, cancellation and interrupted-run recovery |
| A2.3 | Explicit optional MCP start/status/cancel tools and Studio G2 controls | Same manager, read-only defaults, real client/browser denial and parity tests |
| A2.4 | Separate example, index, render and PDF verification registrations | Each operation passes its own isolation, resource and provenance gates |

Start with deterministic, auditable operation states, not percentage progress for opaque subprocesses. Keep the root module standard-library-only; any optional backend dependency must be reviewed separately.

## Required negative acceptance

Verify denial before any filesystem or executor side effect; duplicate and conflicting keys; unauthorized operation IDs; attempted path/argument/environment injection; stale or changed copied inputs; exhausted admission and disk quotas; output truncation; oversized logs; canceled queued and running jobs; descendant cleanup; manager interruption; invalid artifact output; failed verification; and successful runs that never overwrite previous evidence. Test both the actual host backend and the manager independently. Publish exact tested host/toolchain limits and avoid generalized sandbox claims.

See [agent roadmap](agent-roadmap.md), [Studio roadmap](studio-roadmap.md), [trust boundaries](security.md) and [evidence](evidence.md).

## A2.0 implementation checkpoint

`internal/operations` is a standalone standard-library-only admission and state model. The strict version-1 JSON decoder accepts exactly `schema_version`, `operation`, `input_sha256`, and `idempotency_key`; labels are bounded ASCII, digests lowercase SHA-256. The operator supplies immutable binding/plan/toolchain digests and explicit permissions. Only parser-kind registrations are currently accepted. The ledger checks authority and current input identity before admission, preserves exact replay within a binding/operation, rejects conflicts, and bounds queue, running slots and retained jobs. Running cancellation stays pending until a trusted internal completion reports cleanup; uncertain cleanup becomes interrupted. Only zero exit, matching input and a valid evidence digest plus confirmed cleanup can model success. The digest is a placeholder for verified executor evidence, not itself proof of execution. The transition tests exercise concurrency, terminal states and modeled interruption.

This model stores data in memory, does not read/write files, start processes, persist state or authorize actual work. Its interruption transition is not actual restart recovery. A2.1 and A2.2 must implement and verify those boundaries before the model can be used by CLI, MCP or Studio. There is no new public command or transport tool.

Uncertain cleanup or modeled manager interruption quarantines the ledger: replay/status/cancel remain available, but new admissions and starts fail closed. No recovery method clears quarantine; a future durable recovery procedure must independently reconcile ownership and cleanup first.

The dedicated operation-contract CI uses Go 1.23.12 (the root module's supported Go 1.23 line), requires canonical formatting and vet, and runs the package's race tests three times. The full core and MCP rehearsals remain independent regression gates.

## A2.1 input preparation candidate

The first A2.1 primitive uses a fixed operator-supplied regular-file allowlist, canonical portable labels, and explicit file-count, per-file and aggregate byte limits. The maximum supported configuration is 1,024 files, 16 MiB per file and 128 MiB total. It rejects directory recursion, path traversal, symbolic links, special files, duplicate labels, case-fold and parent/file collisions, and Windows-reserved component names. The versioned manifest sorts relative names and hashes the exact file bytes; its digest is the input identity in the start request. Internal staging first verifies that identity, creates a fresh private directory outside the source tree, copies only allowed files, then independently rechecks source and staged content. A failed preparation removes its own fresh directory where possible. If removal fails, the returned error also indicates quarantine is required; the future manager must refuse further work until operator recovery. A growth-during-copy test verifies the byte allowance is enforced on actual writes. No existing run is overwritten and no command executes.

This is a bounded local preparation primitive for a trusted, non-hostile source and operator-owned staging directory. It is not a race-proof filesystem sandbox, does not establish hardlink isolation or power-loss durability, and has no cleanup-recovery manager. The eventual executor must use the staged snapshot read-only, avoid host credentials, enforce output limits during execution, and separately prove container cleanup. A2.0 remains independently verified: [contract](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47081352722), [core](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47081352735), [MCP](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47081352749).

## A2.1 restricted parser backend candidate

The internal Linux backend accepts a reviewed local image ID (not a mutable tag), a fixed AsciiDoc entry, and a private allowlisted input snapshot. The Docker CLI is selected from `/usr/bin/docker` and explicitly targets the local Unix socket with a fresh empty configuration and reduced environment. It refuses root execution, image-declared writable volumes, invalid selectors and missing entry authorization. The container receives a read-only input bind and root filesystem, no network, no IPC sharing, no capabilities, no-new-privileges, explicit nonroot UID/GID, bounded CPU/memory/PIDs, 16 MiB tmpfs, file-size and open-file limits, disabled logging and no restart. No output or host-workspace writable mount exists. Only the fixed embedded Ruby parser script executes. Attached stdout is bounded to 8 MiB and stderr to 64 KiB; exceeding either cancels the attachment. A separate cleanup context removes the exact created container ID and checks its absence. Uncertain creation or cleanup requires quarantine. The backend verifies the container exit status, semantic snapshot schema, parser identity and included source labels, then rechecks both source and staged input fingerprints. Returned bytes are not a receipt or durable job completion.

The dedicated workflow builds the public fixture image from the existing pinned Ruby base and Asciidoctor version, then tests actual parser execution by immutable local image ID. Unit tests check the fixed invocation and bounded output. This candidate is not connected to any command, manager or transport. Runtime isolation and cancellation evidence is recorded below; daemon interruption, durable recovery, supported-host enforcement and further adversarial probes remain gates before enabling it. The daemon and reviewed image are trusted dependencies, not a multi-tenant security boundary. The pinned base and gem version are not a reproducible image-build attestation.

The dedicated Linux workflow also builds a disposable test-only probe image, replacing the fixed parser script only inside that image. It checks effective UID/capabilities/no-new-privileges, loopback-only network namespace, absent host environment/socket, read-only input/root mounts, cgroup v2 CPU/memory/swap/PID limits and an actual tmpfs write failure at the configured aggregate limit. Separate probes exercise oversized stdout/stderr, invalid output, nonzero exit and exact-container/staging cleanup. These are candidate acceptance checks, not a claim that every host supports these restrictions. The first runtime profile is Linux with cgroup v2 and the trusted local Docker daemon. The test-only probe is never an allowed production plan or shipped parser image. Running-container cancellation has now passed on the tested runner; daemon interruption still needs independent verification.

The first actual parser run failed in backend preflight, before a document was produced. The candidate now reports safe stage-specific rejection codes, accepts only an empty or null volume declaration, and records reduced-environment local image inspection on CI. This was an earlier failure, subsequently resolved as described below.

The preflight failure was traced to Docker omitting `Config.Volumes` in newer image inspection output. The backend now checks the exact image ID and decodes the configuration object, accepting absent/null/empty volumes while rejecting any declaration. Healthchecks are disabled so the image cannot introduce another execution path. Runtime cancellation is tested only after the disposable container is observed running, including a sleeping child, followed by exact-ID absence and staging cleanup. The runner's cleanup result is not power-loss or daemon-restart recovery.

The first restricted parser profile requires a complete present-file include closure. Missing optional or required include events are rejected instead of treating the staged absence of an unregistered file as evidence that the original source omitted it. Consumed includes and present include events must be explicitly allowlisted. Supporting optional absent inputs later requires a separately fingerprinted absence contract. This restriction applies only to A2 execution, not the existing trusted parser CLI.

### Verified runtime checkpoint (d4aff44)

[Controlled operation contract checks 47085811193](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47085811193) passed with Go 1.23.12 on the Linux runner. The public Asciidoctor fixture parsed successfully in 1.20 seconds; all five runtime probe subtests passed (effective isolation, stdout limit, stderr limit, malformed output, nonzero exit). The running-container cancellation test, including a sleeping child and exact-container/staging cleanup, passed in 0.30 seconds. These are test durations, not production latency guarantees. The tested profile enforces cgroup v2 CPU/memory/swap/PID limits and a bounded tmpfs, not arbitrary host support. Initial preflight and formatting/YAML failures were fixed without weakening the policy. The completed integrated core and MCP regression runs were [47085811270](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47085811270) and [47085811220](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47085811220). The backend remains internal and test-only; no durable operation admission, receipt publication, manager restart or daemon outage recovery is implemented.

## A2.2 durable local state candidate

The first persistence checkpoint uses an exclusive Linux advisory file lock on a permanent owner.lock inode, a new private operator-owned directory, canonical checksummed versioned state, and a bounded full-generation replacement. Admission, replay keys, fixed configuration identity, job transitions, cancellation and quarantine are persisted together by writing a private state.next, syncing it, renaming to state.json and syncing the directory before returning success. No database or additional dependency is required. Failed or uncertain commits poison the current owner, which cannot continue. Reopening rejects corrupt/missing state and changed registration identity, discards only an uncommitted private state.next, and records queued/running jobs as interrupted with persistent quarantine. It never retries them. The initial implementation deliberately uses bounded complete snapshots instead of an append-only audit journal; immutable artifact storage and transition history are later checkpoints. Only cooperating local processes on a trusted Linux filesystem are supported. No power-loss, remote filesystem or hostile-writer guarantee is made. The test hook simulates failures around rename; actual process-death tests and executor ownership/reconciliation are still needed.

The expanded persistence acceptance tests launch a separate test process and terminate it at the pre-rename, post-rename, post-directory-sync and running-state boundaries. Reopening must release the dead owner's kernel lock, discard uncommitted staging, preserve committed idempotency and quarantine interrupted work. Concurrent durable replay must create exactly one admission generation. These are process-death tests, not storage power-loss tests.

The store also checks independent-process ownership contention and stable lock identity, rejects hardlinked or nonprivate state files and symlinked staging candidates, and treats repeated terminal cancellation as a no-op. On reopen, it syncs the visible directory generation before returning replay results, including after an earlier owner died following rename. The lock and private-file restrictions assume an operator-owned local directory; they do not defend against a privileged or same-UID hostile writer.

### Durable parser result checkpoint

A successful durable job must have a synced, immutable-by-protocol parser result record. The private result envelope binds the semantic document bytes and digest to the job, binding, plan, toolchain and admitted input. Publication is capped at 8 MiB of document bytes, 12 MiB per encoded result and 128 MiB aggregate result storage per manager. The manager writes and syncs a private candidate, renames it to a fixed job-derived filename, syncs the directory, and only then commits the terminal state. No arbitrary output path or overwrite is supported. On restart, committed results must exist and match the recorded digest; a staged orphan is never promoted. Uncertain running jobs remain interrupted and quarantined. Result reads recheck integrity. The current `EvidenceSHA256` field identifies this private result envelope, not a publication evidence receipt. The artifact primitive is wired to the internal managed parser, which checks cleanup and input identity. Tests exercise invalid output, cancellation, tampering and failure boundaries around artifact and state commits. No public tool or command changes.

### Internal managed parser integration candidate

The initial manager binds one registered parser operation and one execution slot to the canonical operator workspace, sorted input allowlist, limits, fixed invocation profile version and reviewed local image digest. It records an immutable job-derived container name before creation and the exact returned container ID before starting. The parser attempt runs synchronously under a private job-derived scratch directory, with cancellation serialized against terminal artifact publication. The manager rechecks source identity, persists validated output before success and does not retry an uncertain attempt. The real-fixture integration test exercises admission, execution, result persistence, reopen and exact replay. Interrupted job records retain their attempt name and container ID for future reconciliation. Exact known-container reconciliation is implemented and tested; daemon outage/replacement and clearing quarantine remain outside the supported contract. No CLI/MCP/Studio execution entrypoint exists. The store must remain open while the internal manager is active.

### Interrupted-container reconciliation candidate

A separate internal cleanup primitive accepts only an interrupted job with a persisted exact container ID and the job-derived name. It checks both name and ID against the local daemon, then validates immutable image identity and job/binding labels before removing that exact container. Missing identities, different containers, mismatched labels or daemon failures fail closed. An observed absence is not proof of the absence of delayed create requests or a replaced daemon; the operation never clears persistent quarantine, restarts jobs or removes uncertain scratch. Unit tests exercise mismatched ownership and daemon unavailability. A disposable Linux test kills the actual manager process after observing the running container and its persisted ID, reopens the store, reconciles the exact attempt, and verifies interrupted replay and continued quarantine. No public execution or recovery endpoint is introduced.

The managed-parser acceptance suite also checks stale inputs before the durable running transition (no attempt scratch or container creation), cancellation of queued jobs, and cancellation of an observed-running container through the manager. Canceled attempts cannot publish an artifact, and their terminal state must survive reopen and exact request replay. These tests use the disposable probe image only; the production registration is still fixed and unexposed.

### Atomic durable transition history candidate

Store schema 2 retains a bounded per-job ordered history in the same atomic state generation as idempotency and terminal state. Events record the committed store revision and transition kind (admitted, prepared/started, container recorded, cancellation requested, terminal or interrupted); replays and rejected operations produce no event. The reader validates the lifecycle and its correspondence with final job identity and state. The durable store caps retention at 1,024 jobs and at most six events per job (five lifecycle events plus one recovery observation), so completion does not require unbounded journal space. This is a lifecycle history, not a tamper-proof external audit log or wall-clock chronology. Earlier private development schema 1 stores are rejected, never silently reset or migrated. No released format is affected. Tests cover history integrity, crash recovery, cancellation replay and capacity.

### Parser-only receipt projection candidate

The internal manager exposes a separate versioned controlled-parser-only receipt projection, derived from committed job identity, exact container ID, binding/plan/toolchain/input digests, result and document digests, and the terminal commit revision. The projection checks fresh allowlisted input identity before and after reading the digest-verified artifact and validating its semantic content. Changed inputs withhold all result bytes; unavailable input is not reported current. The receipt digest is stable across restart and exact replay. It is deliberately not the full publication evidence receipt and cannot satisfy publishing, PDF, coverage or release gates. The actual parser integration tests verify receipt stability; synthetic tests cover stale/unavailable inputs and tampering. The store additionally retains exclusive ownership for active managed execution/reconciliation; a Close request fails while such an attempt is active. No public endpoint yet.

### Durable recovery observation and operator boundary

The first confirmed exact-container absence observation is now persisted atomically with the interrupted job and its history. The record distinguishes an observed removal from an already absent container and includes the commit revision. A later reconciliation rechecks the daemon but does not overwrite that historical observation or authorize work. A successful observation is not a guarantee of global cleanup: a delayed create, unavailable or replaced daemon, unknown container ID and uncertain scratch remain unresolved. If persisting the observation fails, the operation returns uncertainty, not acknowledged recovery. No API clears quarantine.

For an interrupted store, the supported operator procedure is deliberately conservative: stop admission, retain the original private state and artifacts, reconcile only recorded exact container identities on the same trusted daemon, inspect remaining uncertain scratch and any daemon interruption, and preserve the original job identities and idempotency keys. Do not delete/reset the store or launch a replacement operation as a retry. A replacement execution context requires a separately reviewed operator decision and confirmed cleanup; no automatic migration or resume is provided. Exclusive ownership and idempotency are scoped to one fixed store, not global across independently created directories. The next operator-facing interface must bind a single explicit store and never create a new store implicitly on missing/corrupt state.

## Current verified checkpoint

At [5dc3f02](https://github.com/blackwell-systems/technical-book-toolkit/commit/5dc3f023ca846c84ec24c432725f1476888285a0), all three operation, core and MCP workflows passed. The internal managed parser supports durable admission, bounded state/history, immutable results, real container execution and cancellation, actual manager process-death recovery, exact known-container reconciliation, historical cleanup observations and a freshness-checked parser-only receipt. The tested scope is a trusted Linux local Docker daemon with cgroup v2, reviewed image and private filesystem; no hardware power-loss, daemon-replacement, arbitrary command or multi-tenant isolation claim. No full publication receipt integration or agent/browser execution authority exists. Earlier candidate descriptions above document the implementation sequence, not additional pending gates.

### Operator CLI candidate (A2.3)

`booktool jobs` is a Linux-only, explicitly authorized local foreground interface to the fixed parser profile. All actions require the same operator binding (root, absolute private store outside the book, exact reviewed local image ID, entry, explicit file allowlist, `--allow parse`). Only `init` creates a store. `run` admits and executes a newly admitted job within one owner session; exact replays return the existing job and never start it again. Separate submit/start commands and detached workers are intentionally absent. `input`, `list`, `status`, `result`, and `reconcile` reopen the existing store exclusively, which can persist interruption recovery of abandoned active jobs. They are operator maintenance commands, not the existing read-only publication inspection API. A second process cannot inspect or cancel a running session; interrupt the foreground process to request cancellation. `result` provides only freshness-checked parser evidence; `reconcile` records exact known-container cleanup without clearing quarantine. No MCP or Studio execution access. See [operator CLI guide](operator-jobs.md).
