# Controlled parser jobs (Linux operator CLI verified preview)

The operator interface is for a trusted local operator, not an agent-supplied shell, arbitrary plan or remote executor. It supports a single parser-only foreground registration on a reviewed Linux host with cgroup v2, using Docker by default or explicitly selected rootless Podman. The underlying manager has passed internal isolation and recovery tests; the Docker CLI fixture passed at d6dce07 and the rootless Podman compiled CLI and full regression gates passed at 1157608. No release has been published. Concurrent live control and multi-slot execution are separate [roadmap gates](../parallel-execution.md).

## Prepare a reviewed local image

From the repository root, review the parser script and pinned dependencies before building:

```bash
docker build -t booktool-isolated-parser:local -f - . <<'DOCKERFILE'
FROM ruby:3.3-slim@sha256:cda9dadf8f3f78c2e0021dc2932170ddf461ff1269ab96e0f931320a315c7b7c
RUN gem install asciidoctor -v 2.0.23 --no-document
COPY internal/asciidoc/assets/asciidoc_ast.rb /opt/booktool/asciidoc_ast.rb
DOCKERFILE
image=$(docker image inspect --format '{{.Id}}' booktool-isolated-parser:local)
mkdir -p build
go build -o build/bibliomatics ./cmd/bibliomatics
```

Run as a nonroot user with access to the trusted local daemon. Docker access is powerful host authority. The executor does not pull an image or accept a tag. A pinned base and gem version are not a reproducible-build attestation.

## Initialize and run the public fixture

Use a private operator-owned parent outside the manuscript workspace. The store path must not exist at initialization. Keep the same binding on every invocation; a different image, entry, root or allowlist is rejected rather than silently reusing prior authorization.

```bash
parent=$(mktemp -d)
binding=(--root examples/quickstart --store "$parent/jobs" \
  --image-id "$image" --entry book.adoc --input book.adoc \
  --input hello.go --allow parse)

build/bibliomatics jobs init "${binding[@]}"
build/bibliomatics jobs input "${binding[@]}"
```

Copy the returned input SHA-256 into the next command. Use a unique key of 16–128 permitted ASCII characters per intended operation; keep the same key on a retry.

```bash
build/bibliomatics jobs run "${binding[@]}" \
  --input-sha256 INPUT_SHA256 --key operator-fixture-0001
build/bibliomatics jobs list "${binding[@]}"
build/bibliomatics jobs status "${binding[@]}" --id JOB_ID
build/bibliomatics jobs result "${binding[@]}" --id JOB_ID
```

A successful run returns a versioned job with its durable history. Exact replay returns the original job and sets replay=true; it cannot start another container. A changed fingerprint with the same key is a conflict. The CLI returns nonzero for a failed or non-successful run; the JSON job may still describe its recorded terminal outcome.

## Interruption and recovery

There is no detached worker or independent submit/start pair in this initial interface. The foreground run holds an exclusive lock; interrupt it with Ctrl-C to request cancellation. A second CLI cannot acquire the store while execution is active. Abrupt process death is different: reopening an abandoned active store records interrupted jobs and quarantines future admission. Even list/status/result open the operator store exclusively and may persist that recovery; these are not read-only publication inspection commands.

```bash
build/bibliomatics jobs reconcile "${binding[@]}" --id INTERRUPTED_JOB_ID
```

Reconciliation can act only on a persisted exact container ID after verifying ownership and image identity. It records observed absence; it never clears quarantine, deletes uncertain scratch or retries an interrupted job. Do not reset or delete the store to bypass recovery. Preserve the original idempotency keys and artifacts. There is no automatic recovery from replaced/unavailable daemons or unrecorded ambiguous creation.

## Scope and limits

The CLI supports one immutable parser registration, one execution slot, 128 retained jobs, 1,024 allowlisted files, 16 MiB per input and 128 MiB total input. Encoded result storage is bounded to 128 MiB per store. No retention eviction or implicit new store is provided. Missing optional includes are rejected. The parser result is not a publication receipt or release approval. Only current input identity and verified committed artifacts yield a document in the result projection. The MCP and Studio interfaces remain read-only. See [controlled verification](../controlled-verification.md), [security](../security.md) and [roadmap](../../ROADMAP.md).

## Explicit rootless Podman preview

`bibliomatics jobs preflight --backend podman --runtime-mount /absolute/private/mount --image-id sha256:...` performs diagnostic discovery, not execution authorization. Run from the operator-provisioned `bibliomatics-owner.service` beneath `bibliomatics.slice` (2 CPU quota, 1 GiB memory, no swap, 128 tasks). The dedicated whole ext4 mount must contain private mode-0700 `home`, `graph`, and `run` directories owned by the nonroot operator. Provision the reviewed image separately; no pull is performed. The command verifies the actual service, local rootless Podman configuration, storage headroom, image metadata and empty inventory, and reports observed identities. It may initialize Podman inspection metadata and retain the private scope lock inode; it creates no job store or container. A successful observation is not execution authority and is not a promise of future availability. `execution_enabled` remains false. Explicit execution uses the original pinned JSON report and the fixed owner service, as described in the setup guide. The compiled single-slot CLI passed actual success and interruption recovery with Docker stopped. Independently managed user-session helpers are not covered. See [execution backends](../execution-backends.md).

See the [rootless Podman operator setup guide](podman-operator-setup.md) for provisioning, pinned configuration, foreground execution and recovery. No public release or MCP/Studio execution is implied.

## Persistence selection and recovery

The commands in this guide use the default filesystem state provider. Runtime backend (`--backend`) is independent of persistence. The optional [SQLite jobs-only executable](../../storage/sqlite/CLI-PREVIEW.md) reuses the same command handler but requires explicit `--state-provider sqlite` on each action, Linux/CGO, Docker and the dedicated ext4 store profile. The internal SQLite Podman fixture does not establish Podman support for that executable. PostgreSQL has accepted internal local-owner integration, active-attempt disconnect recovery and the [separate jobs-only executable](../../storage/postgres/CLI-PREVIEW.md). No automatic provider detection, conversion, fallback, cross-host takeover or active migration. Keep existing stores on their original provider and follow the [persistence roadmap](../persistence-roadmap.md) for exact acceptance and recovery limits.

## Shared job service candidate

A transport-neutral service now binds to an already-open LiveOperator and separates inspection, submission, cancellation and parser-receipt metadata grants. It does not create a store or own the scheduler; a trusted launcher owns shutdown. The existing CLI remains foreground. No execution-enabled MCP or Studio endpoint is registered. Native fake-owner tests and future real owner integration acceptance are distinct gates.
