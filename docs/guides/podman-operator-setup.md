# Rootless Podman operator setup (verified foreground preview)

The explicit single-slot foreground Podman profile is merged at 1157608. Actual compiled CLI success, replay and process-death recovery passed 47130750431 with Docker stopped. This is a verified source-tree preview, not a published release. The image-build example is not separately certified.

## Host requirements

Use a dedicated nonroot Linux operator account, a working user systemd session with cgroup v2 delegation, rootless local Podman at /usr/bin/podman, seccomp, subordinate UID/GID mappings, and the reviewed immutable local parser image. Podman 5.7.0 is the observed CI version; other versions are not certified by this evidence. Docker is not required at execution time. No remote Podman service, arbitrary runtime flags or automatic fallback is supported.

Install the user systemd slice at ~/.config/systemd/user/bibliomatics.slice:

```ini
[Slice]
CPUAccounting=yes
MemoryAccounting=yes
TasksAccounting=yes
CPUQuota=200%
MemoryMax=1G
MemorySwapMax=0
TasksMax=128
```

```bash
systemctl --user daemon-reload
systemctl --user start bibliomatics.slice
systemctl --user show bibliomatics.slice -p ControlGroup
```

The operator must preserve this slice identity for the life of a registration. Do not stop/recreate it while registered work or recovery is outstanding. The fixed owner service may restart. A reboot, mount replacement, executable update, changed UID mapping or slice identity can invalidate the bound profile. Do not regenerate a report to bypass the original registration.

## Dedicated runtime filesystem

Ask the host administrator to provision a dedicated non-thin-backed whole ext4 filesystem, mounted read/write at an absolute canonical path, with no aliases or nested mounts. It must be exclusively owned by the nonroot operator, mode 0700. Do not format an existing disk or use an existing production Podman storage directory. The disposable CI fixture uses a 6 GiB filesystem and approximately 196,608 inodes; actual required capacity varies with image and VFS copying. Reserve at least 512 MiB and 8,192 free inodes beyond existing runtime contents. These thresholds are admission checks, not allocations.

Set MOUNT to the provisioned mount and create the private immediate child directories:

```bash
export MOUNT=/absolute/path/to/dedicated-runtime
mkdir -m 0700 "$MOUNT/home" "$MOUNT/graph" "$MOUNT/run"
```

The manuscript, job store and profile should live outside this filesystem in private operator-controlled locations. The job store is logically bounded; its host filesystem, session runtime directory and independently managed session helpers are not covered by the runtime filesystem guarantee.

## Provision the parser image

Review the pinned base image and parser script. Build from a reviewed local source, or import an operator-reviewed archive, into the exact private runtime. For example from the repository root:

```bash
uid=$(id -u)
pm() {
  env -i PATH=/usr/bin:/bin HOME="$MOUNT/home" LANG=C LC_ALL=C \
    XDG_RUNTIME_DIR="/run/user/$uid" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$uid/bus" \
    /usr/bin/podman --remote=false --root "$MOUNT/graph" \
    --runroot "$MOUNT/run" --storage-driver=vfs \
    --cgroup-manager=systemd --events-backend=file "$@"
}
pm build -t booktool-isolated-parser:local -f - . <<'DOCKERFILE'
FROM ruby:3.3-slim@sha256:cda9dadf8f3f78c2e0021dc2932170ddf461ff1269ab96e0f931320a315c7b7c
RUN gem install asciidoctor -v 2.0.23 --no-document
COPY internal/asciidoc/assets/asciidoc_ast.rb /opt/booktool/asciidoc_ast.rb
DOCKERFILE
image=$(pm image inspect --format '{{.Id}}' booktool-isolated-parser:local)
image="sha256:${image#sha256:}"
mkdir -p build
go build -o build/bibliomatics ./cmd/bibliomatics
```

Image provisioning may access the network and is outside the restricted execution boundary. The pinned base and gem version do not constitute reproducible-build attestation. The executor never pulls images. The build command above is an operator example, not the exact CI image-build path (CI imports Docker-built images and stops Docker before execution).

## Foreground commands

Use the same fixed service name for each sequential invocation. Do not overlap invocations, and do not stop the slice between commands.

```bash
bin="$(realpath build/bibliomatics)"
owner() {
  systemd-run --user --wait --pipe --collect --service-type=exec \
    --unit=bibliomatics-owner.service --slice=bibliomatics.slice \
    --setenv=GOMAXPROCS=2 "$bin" "$@"
}
umask 077
parent=$(mktemp -d)
profile="$parent/profile.json"
owner jobs preflight --backend podman --runtime-mount "$MOUNT" \
  --image-id "$image" > "$profile"
```

A nonzero preflight means stop and diagnose. The JSON report is an observation, not a grant of execution authority; its execution_enabled field is false. Retain it unchanged. It is local configuration, not an agent request.

```bash
binding=(--backend podman --runtime-mount "$MOUNT" \
  --podman-profile "$profile" --root "$(realpath examples/quickstart)" \
  --store "$parent/jobs" --image-id "$image" --entry book.adoc \
  --input book.adoc --input hello.go --allow parse)
owner jobs init "${binding[@]}"
owner jobs input "${binding[@]}"
# Substitute the returned input digest:
owner jobs run "${binding[@]}" --input-sha256 INPUT_SHA256 \
  --key podman-operator-0001
owner jobs list "${binding[@]}"
owner jobs result "${binding[@]}" --id JOB_ID
```

Use the same idempotency key for retry of the same intended operation. An exact replay does not start a new container. The public CLI remains single-slot even though the internal two-slot engine has passed runtime acceptance.

## Recovery and troubleshooting

After abrupt owner death, reopen the original store with the original report and binding. A nonempty inventory is expected during recovery; do not rerun preflight as a prerequisite. Reopening may persist interruption and quarantine.

```bash
owner jobs list "${binding[@]}"
owner jobs reconcile "${binding[@]}" --id INTERRUPTED_JOB_ID
```

Reconciliation only observes absence after exact same-scope ownership validation. It does not clear quarantine, release retained resources, replay the workload or remove uncertain scratch. Do not use prune, reset, broad container removal or store deletion to bypass the recovery contract.

| Observation | Check |
|---|---|
| Owner service rejected | Exact /proc/self/cgroup path and fixed service name; user systemd session |
| Aggregate mismatch | Original slice identity, memory.max, memory.swap.max, pids.max and cpu.max |
| Rootless runtime unavailable | Fixed executable, private directories, subordinate mappings, cgroup v2, seccomp, local mode |
| Storage rejected | Dedicated whole ext4 mount, ownership, canonical path, available blocks and inodes |
| Image rejected | Exact local SHA-256 image ID, no unsupported volumes, reviewed image |
| Inventory nonempty | Preserve state; inspect original interrupted store and use exact reconciliation |
| Profile mismatch | Original report and original workspace/store/image/allowlist; no silent rebind |
| Quarantined store | Retain evidence and scratch; no automatic retry or reset |

The resource envelope covers the owner, ordinary inherited CLI descendants, container payload and monitor. Independently managed user-session services/helpers and other host filesystem writes remain outside the verified boundary. Do not interpret this as hostile-host protection. See [execution backends](../execution-backends.md) and [operator jobs](operator-jobs.md).

Treat a preflight report as specific to a private runtime scope and retain it with the corresponding store. Do not share runtime roots between unrelated owners or use the host user-session runtime directory as a storage root. An occupied scope or unexpected container inventory is a denial, not permission to remove containers. The acceptance suite tests these denials with disposable fixtures.
