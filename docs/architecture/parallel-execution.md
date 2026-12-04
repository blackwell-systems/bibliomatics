# Coordinated parallel execution (A2.5)

**Status:** Internal shared owner, two-slot scheduler and combined Docker container/storage/supervisor envelope accepted; rootless parallel fixtures passed. Public multi-agent transport and multi-slot scheduling remain gated. The P0–P5 sequence below records the original design and acceptance requirements. The verified Linux operator CLI is foreground-only, with one execution slot per store. MCP remains read-only; Studio inspection is read-only, with a separately authorized G2 parser-only supervisor preview.

Agents operate concurrently; the manager determines which operations may execute concurrently. Parallelism is not permission to run arbitrary agent commands or edit a shared manuscript.

## Architecture

```mermaid
flowchart TD
  A[Concurrent agent requests] --> T[Authorized transport sessions]
  T --> M[One live operation owner per configured store]
  M --> D[Durable admission and idempotency]
  D --> Q[Bounded queue]
  Q --> S[Resource and conflict scheduler]
  S --> E1[Isolated executor slot 1]
  S -. additional verified slots .-> E2[Isolated executor slot 2..N]
  E1 --> R[Immutable job-specific results]
  E2 --> R
  R --> D
  D --> I[Status, history, fresh receipts]
```

A single owner serializes durable state commits. Client sessions share that owner; they do not each open a competing store or launch a subprocess. Separate independently configured stores have no shared idempotency or resource coordination. Cross-store and distributed scheduling are not supported by this initial contract.

## Delivery sequence

| Phase | Deliverable | Acceptance | Status |
| --- | --- | --- | --- |
| P0 | Live shared manager, one execution slot | Concurrent admission/replay, status/cancel while running, bounded pending work, explicit shutdown, no detached work after owner close | Accepted |
| P1 | Resource-aware bounded worker pool | Atomic reservations for aggregate CPU, memory, PIDs, scratch, staging and output; no overcommit under races; capacity held until cleanup is confirmed | Accepted internal scope |
| P2 | Operation compatibility and dependencies | Fixed operator-owned operation profiles, deterministic queue order, conflict checks, dependency failure propagation; unknown combinations denied | Accepted internal scope |
| P3 | Per-job immutable inputs and artifact namespaces | Distinct scratch, exact input fingerprints, no shared writable publication paths; freshness before publication | Accepted internal scope |
| P4 | Parallel cancellation and recovery | Independent job cancellation; uncertain cleanup quarantines new starts, records identities and retains reservations; restart never retries ambiguous work | Accepted internal scope |
| P5 | Multi-agent acceptance | Real simultaneous containers, contention, duplicate and conflicting requests, input mutation, crashes, daemon interruption, capacity exhaustion, and transport parity | Internal runtime accepted; public multi-agent transport gated |

Internal P0–P5 implementation checkpoints are recorded below. Execution-enabled MCP/Studio and public multi-agent scheduling still require explicit authority and transport acceptance; do not advertise unrestricted parallel execution. A2.4 additional operation profiles require their own isolation gates. A4 transactional authoring separately handles conflicting patches, review, atomic application and recovery. No shared manuscript writes are enabled by A2.5.

## Scheduling invariants

- Operator registration defines a resource demand vector and access footprint. An agent cannot select its own privileges, memory limits, command, image, paths, output namespace or conflict group.
- Admission is bounded and durable. Exact key replay does not allocate another job, queue entry, resource reservation or execution attempt.
- A start requires a valid admitted identity, current input, available resources and compatibility with every active attempt. A reservation is atomic across all dimensions. No resource is released on cancellation request alone.
- Each attempt has a unique immutable identity and private scratch. Read-only parser jobs may eventually share a source snapshot only if the verified input contract and total budgets permit it. Unknown/write operations are denied initially.
- Reservations account for worst-case staging and retained output, not merely container RAM. Host daemon overhead, storage filesystem behavior and actual enforcement require separate measurement.
- Quarantine prohibits new admission and starts. Active attempts must be stopped or reconciled without pretending their cleanup is proven; restart does not automatically resume or reexecute any job.
- The first scheduler uses deterministic FIFO order among admitted jobs. A later dependency-aware policy may change this only with explicit starvation and fairness tests.

## Explicit exclusions

No arbitrary code execution, distributed worker fleet, multi-tenant hostile-user isolation, concurrent authoring, automatic retry of interrupted jobs or implicit quarantine clearing. No global exactly-once claim. No release claim from a passing unit suite. Live sessions need their own transport authority and lifecycle tests.

See [controlled verification](controlled-verification.md), [operator jobs](../operator-jobs.md), [agent roadmap](../agent-roadmap.md), [Studio roadmap](../studio-roadmap.md), and [primary roadmap](../../ROADMAP.md).

## Historical implementation checkpoints

Historical implementation notes below preserve the state at their cited checkpoints; any candidate, pending or next-work wording in those notes is superseded by the current status above and the master roadmap.

## P0 implementation checkpoint

The internal live operator owns an existing explicitly initialized store for its entire lifetime. One worker consumes the durable FIFO queue (one active and one waiting job in the initial profile). Concurrent submissions are serialized only for admission, while status, result and explicit cancellation remain available during the worker's execution. A request context governs admission, not the lifetime of a committed job. Exact replay never wakes another attempt. Shutdown stops admission, cancels active work, cancels waiting jobs and waits for cleanup before releasing ownership. A failed/uncertain attempt stops dispatch; no automatic resume or retry. This is an internal application interface, not an MCP or HTTP capability. Real parser and probe integration tests cover concurrent replay, bounded pending work, cancellation and shutdown. CI acceptance remains pending. Multiple execution slots are not enabled.

## P1 reservation model candidate

The nonexecuting reservation model accounts for slots, CPU milli-units, container memory, PIDs, tmpfs, worst-case staged input, attached output and encoded result bytes. It atomically reserves all dimensions or none, rejects duplicate attempt identity, and retains reservations on uncertain cleanup or unsettled storage accounting while blocking new starts. The model is not yet wired to the live worker, durable recovery or actual filesystem reservations. The dimensions describe admission accounting, not a measured upper bound on host daemon/Go overhead. All retained output must still be accounted for separately before a reservation can settle. Tests cover each independently limiting dimension, concurrent contention and uncertainty. No additional execution slot is enabled.

### P1 durable single-slot integration candidate

The operator profile now binds a fixed resource policy into configuration identity and commits a parser reservation atomically with the running state and attempt name, before scratch/container creation. Resource accounting is reconstructed from durable jobs, rejects missing or altered reservations and checks retained result bytes plus worst-case result demand before starting. A confirmed terminal transition releases the transient reservation; cancellation requests and interrupted attempts retain it, including after an absence observation. This changes the private operator configuration identity; earlier development operator stores are rejected, not silently migrated. Internal legacy state-model fixtures without a resource policy remain distinct. Actual parallel workers, physical filesystem guarantees, and aggregate host enforcement are still outstanding. No slot limit changed.

Expanded P1 tests use the resource policy in actual managed parser success, cancellation and abrupt manager-death reconciliation. They also exercise two durable model attempts with full charges across restart, and a two-slot configuration independently constrained by memory. No actual second container is launched by these model tests.

### P1 two-slot internal acceptance candidate

The parser manager can now construct an explicitly internal two-slot configuration with a fixed aggregate resource policy. Each attempt has independent cancellation and durable identity; state commits and terminal publication remain serialized, while isolated container execution may overlap. Exclusive ownership remains held for all active attempts, and recovery is exclusive of execution. An uncertain outcome stops the manager and signals other reserved attempts. The disposable probe integration observes two distinct running containers in the same binding at the same instant, cancels one while the other remains running, then confirms both exact container removals, scratch removal and zero charges on reopen. This is an acceptance candidate, not a public worker-pool configuration. FIFO parallel dispatch, independent peer-failure injection, aggregate storage/host enforcement and multi-agent transport tests remain. The public CLI/live owner still selects one slot.

### P1 bounded FIFO dispatcher candidate

The live owner now prepares each attempt synchronously in durable admission order, then launches only its independent execution phase. The dispatcher counts in-flight attempts and leaves a temporarily resource-blocked head queued until a completion; a permanently unstartable head is canceled without retry. Uncertain outcomes stop dispatch and signal all active peers, while status/replay remain available until explicit shutdown. Shutdown drains every launched attempt before releasing ownership. The public constructor still selects one slot; two-slot configurations remain internal acceptance fixtures.

The expanded dispatcher tests exercise three admitted jobs through two internal slots, a separate two-slot configuration constrained to one running job by memory, FIFO preparation revision ordering, waiting on temporary resource exhaustion, shutdown drainage and reservation release. The failure-containment probe introduces an unexpected preexisting scratch directory for one prepared attempt while another actual container is running. The uncertain attempt retains its charge and quarantines new work; the peer must cancel and clean up, exact replay must remain available, and the retained charge must survive reopening. This is a controlled injected fault, not a daemon outage test.

## P2 compatibility and dependency candidate

The first compatibility rule permits overlap only for the same registered read-only parser, exact binding, plan, toolchain and input identity. Different input generations wait for the active attempt to settle; unknown operation profiles are not inferred compatible. Internal workflow admission can bind up to eight existing predecessor job IDs, canonicalized as a set, with matching immutable identity. Edges are immutable and part of idempotency; a changed dependency set conflicts. Existing-only edges enforce acyclicity, and restore validates admission and successful-predecessor start chronology. A dependent may start only after all predecessors succeeded. An unsuccessful predecessor causes the FIFO dispatcher to cancel the dependent without a container; a pending predecessor blocks the head. The original public start request schema is unchanged; no transport can specify these edges yet. These are execution-order dependencies, not artifact transfer or full publishing workflows.

The real parser fixture tests a successful predecessor and dependent, requiring the predecessor's terminal commit revision to precede dependent preparation and current evidence to remain readable. The disposable two-slot fixture tests a canceled ancestor with two dependent jobs: neither may create an attempt despite spare capacity, and the canceled descendant's dependency-bound replay survives reopen.

## P4 parallel process-death acceptance candidate

A separate owner process runs the internal live dispatcher with two slots and the disposable long-running probe. The parent must observe two distinct actual running containers with both durable IDs and charges before killing the owner. Reopening must interrupt both jobs, preserve both reservations, reconcile only their exact owned container identities, withhold results, retain both idempotency records and deny new admission. A second reopen must retain both cleanup observations without lifting quarantine. This tests manager process death, not a daemon crash/replacement or hardware power failure.

## P3/P5 isolation and contention acceptance candidate

The actual-container isolation test inspects both running containers' read-only input bind mounts and requires distinct job-owned staging directories and matching admitted fingerprints. It changes the operator source while both are running, verifies the staged copies remain unchanged, and admits a new fingerprint. The compatibility guard must refuse the new generation while either earlier peer is active; after confirmed cleanup it must stage the new bytes. The contention probe uses 64 concurrent in-process client calls while two actual containers are running: 32 same-key calls must create one waiting job, and 32 distinct-key calls must admit exactly one additional waiting job and refuse 31 at capacity. Conflicting replay must fail; shutdown must cancel running and queued jobs without launching the queued jobs. These are internal concurrent caller tests, not named MCP client or independent transport session acceptance. No public slot count changes.

The real reviewed parser acceptance also prepares two durable reservations, launches both execution phases concurrently, and requires two successful terminal commits. Exact document bytes/digests must match on the same immutable input while container, job, result and receipt identities remain distinct. Both receipts must survive reopen unchanged, with no outstanding transient charges. The prior simultaneous-container probe independently establishes actual running overlap. This adds successful-result isolation rather than only cancellation-path isolation.

### Daemon identity checkpoint (candidate)

Managed attempts commit a hash of the trusted local Docker engine ID before container creation. A fixed store refuses a different engine identity, and cleanup/reconciliation verifies the recorded engine before removal and before acknowledging absence. Unknown identity, replacement, or unavailable engine fails closed; interrupted work retains charges and scratch. The engine ID is not cryptographic authentication, and identity checks cannot prove continuous availability between commands. Legacy interrupted attempts without a recorded engine cannot be reconciled automatically. The actual daemon-outage probe remains a separate gate. No quarantine clear or retry is introduced.

### Physical aggregate container envelope candidate

An internal opt-in parser profile binds the fixed operator-provisioned `booktool.slice` systemd cgroup into plan identity, requires the Docker systemd cgroup v2 driver, and verifies kernel controller files for 2 CPU cores of quota, 512 MiB memory, zero swap and 128 tasks. The fixed create invocation selects that slice as parent; the runtime acceptance observes two running containers and verifies their actual host `/proc/PID/cgroup` membership under the same limited ancestor. Missing or altered limits fail closed. This is a kernel-enforced aggregate container envelope, not a whole-host quota: the Go manager, Docker daemon/runtime overhead, and host staging/result filesystem allocation remain outside the slice. The trusted operator must provision and maintain the slice; CI creates it only on a disposable runner. Public configuration remains single-slot and does not select the experimental envelope. Dedicated bounded storage and host supervisor limits remain separate gates.

### Actual daemon outage and restart acceptance candidate

The last dedicated runtime step explicitly opts into a disposable GitHub-hosted Linux runner. It observes an actual running container and persisted engine/container identity, suspends the Docker daemon main process, requests job cancellation, and requires bounded interruption with retained reservation. Reconciliation while the daemon is unavailable must fail without recording absence. The test resumes and restarts the same engine, reopens the store, reconciles the exact container, preserves original identity/replay/charge, and rejects fresh admission. Both test and workflow restore a suspended daemon on failure. This does not authorize running daemon-disruption tests on shared or production machines, or automatically resuming jobs after a restart. Replacement engine rejection is covered by the separate identity test; an ambiguous create without a persisted ID remains an operator investigation.

### Dedicated storage identity and capacity candidate

At 105d8c7 the actual aggregate container envelope and daemon outage/restart steps passed [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47100830123), with [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47100829514) and [MCP packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47100829585); all four commits were merged to main.

The next internal Linux verifier observes a private, non-root-owned dedicated ext4 mount using an open directory descriptor, kernel mount ID, mount topology, filesystem identity, total bytes/inodes and available bytes/inodes. It rejects a host-root filesystem, mount aliases or descendants visible in the current namespace, a subtree bind, read-only mount, unsupported filesystem, symlink path, changed identity/capacity and insufficient headroom. The fixed mount ID is intentionally conservative: remount or reboot may require explicit operator review rather than transparent reuse. The operator must separately establish a non-thin, physically backed volume, exclude external writers and preserve mount topology. Free-space observations are not allocations; the verifier does not prove backing-device provisioning or isolation in other mount namespaces. It is not connected to admission, configuration persistence or publication. Actual bounded-filesystem exhaustion, peak storage accounting, supervisor limits and runtime integration remain open under [issue #1](https://github.com/blackwell-systems/bibliomatics/issues/1). Public operation profile and transport permissions remain unchanged.

The next internal store candidate binds the observed envelope to durable configuration, checks the dedicated parent before creation/reopen and subsequent ready operations, and requires 9 MiB and 32 available inodes before a new admission. Exact replay remains available when capacity alone is exhausted; changed identity fails closed. Disposable ext4 tests consume actual blocks and inodes, require ENOSPC, deny new admission, exercise a failed durable write and verify interrupted replay after reclaiming fixture space. This is an admission/state-write checkpoint, not yet peak concurrent execution storage accounting or a public bounded-store profile. CI acceptance is pending.

### Aggregate storage start-time headroom candidate

The dedicated ext4 admission and real block/inode exhaustion tests passed [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47102778788), with [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47102778745) and same-code [MCP packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47102693963); 5f9d2c2 merged to main. The next internal execution profile requires 4 KiB filesystem fragments and binds the exact distinct count of allowlisted files and intermediate directories to the durable configuration. Before preparing a new attempt it sums existing and prospective reservations for staging and encoded results, adds a full state generation and conservative per-node/per-attempt bytes and inodes, and compares that estimate to observed available capacity. Retained outputs are already reflected in free space; active allocated bytes are intentionally counted again, so denial can be conservative. This is not physical preallocation or a proof of ext4 metadata overhead. The actual mount caps writes; ENOSPC remains a possible fail-closed outcome. A new disposable test injects allocation pressure after the first reservation, requires a second preparation to be refused without a revision or execution identity change, frees the fixture allocation, and verifies two successful real parser runs and distinct persistent receipts on the bounded mount. Await exact runtime evidence. Public profile and transport permissions remain unchanged.

### Supervisor resource envelope candidate

An optional internal durable configuration flag requires the nonroot owner process to be in `/system.slice/booktool-supervisor.service`, on a real cgroup v2 filesystem with one CPU core of quota, 1 GiB memory maximum, zero swap and 128 tasks. The trusted operator provisions a fixed service; the toolkit does not create services or modify host limits. The flag is included in the store configuration identity; existing unbounded stores retain their old identity and cannot be silently promoted or downgraded. Create/open reject missing or mismatched membership and limits. Ready operations recheck the envelope and poison the current owner on failure. The disposable acceptance launches the actual test process under systemd, observes child membership, verifies durable replay/recovery, and requires a wider CPU quota to fail before creating a store. This establishes the service boundary for the manager and ordinary child processes only, not continuous monitoring, combined parser/storage/supervisor acceptance, or a guarantee for the Docker daemon and container runtime. Public operation profiles remain unchanged. Await exact CI.

### Combined envelope acceptance candidate

Aggregate storage checkpoint 422db1a passed all exact branch gates and was merged. The supervisor runtime checkpoint 370c395 passed the actual service acceptance. The combined candidate exercises the same two-slot manager with all three internal boundaries enabled simultaneously: a fixed systemd supervisor service, shared Docker container slice, and a dedicated 64 MiB ext4 store mount. The probe requires two actually running containers, observed kernel membership, live staged scratch on the bounded mount, durable cancellation and no remaining scratch after reopen. A separate real parser case requires atomic refusal under storage pressure followed by two successful runs and distinct restart-stable receipts. The fixture is disposable; the 64 MiB capacity is for the tiny fixture, not a general deployment recommendation. Docker daemon and runtime overhead, privileged host changes, and external backing device provisioning remain outside these guarantees. No public multi-slot or transport authority is enabled. Await exact CI.

### Combined envelope acceptance (merged)

The combined internal profile passed [actual runtime acceptance](https://github.com/blackwell-systems/bibliomatics/actions/runs/47105866220); the checkpoint is merged. Dedicated filesystem pressure and supervisor acceptance are recorded in [47104355810](https://github.com/blackwell-systems/bibliomatics/actions/runs/47104355810) and [47104966902](https://github.com/blackwell-systems/bibliomatics/actions/runs/47104966902). Subsequent rootless Podman internal parallel and foreground operator acceptance is recorded in [execution backends](execution-backends.md). This closes the implemented combined-envelope milestone, not whole-host containment. Operator provisioning, non-thin backing, external writers, other mount namespaces, Docker daemon/runtime overhead and independently managed rootless helpers remain outside the claim. Public multi-slot scheduling, MCP execution and broader Studio execution remain gated; see [issue #1](https://github.com/blackwell-systems/bibliomatics/issues/1).
