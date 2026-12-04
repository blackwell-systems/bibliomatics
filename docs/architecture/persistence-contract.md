# Persistence contract (P0)

Status: internal design baseline for P1; not a public adapter API. Derived from the accepted filesystem implementation at ae7bdcf. Preserve existing on-disk encodings, authority and failure behavior. The core Ledger remains the transition authority; adapters do not execute jobs or interpret authorization.

## Existing implementation inventory

| Boundary | Existing implementation | Required preservation |
| --- | --- | --- |
| State encoding | durable_state.go: snapshotLedger, restoreLedger, encodeState, decodeState | Canonical schema 2 envelope, SHA-256, configuration identity, sorted job IDs, job schema 1, exact replay keys, history, reservations, dependencies and runtime handles |
| Ownership | durable_store.go and store_linux.go: lockStore, acquireStoreLock, ready, Close | Stable private owner.lock inode, nonblocking exclusive flock, no unlink, one live owner, no close during attempt or recovery lease |
| Commit | durable_store.go: persist | Candidate ledger, history and reservation checks, state.next exclusive write, file sync, rename, directory sync, only then replace in-memory generation |
| Reopen | durable_store.go: openStore | Validate configuration/state/artifacts, discard only private uncommitted staging, persist interruption of abandoned queued/running work, sync visible directory before replay |
| Results | artifacts.go and parser_receipt.go | Canonical job-bound artifact schema 1; verify document, publish immutable bytes before committing success, verify digest and current input on reads |
| Capacity | durable_resources.go, storage_peak.go, storage_envelope_linux.go | Logical reservations and retained artifact bytes; physical mount checks remain separate |
| Scratch | managed_parser.go, parser_backend.go, reconcile.go | Exact work-ID and recovery-ID directories; no reuse, retain uncertain work, clean only known attempt paths |
| Manager coupling | managed_parser.go, operator.go, live.go, reconcile.go | Currently accesses concrete store config, directory, ledger, mutex and revision; extract snapshot/query/lease methods before generalizing the manager |

## Transaction contract

A state session is scoped to one immutable configuration and one exclusive owner. In P1 the owner is the existing Linux filesystem lock. Creation requires a new store, revision 1; opening missing or corrupt state must not initialize or reset it. The core validates configuration, canonical bytes and all ledger invariants before dispatch. There is no automatic ownership transfer while effects might be active.

Every mutation is a conditional replacement of a full generation. A candidate includes the existing config hash, all replay keys, jobs/history, runtime handles, reservations, dependencies, recovery records and quarantine flag. Expected revision must equal the current generation; the next generation is expected+1 (reject overflow). Successful return means durable publication under current ownership; no in-memory success before acknowledgment. Exact replay and no-op transitions do not advance revision. The adapter must not synthesize a transition, modify the candidate bytes or silently rebind a configuration.

For P1 use a narrow package-private state-generation boundary:

```go
type stateGenerationIO interface {
    load() ([]byte, error)
    discardCandidate() error
    commit(raw []byte, hook func(string) error) error
    sync() error
}
```

The core owns the lock, mutex, current revision, codec, revision check, transition validation and poisoning. The filesystem implementation performs exclusive staging, complete write, file sync, rename, directory sync and existing fault hooks. The hook is test-only plumbing; do not export it as adapter authority. This first seam is deliberately not a distributed transaction interface: no external adapter can be registered yet. Later P2/P3 must replace or extend it with an ownership-bound conditional commit contract and explicit outcome resolution before any database implementation.

### Commit outcome semantics

| Observation | Core action |
| --- | --- |
| Validation or capacity refusal before persistence begins | No publication; do not advance revision |
| Persistence started; write/sync/rename/acknowledgment fails | Conservative uncertainty; poison owner, stop new dispatch, cancel peers, never replay external effects automatically |
| Commit acknowledged durable | Install candidate generation, expose committed transition |
| Crash before rename | Old committed generation; never promote leftover candidate |
| Crash after rename, before directory sync | Reopen validates visible generation and syncs directory before acknowledging replay; cannot promise which generation survived power loss |
| Crash after directory sync, before response | Committed generation is authoritative on reopen; exact idempotency replay |
| Missing/corrupt state, missing referenced artifact, wrong config | Refuse open; preserve evidence; no automatic repair/reset |

A future remote adapter must distinguish definite refusal, durable success and unknown outcome, including context cancellation after dispatch. It must expose a bounded authoritative read to resolve unknown commits without resubmitting a job or runtime effect. Database fencing alone cannot stop an already-started local container. A lease timeout alone must not transfer execution authority. P1 preserves conservative uncertainty on all filesystem write-path failures.

## Artifact contract

Current result address is the exact job ID, not a pure content-addressed filename. The evidence digest authenticates canonical job-bound bytes. Preserve result-ID mapping and encoded bytes in P1; do not change receipt hashes. A future adapter may store by digest with a stable job-to-object binding, but it must not overwrite different bytes, return success for an unknown put outcome, or expose a result without a committed Succeeded job and matching digest. Existing filesystem publication rejects any preexisting final result, even equal bytes; idempotent put-if-absent in a later adapter is a physical-storage property, not a new authorization path.

Publish verified artifact bytes, then commit the success reference. Retain valid unreferenced final artifacts for Running/Interrupted jobs and count them against the retained budget. Partial staging can be discarded only during exclusive reopen when the corresponding job is Running/Interrupted. Unknown, malformed, missing or inconsistent result records are recovery errors. No orphan promotion or automatic garbage collection. Limits remain 12 MiB encoded result, 128 MiB retained bytes (including orphans), and 8 MiB state. A reservation includes worst-case output prior to scratch/runtime creation. Remote object store admission must account for retained and in-flight bytes without weakening these invariants.

## Scratch and execution ownership

Local scratch is not a database or object-storage interface. Retain the current exact private directories and host validation. A durable Running record and reservation precede work-directory creation; persist runtime name/scope before create and full ID before start. Only proven cleanup releases transient resources. Uncertainty retains interrupted scratch/reservations and quarantine, even after exact runtime absence reconciliation. No generic recursive deletion of arbitrary paths or remote scratch replacement.

State ownership, host-local runtime scope ownership, and execution/recovery leases are distinct. Preserve their existing acquisition/close rules. No adapter may use an expiring lock to authorize a second local executor. Remote multi-host ownership, host fencing, migration and garbage collection require separately reviewed protocols and failure tests.

## Acceptance and extraction sequence

1. P1a: extract state-generation I/O beneath the existing owner; canonical encoding, fault-hook names/order and lock protocol unchanged. Add explicit successor revision validation and tests. Keep existing state files.
2. P1b: extract immutable artifact I/O and inventory below the current core publication/validation rules. Preserve job IDs, limits, orphan handling and result bytes.
3. P1c: extract private scratch allocation/cleanup and core query methods to eliminate manager access to persistence internals. No new public selector.
4. P2: reusable conformance of state generations, ambiguity resolution, replay, artifact publication, corruption, reservation and recovery. Include real process death and Linux Docker/Podman acceptance. Compare historical canonical bytes.
5. P3–P5: only after contract review and conformance, evaluate optional database and object storage modules. Do not introduce drivers into the root module.

Existing baseline: TestDurableStoreReplayAndOwnership, TestDurableStoreRecovery, TestDurableStoreCommitBoundary, TestDurableStoreConcurrentReplay, TestDurableStoreProcessDeath, TestDurableStoreProcessOwnership, TestDurableStorePrivateFiles, TestDurableParserArtifact, TestArtifactCommitInterruption, TestCanceledJobCannotPublish, plus actual parallel runtime and operator acceptance. These tests remain regression gates; additional adapter conformance does not replace runtime evidence.

See [persistence roadmap](../persistence-roadmap.md), [execution backends](../execution-backends.md) and [operator jobs](../operator-jobs.md).

P1a extracts filesystemStateGeneration under the existing owner. The original byte encoding, candidate path, write/sync/rename order, hook names and exclusive lock remain unchanged. Core rejects non-successor revisions before I/O. No adapter injection from a transport. Accepted on a7fc3ca: [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47137698981), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47137699190), [core](https://github.com/blackwell-systems/bibliomatics/actions/runs/47137699392), and [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47137698982) all passed. Documentation-only reconciliation 9283392 passed [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47138774678) and was promoted to main.

P1b accepted at 42388f7: [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47139124859), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47139125491), [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47139125355), and [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47139125233) all passed. The private artifactStorageIO seam separates physical inventory, exact job-ID paths, bounded reads, staging discard and publication from core canonical encoding, ledger checks, retained-byte accounting, orphan policy, poisoning and terminal success. Existing filenames, no-overwrite semantics and fault hooks remain. No final deletion or remote adapter is exposed. The accepted implementation is merged with the updated main documentation.

## Accepted P1c and P2 filesystem implementation

P1c extracts typed work/recovery scratch allocation and identity-checked removal. It requires the existing attempt or recovery lease and appropriate durable job state; uncertain work stays retained. Store methods encapsulate binding checks, recovery snapshots, slot counts and job listings. P2 adds conditional generation identity (revision, configuration and exact envelope digest), explicit refused/committed/unknown outcomes, conservative owner poisoning and exact observation classification. The core also rejects duplicate artifact locations, invalid reported sizes, read-length mismatches and missing committed results. No distributed ownership or public provider selection is granted.

All four workflows passed on 968b757, which includes P1c and P2: [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141264194), [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263776), [core](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263803), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47141263768). P1c also passed its own controlled 47139883915, core 47139883950 and Podman 47140021949 checks. These establish filesystem acceptance, not general provider conformance. See [provider design](persistence-providers.md).

P3a/P3b establish optional local SQLite generation I/O under the same authoritative durable manager, with exact generation metadata validation, context-bounded calls and fail-closed mutation uncertainty. The fixed namespace cannot be opened by the default filesystem launcher. A separate experimental SQLite jobs-only executable explicitly selects the dedicated ext4 Docker profile. Actual Docker, rootless Podman and SQLite-specific ENOSPC recovery passed; a separate dedicated ext4 Docker headroom profile passed pressure testing. Its checks are not reservations or universal physical guarantees. See provider evidence for exact runs.

PostgreSQL local-owner integration at e8e39e8 adds the distinct reserved namespace, persistent owner marker and authoritative generation checks. No cross-host ownership transfer, automatic reconnect or accepted active-execution disconnect recovery. See [current persistence roadmap](../persistence-roadmap.md).
