# Experimental SQLite storage adapter

This optional Linux/CGO module exercises native SQLite conditional generation transactions. It is storage-only and not selectable by Bibliomatics CLI, MCP or Studio. It does not authorize runtime execution, migration or ownership transfer. The root module remains standard-library-only.

The candidate pins go-sqlite3 v1.14.32 and requires a C compiler. Build/test with extension loading disabled:

```bash
cd storage/sqlite
CGO_ENABLED=1 go test -mod=readonly -tags sqlite_omit_load_extension -race ./...
```

Use only disposable test directories. The prototype requires a private new directory for creation, a stable exclusive local owner lock, a bounded canonical envelope BLOB, DELETE rollback journaling and synchronous=EXTRA. Revision is encoded as a fixed-width unsigned BLOB. No network filesystem or multi-host owner support. Native transaction errors after mutation dispatch poison the session; close and reopen to obtain an authoritative observation. The tests use opaque fixture bytes; the core must independently validate canonical ledger state before any runtime integration.

Acceptance still requires real driver/CI results, process ownership and pressure testing, dependency/security and redistribution review, bounded filesystem accounting for database/journal growth, and a reviewed integration bridge with the existing durable owner. No release or public API guarantee.

Upstream: https://github.com/mattn/go-sqlite3/tree/v1.14.32 (MIT; bundled SQLite public domain). Module checksums are pinned and must be verified by Go's normal checksum database and CI before acceptance.

Additional negatives exercise a separate competing process, cancellation before dispatch, missing rows after initialization and corrupt payloads. The session refuses in-place reinitialization and poisons on an observed missing or corrupt initialized generation.

The core-side candidate bridge validates separately stored revision and configuration metadata against the canonical envelope and restores only through the existing ledger validator. This is not yet wired into a durable manager; the independent SQLite session and the manager must not acquire the same owner lock twice. The next integration checkpoint must assign a single explicit lifecycle owner and keep the local runtime-scope and physical storage checks.

Experimental manager integration candidate: the manager holds its existing parent owner lock, opens a distinct provider session in the reserved state-provider-sqlite-v1 directory, and closes the provider before releasing the parent lock. Default filesystem opens refuse this namespace; provider opens refuse filesystem state. SQLite is not selectable from CLI/MCP/Studio. The existing physical bounded-store profile is refused because its demand formula does not yet include database/journal allocations. The Docker CI fixture exercises actual parser execution, exact replay, wrong-provider denial, exclusive manager ownership and restart-stable receipt. Rootless Podman integrated acceptance remains separate.

The rootless acceptance workflow now compiles the optional SQLite test binary and runs the same manager/replay/receipt checks inside the existing verified user-systemd owner service, with Docker stopped and an empty runtime inventory required afterward. CI evidence is pending; no public Podman/SQLite deployment claim.

A separate disposable 32 MiB ext4 acceptance job consumes actual blocks until ENOSPC, verifies a maximum-generation transaction cannot acknowledge success, reclaims the fixture allocation and reopens to verify exact old bytes. A fresh transaction is tested only after review of the old generation. This does not establish a bounded manager storage formula or automatic retry permission.

Page-budget candidate: fixed 4096-byte page format and 8192-page (32 MiB logical database) ceiling, verified on open and reapplied on the actual transaction connection. A repeated small/8 MiB replacement fixture observes actual database and DELETE-journal file lengths and allocated blocks at precommit/acknowledgment boundaries and after reopen. Its 96 MiB regression ceiling is not a proven journal/VFS or combined physical manager bound. The bounded manager profile remains denied until dedicated-mount journal, scratch/artifact and recovery accounting is accepted.

The separately built [SQLite CLI preview candidate](CLI-PREVIEW.md) uses a shared foreground job handler with explicit selection and a dedicated ext4 Docker profile. It is not accepted for distribution. Its tests must pass before promotion.
