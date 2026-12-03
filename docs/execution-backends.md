# Execution backends: daemonless execution (E0–E5)

**Priority:** next engineering phase, after the current combined resource-envelope checkpoint and coordinated [Bibliomatics name migration](name-migration.md). Finish this contract and acceptance work before finalizing execution-enabled MCP and Studio, adding new privileged operation profiles, or exposing a public multi-slot manager.

**Status:** E0a internal lifecycle extraction candidate; subsequent backend work planned. The existing reviewed Docker parser backend remains the verified implementation. No Podman or direct OCI execution is currently supported. Do not infer new security or host-support claims from this document.

## Motivation and boundaries

The project owns operation authorization, durable identity, idempotency, scheduling, cancellation, result validation, and recovery. It should not require an always-running shared Docker daemon in every controlled execution deployment. A daemonless backend may eliminate that daemon dependency and the Docker socket from the manager's trust boundary. It does not eliminate monitor processes, runtime state, kernel limitations, provisioning, or cleanup obligations. The current Docker daemon and its runtime overhead are outside the verified supervisor and worker cgroups; compare actual resource attribution rather than promising complete isolation.

Keep the root Go module standard-library-only. Invoke reviewed external executables with fixed argv and controlled environments. Do not implement a container runtime, host namespace manager, image builder, registry client, general shell, or automatic privilege escalation. Rootless execution is a separate acceptance claim; a nonroot client talking to a privileged daemon is not rootless execution. macOS/Windows host execution is not implied by Linux acceptance or binary cross-compilation.

## Architecture

```mermaid
flowchart TD
  T[CLI / MCP / Studio: separate authority] --> M[Durable operation owner]
  M --> P[Registration, immutable inputs and resource policy]
  P --> B[Backend-neutral lifecycle contract - planned]
  B --> D[Docker adapter - existing behavior]
  B -. planned .-> L[Local rootless Podman]
  B -. optional feasibility .-> O[Direct OCI runc or crun]
  D --> K[Linux kernel isolation]
  L --> K
  O --> K
  B --> R[Bounded output and cleanup observations]
  R --> M
  M --> E[Durable result, evidence and recovery]
```

The contract must express the manager's actual requirements rather than pretending every runtime has the same container lifecycle. Keep backend-specific handles and observation rules private. Bind the runtime kind, reviewed executable/version identity, immutable image or bundle identity, isolation policy version, and operator-selected runtime state scope to the registered plan and durable configuration. A toolchain change must never reinterpret an existing attempt or silently choose another backend.

## Delivery order

| ID | Scope | Acceptance |
| --- | --- | --- |
| E0 | Extract existing Docker behavior behind an internal backend-neutral contract | No public API changes; identical Docker acceptance, including real outage and process-death recovery; old durable state either explicitly supported with the exact original semantics or rejected safely. |
| E1 | Implement local, daemonless rootless Podman for the fixed parser profile | No Docker socket, no remote Podman service, no automatic pull; immutable reviewed image, fixed private runtime/storage scope, actual rootless identity and cgroup v2 delegation checks. |
| E2 | Independently verify parity and negative paths | Real two-slot isolation, byte-equivalent semantic results, resource and storage bounds, cancellation, restart, ambiguous creation, missing/replaced runtime, and orphan reconciliation tests for each backend. |
| E3 | Evaluate direct OCI bundle execution using runc or crun | Reviewed read-only rootfs and fixed OCI config, namespace and cgroup setup, identity-bound runtime state, no registry/network dependency during execution. Document privileged and rootless prerequisites. Implement an experimental backend only if feasibility and trust gates pass. |
| E4 | Measure and compare | Same parser fixture, toolchain and workload; cold/warm startup, wall time, peak RSS, disk, tasks, process counts, concurrent throughput, failure and cleanup behavior. Record host/kernel/runtime versions and methodology. |
| E5 | Operator-selectable verified execution profiles | Explicit selection; fail closed if unsupported; no implicit fallback or runtime switches for retained jobs. Published Linux prerequisites, troubleshooting, CI matrix, receipts and migration policy. |

E0a extracts the existing Docker lifecycle and exact recovery into a typed, internal parser backend interface. The common runner retains staging, semantic validation, source rechecking and verified-byte ownership. It rejects a backend success without exactly one successful verification of the returned bytes. Only Docker is selected; no public selection or state-schema change. E0b must finish backend identity and durable profile/schema design before adding a second runtime. Exact regression and packaging acceptance of E0a remains pending. E1/E2 establish the initial daemonless option; E3 is a gated feasibility decision, not a commitment to ship two direct OCI implementations. Do not block E5 indefinitely on an unjustified second runtime: document the decision and keep the contract extensible. Docker remains supported until a separately reviewed deprecation decision.

## Lifecycle and durable authority

Design the contract around observable capabilities: preflight a reviewed backend/profile; prepare a private attempt with immutable inputs; record durable intent before create; record the returned exact handle before start; attach bounded output; observe exit; request cancellation; confirm termination and absence; reconcile an interrupted attempt against the exact recorded runtime scope. Runtime operations may have ambiguous outcomes. Error or absence from an unavailable or different runtime is not cleanup proof. Keep reservations and scratch on uncertainty; never retry a possibly executed operation automatically or reset quarantine.

The manager owns durable generations and evidence publication, not the backend. It validates the parser result and commits success only after its artifact is durable and required cleanup is confirmed. Backends cannot grant authorization, create publication approval, choose unregistered argv or paths, change the approved image, or bypass resource admission. Store schema compatibility needs explicit tests. Do not turn backend handles into public transport identifiers or leak private runtime paths through agent-visible results.

## Acceptance matrix

Each implemented backend must run the public parser fixture and real runtime probes; mock tests do not establish kernel enforcement.

| Boundary | Required evidence |
| --- | --- |
| Runtime identity | Pinned executable and reviewed image/rootfs; missing, substituted, or changed identity rejected; no pull or silent fallback. |
| Rootless and daemonless claim | Actual process identities and user namespace mappings; no remote API/daemon dependency; inspect actual monitors/runtime processes and privileges. |
| Input/output isolation | Read-only allowlisted staged input; no source writes or unexpected writable mounts; restricted capabilities, network, environment, temp storage, bounded streams and deadlines. |
| Resource enforcement | Actual kernel cgroup membership and controller values; delegated CPU, memory, swap and tasks; aggregate accounting and actual bounded filesystem pressure. Distinguish runtime, monitor and storage overhead outside any boundary. |
| Parallel correctness | Two simultaneous actual attempts; distinct runtime/job/result identities; identical semantic bytes on identical inputs; FIFO, contention and cancellation isolation. |
| Recovery | Actual owner death, runtime unavailable/replaced, ambiguous create, stale handle, interrupted start, cleanup failure, retained charge and scratch, restart-stable exact replay; never acknowledge false success. |
| Distribution | Independent build/packaging, real supported-host smoke tests, runtime dependency and license review, no bundled runtime absent a separate decision. |
| Public interface | Existing inspection stays read-only; selected backend is operator policy; registered operation requests and receipts remain backend-neutral at the transport boundary. |

Compare local Podman monitor processes, rootless storage drivers and cgroup delegation explicitly. For direct OCI, review bundle creation, rootfs verification, mounts, user mappings, capability sets, seccomp, runtime state and cleanup before any support claim. Do not substitute a weaker process sandbox for the verified container profile.

## Related contracts

- [Parallel execution and resource limits](parallel-execution.md)
- [Controlled verification](controlled-verification.md)
- [Operator jobs](operator-jobs.md)
- [Agent roadmap](agent-roadmap.md)
- [Architecture](architecture.md)

The first extraction intentionally retains the existing Docker-specific image profile, engine/container fields, and recovery identity contract. It does not yet make old durable states portable to other runtimes. The backend contract must evolve with explicitly versioned identity and compatibility tests before E1.

E0b first checkpoint adds explicit internal Docker identity (kind, policy version, executable digest, expected engine scope) into a version-2 registered plan. The zero identity continues to mean exactly the legacy Docker v1 profile; its plan encoding and store/receipt schemas are unchanged. Unknown or partial profiles fail selection, not fall back. An explicitly pinned profile requires a separately initialized store and checks the system binary before execution/reconciliation and the engine identity before creation. The trusted host remains responsible for runtime stability; hashing before use does not prevent privileged TOCTOU substitution. This is not a portable runtime handle schema or a public backend selector. E0b remaining: real pinned-profile acceptance, backend-neutral durable attempt handles/observations and compatibility tests before adding Podman. CI pending.

E0b durable handle checkpoint: explicit registrations now carry backend kind and expected runtime scope in addition to the v2 plan digest. Admitted jobs record the explicit kind; restoration checks it against registration, and scope must match before recording a container identity. A typed internal runtime handle projects kind, scope, name and exact ID from persisted Docker fields. Empty kind retains legacy Docker interpretation and omits new fields from canonical encoding. This is a compatibility bridge, not a general-purpose alternate runtime encoding. Actual CI exercises success, mismatched scope and executable denial, restart-stable handle/receipt and tampered durable state rejection. No public selector; Podman requires its own validated handle encoding and recovery rules. Await exact CI.

### E1 preparation: local rootless preflight candidate

An inspection-only Linux probe uses the fixed `/usr/bin/podman`, checks its reviewed digest, explicitly disables remote operation, supplies a minimal environment and distinct operator-owned private home/graph/run directories, and requests bounded JSON info. Initial experimental storage driver is VFS to avoid assuming overlay support; it is not a storage efficiency recommendation. Require Linux, rootless mode, nonremote service, seccomp, systemd cgroup manager, cgroup v2 and exact observed storage paths. No container creation or image pull, no runtime selection, no durable scope claim. See [Podman global options](https://docs.podman.io/en/stable/markdown/podman.1.html) and [info fields](https://docs.podman.io/en/latest/markdown/podman-info.1.html). Dedicated disposable CI installs Podman and observes the actual rootless runtime; tests reject altered info and executable identity. This only establishes preflight observations, not actual delegation, namespace mapping, isolation, monitor containment, durable identity or recovery. E0b acceptance and E1 lifecycle/identity design remain prerequisites to enabling execution.

Preflight correction f05b729 passed actual rootless Podman inspection in CI 47113511237. The next inspection-only candidate reads actual rootless UID/GID maps with fixed `podman unshare /bin/cat` commands, rejects host-root/overlapping mappings, and derives an experimental scope digest from executable identity, observed runtime version, boot ID, nonroot owner, private directory device/inode identities and mapping ranges. Distinct storage scopes cannot be treated as equal by this observation. Deliberately fail across reboot; recovery policy is not yet defined. No container execution or durable registration is enabled. Scope digests are observations, not authentication of runtime state or proof of container absence. Actual namespace mapping, cgroup delegation for workloads, monitor containment and bounded runtime storage still require separate acceptance. See [Podman unshare](https://docs.podman.io/en/latest/markdown/podman-unshare.1.html).

### E1c first lifecycle candidate

The rootless mapping/scope workflow passed at fde8b5f; packaging remains gated. A deliberately non-durable Podman experiment implements the existing internal parser backend interface but is never returned by production backend selection. It refuses durable callbacks, aggregate host profiles and reconciliation. Use an exclusively owned private runtime scope, pinned image and executable, keep-id nonroot mapping, fixed argv, network/IPC isolation, read-only root and nonrecursive read-only staged input, bounded tmpfs/output, per-container limits and no pull. Confirm the exact container ID in an otherwise empty scope, check exit status, use the shared document verifier, remove only that ID and reobserve the same scope and empty container list. Ambiguous outcomes retain scratch. CI provisions reviewed parser/probe images using a Docker archive during setup only; Podman lifecycle commands are local and have no Docker socket dependency. Real parser, isolation probe, output overflow and failed-output tests are candidates pending CI. Aggregate runtime storage, monitor cgroups, process death, parallelism, durable registration/handles and reboot policy remain outside this experiment. The VFS storage driver is not yet bounded. No public runtime option or execution authority.

E1c follow-up: actual parser/isolation lifecycle passed at 945cebd (47114822467). The next candidate serializes cooperating experimental scope owners using a private persistent flock inode, retains the lease through cleanup, rejects unsafe lock aliases, and exercises cancellation after observing a running container with the existing forked-child probe. Tests require clean cancellation, empty runtime scope, removed staged scratch and released lease. CI explicitly stops Docker service and socket after local image provisioning before executing the Podman tests. This does not prove isolation against non-cooperating runtime clients, monitor disappearance, owner-death recovery or bounded storage. Still experimental; packaging and exact acceptance pending.

E1c lifecycle 945cebd passed all four exact gates and merged. Cancellation/ownership e4f0a19 passed live cancellation with Docker service/socket stopped, but the kernel probe failed the final exit-state observation; no isolation regression has been ruled out by that run. Add an explicit bounded Podman wait for the exited condition followed by independent exit inspection, with diagnostic categories and negative terminal-state tests. This addresses possible asynchronous exit publication without accepting a weaker terminal condition. Exact rerun required.

E1e recovery preparation adds a real owner-death test in the disposable daemonless environment. A separate Go process owns the scope and starts the fork probe; the trusted test parent observes the exact running ID, kills the owner, reacquires the lock, verifies retained scratch and the same runtime scope, rejects a mismatched scope, and cleans up only the exact observed ID. Scratch remains retained even after cleanup. This is deliberately not a durable reconciliation implementation: the ID is observed by the test parent, not committed by a durable manager, and no new execution or automatic replay is authorized by the test. Pending exact CI. Next implement durable intent/handle ordering, record and recovery compatibility, and fail-closed ambiguity handling.

E1e durable integration candidate: explicit Podman policy v1 with boot-bound scope and private path configuration in a v3 parser plan; legacy Docker plan encodings remain unchanged. Internal manager only, single slot and logical resource policy required; reject Docker-specific host/storage/supervisor envelopes. Persist registered kind/scope using existing tagged compatibility fields, persist scope before create and full ID before start, name and label ownership verified before launch and cleanup. Recovery observes or removes only the recorded exact ID under the same scope lock and does not clear quarantine or release scratch/charges. No public CLI/MCP/Studio selector. Physical storage/monitor limits and independent owner-death durable acceptance still outstanding. Candidate pending tests.

Real registered-manager acceptance candidate exercises separate Podman registration/store, rejects Docker store inheritance and unsupported two-slot selection, runs the actual local parser with Docker stopped, verifies the exact tagged persisted handle, reopens the store, checks idempotent replay and identical receipt digest, and requires empty runtime and scratch cleanup. Negative ownership tests check ID, name, image, binding and restricted-parser label. This is a new candidate, not accepted. The durable owner-death test still needs to verify store interruption and reconciliation through the manager, beyond the existing standalone owner-death probe.

Durable owner-death acceptance candidate adapts the existing Docker manager crash test to the explicit rootless Podman registration. A separate manager creates the durable store and starts the fork probe. Parent waits for a canonical persisted running record with reservation, tagged scope and exact ID plus actual running container, kills the owner, then reopens the store. Require Interrupted, retained reservation/scratch, persisted exact-ID reconciliation, restart-stable history and idempotency replay, refusal of fresh admission, and no result publication. Repeated reconciliation must reobserve absence without rewriting history. This is a candidate test, not accepted. No automatic resumption or public selection.

### E2a: dedicated runtime-root storage candidate

Optional v4 Podman registration binds a dedicated ext4 mount identity, bytes and inode capacity for the private Home, GraphRoot and RunRoot (distinct immediate children). v3 remains the experimental unbounded profile, with unchanged plan bytes. Reuse the existing Linux whole-mount inspection, including mount alias/child rejection, ownership and capacity checks; verify identity during execution and reconciliation, and check conservative fixed headroom before scope operations and creation. This is a physical filesystem ceiling for the named roots only, not a guarantee that VFS copies fit or that user-session runtime files, temporary helper storage, monitor processes or the rest of the host are bounded. Operator must provision non-thin backing and exclude other writers. A changed mount quarantines the attempt; headroom exhaustion before create denies execution. Recovery checks identity without requiring admission headroom. Candidate pending real filesystem pressure acceptance.

Dedicated storage acceptance candidate provisions a non-sparse 3 GiB ext4 image with fixed inode count, loads the local images onto its private runtime roots, and runs the existing daemonless acceptance plus v4 registered pressure tests. Observe actual block ENOSPC, separate byte and inode headroom refusal before create, no runtime ID or retained charge on definite pre-create refusal, and a successful new job with stable receipt after reclaim. Wrong mount identity and storage-policy downgrade rejected. The state store remains on a separate local filesystem. Tests are pending, not a whole-host storage or admission-reservation claim.

### E2b preparation: monitor attribution

The live cancellation test now additionally observes the exact payload and conmon process generations from Podman inspection plus host `/proc` start time, effective UID and unified cgroup membership. Check actual payload CPU/memory/swap/PID controller values and observe that both recorded process generations cease to be live after cancellation. Record the actual monitor cgroup without assuming it inherits the payload limits. This is a diagnostic acceptance test, not monitor containment, process-wide enumeration or runtime cleanup authority. See [Podman container inspect](https://docs.podman.io/en/latest/markdown/podman-container-inspect.1.html) and [cgroup options](https://docs.podman.io/en/stable/markdown/podman-run.1.html). Next evaluate a reviewed rootless systemd aggregate envelope for monitor and payload, and separate helper-process attribution. Exact CI pending.

The first bounded 3 GiB/65,664-inode fixture failed actual CI 47119699549: after VFS image/container activity only 5,801 inodes remained, below the unchanged 8,192 minimum, and probe creates failed. This is evidence that fixture capacity was insufficient, not proof that every create failure had the same cause. Enlarge only the disposable test filesystem to 6 GiB/approximately 196,608 inodes, retain physical limits and the same 512 MiB/8,192 free headroom, and capture block/inode usage after image load and on failure. Rerun all actual workload/pressure/monitor acceptance gates. No host-wide containment claim.

### E2b aggregate slice feasibility experiment

A test-only disposable rootless user-systemd slice requests a 2-CPU quota, 1 GiB memory ceiling, zero swap and 128 tasks. The actual workload uses Podman's documented `--cgroups=enabled` and `--cgroup-parent=bibliomatics.slice`, and the test independently reads kernel controller values and checks both payload and conmon cgroup paths against the exact slice subtree. Reject prefix collisions, observe both process generations end after cancellation, and retain exact-ID cleanup. This does not select a production profile or enforce the envelope on Podman CLI/helper processes. If conmon is placed elsewhere or delegation is insufficient, the experiment fails rather than claiming containment. See [Podman run](https://docs.podman.io/en/stable/markdown/podman-run.1.html) and [systemd resource control](https://www.freedesktop.org/software/systemd/man/latest/systemd.resource-control.html). Actual acceptance pending.

E2a and E2b feasibility accepted: 47120480630 passed real bounded storage and payload/conmon attribution; 47120904175 passed actual same-slice containment and process cleanup (native formatting gate separately failed). Candidate v5 binds the exact boot-scoped rootless systemd slice path and kernel device/inode identity to the existing v4 storage profile, checks actual controller limits and cgroup v2 identity before create and during scope validation/reconciliation, and uses the accepted fixed cgroup flags. Rerun the real durable success/restart and owner-death cases under the slice. This is a trusted-operator internal single-slot profile, not a guarantee of continuous membership validation, helper/CLI containment or arbitrary host protection. No public selection or parallel execution.
