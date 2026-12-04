# Controlled verification

**Status:** A2.0–A2.2 are verified internal parser-only checkpoints, merged at [5dc3f02](https://github.com/blackwell-systems/bibliomatics/commit/5dc3f023ca846c84ec24c432725f1476888285a0). A2.3 has a verified Linux [operator jobs CLI](../operator-jobs.md) preview at 3b5453d. The optional MCP adapter remains read-only. Studio inspection remains read-only; G2 is an accepted separately authorized Linux/Docker/filesystem parser-only supervisor preview at 2e7fbb8. A2.5 internal combined-envelope acceptance is merged; public multi-slot transport remains gated. No public release has been approved.

Controlled verification is a separate boundary from the trusted manuscript-checking and evidence commands. It provides explicitly authorized, bounded and recoverable work. It neither hosts agents nor grants publication approval.

## Architecture

```mermaid
flowchart TD
  CLI[Explicit local operator CLI: verified preview] --> M[Durable operation manager]
  MCP[Future authorized MCP controls] -.-> M
  GUI[Future authorized Studio controls] -.-> M
  M --> A[Fixed registration and authority]
  A --> S[Private allowlisted input snapshot]
  M --> J[Exclusive durable state and history]
  S --> X[Restricted Linux parser container]
  X --> V[Validated bounded output]
  V --> R[Immutable parser result]
  R --> J
  J --> F[Fresh parser-only receipt]
  M --> C[Exact interrupted-container reconciliation]
  C --> J
```

The manager, not a transport, authorizes and executes work. Existing inspection services retain their own capability policy. A read-only session cannot enable execution, and no caller-supplied command, environment, host path, image or output selector enters an admitted request.

## Authority and input identity

The first registration supports one fixed Asciidoctor parser operation. A trusted operator selects the canonical workspace, exact local image ID, AsciiDoc entry, explicit regular-file allowlist and limits. The binding and plan/toolchain identities are immutable for the store. The versioned start request accepts exactly schema_version, operation, input_sha256 and idempotency_key. Unknown fields, duplicates, nulls and invalid labels fail closed.

The input manifest sorts portable relative file names and hashes their exact bytes. The initial profile rejects path traversal, symlinks, special files, glob expansion, duplicate names, case-fold collisions and file/directory conflicts. Its allowlist must include the complete present-file include closure. Missing optional inputs are not supported; otherwise staged absence could conceal an existing omitted file. Before execution the manager verifies admitted identity, copies only allowed inputs into a fresh private directory outside the manuscript, and rechecks both source and staged bytes. It repeats identity checks after execution. These checks assume trusted, non-hostile host writers; they are not a race-proof filesystem sandbox or hardlink isolation guarantee.

| Bound | Initial supported maximum |
| --- | --- |
| Input files | 1,024 |
| Individual input | 16 MiB |
| Aggregate inputs | 128 MiB |
| Durable store jobs | 1,024 (operator CLI profile: 128) |
| Execution slots in managed parser | 1 |
| Lifecycle history | 6 events per job |
| Encoded durable result | 12 MiB |
| Aggregate durable results | 128 MiB per store |

## Executor boundary

The verified runtime profile is a nonroot Linux user with access to a trusted local Docker daemon and cgroup v2. The reviewed local image contains the fixed parser script and Asciidoctor 2.0.23. The executor uses the system Docker executable, explicitly selects the local Unix socket, uses a private empty configuration and reduced environment, and verifies the image ID and absence of image-declared volumes.

| Restriction | Configured limit or policy |
| --- | --- |
| Network and IPC | None |
| Root and input filesystems | Read-only |
| User and capabilities | Nonroot; all capabilities dropped; no privilege escalation |
| CPU / memory / swap | 1 CPU; 256 MiB memory; no additional swap |
| Process count | 64 |
| Scratch | 16 MiB tmpfs; noexec, nosuid, nodev |
| Open files / individual file size | 256 / 16 MiB |
| Attached output / errors | 8 MiB / 64 KiB |
| Execution deadline | 30 seconds |
| Logging, healthchecks, restart | Disabled |
| Image pulling | Disabled |
| Host output mount | None |

Only the fixed parser argv is supported. The backend checks actual container exit status, semantic schema, parser identity and all observed includes/source labels. Output overflow cancels the attachment; independent cleanup removes the exact created container and checks absence. An ambiguous create, uncertain cleanup or failed identity check cannot yield successful output.

The daemon, reviewed image and private staging are trust dependencies, not a multi-tenant sandbox. Docker group membership is powerful host authority. Runtime probes have tested the configured limits on the CI Linux runner; other kernels, filesystem implementations, Docker configurations and host architectures are not implied supported.

## Durable lifecycle

```mermaid
stateDiagram-v2
  [*] --> queued: authorized admission committed
  queued --> running: attempt identity committed
  queued --> canceled: canceled before start
  running --> succeeded: output and terminal state synced
  running --> failed: execution or validation failure
  running --> canceled: cancellation and cleanup confirmed
  running --> interrupted: uncertain cleanup or owner loss
  queued --> interrupted: owner loss
  interrupted --> interrupted: exact cleanup observation recorded
```

One cooperating owner holds a permanent Linux advisory lock. The private store uses canonical checksummed schema-2 state, a synced staging file, atomic rename and directory sync before acknowledging a state transition. Admission, idempotency, configuration binding and bounded per-job history are committed together. Store revisions order events; there is no separate external audit journal or wall-clock chronology. Exact replay returns the original job, including after restart; conflicting use of a key fails. Admission and retention are bounded; records are not silently evicted. Development schema-1 stores are rejected, not reset or silently migrated.

The manager persists a job-derived container name before creation and the exact returned container ID before start. A job-owned scratch namespace is never reused. Terminal success requires a separately synced, immutable-by-protocol result record that binds the document and digest to the job and its configuration. A committed result is verified at reopen and read; orphaned outputs are never promoted. State and artifact commit failures poison the current owner, withholding uncertain success. Active execution/reconciliation holds an ownership lease; closing the store cannot release its lock while such an attempt is active.

The initial operator CLI uses one foreground admit-and-run call. Detached workers and a separate submit/start pair are not supported. A second process cannot acquire the same store during execution. See the [operator CLI guide](../operator-jobs.md).

## Result scope and freshness

The controlled-parser-only receipt contains the job identity, binding, plan, toolchain, input, exact container, result and document digests and terminal commit revision. Its canonical digest is stable across replay and restart. Before returning document bytes, the manager checks source identity, committed artifact integrity and semantic content, then checks source identity again. Changed inputs return stale status without receipt/document bytes; missing input is unavailable. Tampering fails closed.

This receipt is **not** the existing full publication evidence receipt. It cannot establish example correctness, API coverage, index accuracy, PDF quality or release readiness. Full publication evidence integration must preserve the distinction between completed stages and those not run.

## Recovery and quarantine

Reopening an abandoned active store records queued/running jobs as interrupted and quarantines new admission. Exact replay, status and recovery inspection preserve the original job and key. The manager does not retry uncertain work. A cancellation request is not confirmation that the process stopped.

An interrupted job with a persisted exact container ID may be reconciled against the same trusted daemon. The manager verifies exact name, ID, reviewed image and job/binding labels before removing that container. A confirmed absence observation is recorded once with the terminal job history; later reconciliation rechecks the daemon without overwriting the observation. Unknown IDs, mismatched ownership, delayed ambiguous creation, daemon failure or uncertain scratch remain unresolved.

The operator must stop admission, preserve the original state and results, reconcile known exact identities and review uncertain scratch and daemon state. Do not delete or reset the store to bypass quarantine. No API clears quarantine; an independently reviewed replacement context requires confirmed cleanup and an explicit operator decision, not an automatic retry. Idempotency and ownership are scoped to one fixed store, not global across independently created stores.

The process-death tests do not establish hardware power-loss durability or recovery after daemon replacement. The local filesystem and daemon are trusted, and privileged/same-UID hostile mutation remains outside the contract.

## Verified acceptance record

These are precise checkpoints, not public release tags. Full core and MCP regressions passed on the final internal checkpoint.

| Checkpoint | Evidence |
| --- | --- |
| A2.0 authorization, replay, bounded state and race tests | [c08d4b2 operation tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47081352722) |
| A2.1 deterministic bounded input staging | [1c10900 operation tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47082891846) |
| Real parser isolation, resource enforcement and cancellation with child cleanup | [d4aff44 runtime tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47085811193) |
| Durable state, subprocess death and exclusive ownership | [d137ac5 operation tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47088200645) |
| Immutable artifacts, corruption rejection and orphan withholding | [2f4ca96 operation tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47089009851) |
| Actual managed parser execution, persisted identity and replay | [93a535b runtime tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47089333339) |
| Actual manager process death and exact container reconciliation | [659b745 runtime tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47089682195) |
| Managed running cancellation and stale admission | [92cb9f9 operation tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47089841725) |
| Transition history, fresh parser receipt, ownership lease and persistent reconciliation | [5dc3f02 operation tests](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973319), [core](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973396), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47090973260) |

The [operator CLI binary gate](https://github.com/blackwell-systems/bibliomatics/actions/runs/47092672842) and [integrated core](https://github.com/blackwell-systems/bibliomatics/actions/runs/47092671473) and [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47092672832) passed on d6dce07; the consolidated documentation core gate also passed on 3b5453d.

The dedicated operation workflow uses Go 1.23.12, strict formatting, vet, repeated race tests and actual disposable Docker fixture/probe images. The core and optional MCP workflows remain independent regression and packaging gates. The probe image is test-only, never a production registration.

## Remaining roadmap

| Phase | Status and gate |
| --- | --- |
| A2.0 | Verified nonexecuting contract |
| A2.1 | Verified restricted parser profile |
| A2.2 | Verified internal durable parser manager; conservative recovery only |
| A2.3 | Verified operator CLI; separate MCP control capability and client tests pending |
| G2 | Accepted restricted parser supervision; additional authority gated |
| A2.4 | Deferred additional example, index, render and PDF profiles; full publication receipt integration |
| A2.5 | [Coordinated parallel execution](parallel-execution.md): shared live owner and internal combined envelope accepted; public multi-agent transport gated |

Before enabling agent or browser execution, verify denied authority, strict request/response schemas, fixed workspace and toolchain binding, active-job supervision, cancellation, replay, fresh evidence, interruption recovery, quotas and adapter parity. A transport must not invoke the trusted CLI runner or expose arbitrary paths. Broader supported-host enforcement, daemon interruption/replacement procedures and maintainer release/redistribution review remain gates. Additional operation profiles require their own isolation and resource acceptance.

See [agent roadmap](../agent-roadmap.md), [Studio roadmap](../studio-roadmap.md), [architecture](architecture.md), [security](security.md), and [evidence](../evidence.md).
