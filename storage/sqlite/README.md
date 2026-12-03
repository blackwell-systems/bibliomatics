# Experimental SQLite state provider

**Current scope:** The optional SQLite Linux/CGO executable and filesystem-to-SQLite cutover/resume are implemented and verified with native SQLite and real Docker on dedicated ext4. See [persistence profiles](../../docs/persistence-profiles.md) and [release acceptance #2](https://github.com/blackwell-systems/bibliomatics/issues/2). Historical checkpoint descriptions below are retained as evidence, not current blockers.

The optional Linux/CGO module pins go-sqlite3 v1.14.32 and is integrated with the internal foreground parser manager. The root module remains standard-library-only. No public selector or distribution approval.

```bash
cd storage/sqlite
CGO_ENABLED=1 go test -mod=readonly -tags sqlite_omit_load_extension -race ./...
```

The manager owns a stable parent lock and a distinct provider session in the reserved state-provider-sqlite-v1 directory. The default filesystem opener refuses this namespace. Native SQLite transactions use DELETE rollback journaling, synchronous=EXTRA, fixed unsigned revision encoding, bounded canonical generation bytes and exact conditional commit. Uncertain mutation poisons the owner. Never automatically replay uncertain execution; use explicit reconciliation.

Native tests cover subprocess death, stale identity, corruption, exclusive ownership, ENOSPC and exact reopen. Internal manager tests cover Docker and explicit rootless Podman execution, replay and restart-stable receipts. No network filesystem or multi-host owner transfer. The internal one-way filesystem cutover candidate is described below.

The dedicated-mount Docker candidate uses 4096-byte pages, 8192-page logical ceiling and additional 128 MiB conservative admission headroom. A repeated 8 MiB generation replacement fixture observed 16,826,368 allocated bytes for DB plus journal at sampled boundaries. That observation is not a universal VFS bound. The mount supplies the physical ceiling; the diagnostic does not reserve capacity.

Upstream: https://github.com/mattn/go-sqlite3/tree/v1.14.32 (MIT; bundled SQLite public domain). Dependency/security and redistribution review remain required.


### SQLite dedicated-mount checkpoint

[8063684](https://github.com/blackwell-systems/bibliomatics/commit/80636844749b8019dbba98f0a7d055a41a33347f) passed [SQLite and actual ext4 pressure](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857604), [controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857618), [rootless Podman regression](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857655), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857621) and [packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47157857607). The separate internal Docker profile binds a dedicated ext4 mount, 32 MiB logical database page ceiling and conservative additional 128 MiB admission headroom. The pressure fixture checks refusal, exact replay and fresh admission after space is reclaimed. This is not a physical reservation, universal journal bound, or whole-host capacity guarantee. The previous unbounded internal Podman profile remains unchanged. Public selection and distribution review remain gated.

The separate [SQLite CLI preview](CLI-PREVIEW.md) is now merged at experimental scope. Native executable, real Docker execution, pressure and exact replay acceptance 47158864791 passed, with core packaging and MCP. Dependency and redistribution review remains pending.

Experimental one-way filesystem-to-SQLite cutover candidate: identical Docker registration, new dedicated ext4 destination, exact quiescent source under stable lock, independently validated inert stage, historical revision imported via a separate create-only SQLite seed path, preserved job history and artifact bytes. The manager owner.lock is published last, only after durable source retirement and a single activation-intent record. Current and older openers cannot open the inert destination; old source remains archived with no state.json. Failed/uncertain cutover is not automatically retried. Native SQLite/Docker fixture checks exclusive ownership, retired-source denial, no second activation, exact replay/receipt and fresh work. Native and combined regression passed; internal route merged; no public migration command or other provider route.

The explicit offline migration and activation-resume candidate is documented in [CLI preview](CLI-PREVIEW.md).

### Combined persistence tooling candidate

This candidate retains the accepted main source and integrates three independent follow-ups while preserving their commit ancestry:

- [AWS jobs executable](https://github.com/blackwell-systems/bibliomatics/commit/1a488cfabb77a78c41193c3b1b1f461f897355e2): explicit experimental provider and fixed local/S3 result profile, trusted restricted credentials, endpoint override refusal and redacted errors. AWS contract/build/Docker, SQLite and PostgreSQL checks passed on this source; other checks and combined acceptance remain separate.
- [SQLite migration and activation resume](https://github.com/blackwell-systems/bibliomatics/commit/309e502d0eeef2f22fe56d4d1ce9d6959d9e3107): explicit filesystem-to-SQLite command and separately authorized activation resume only after exact durable retirement and inert-destination verification. Never retry, reseed, restore the source or remove an existing destination lock. Controlled operations, AWS and PostgreSQL passed; native SQLite and remaining checks are not yet accepted.
- [Filesystem-to-PostgreSQL migration](https://github.com/blackwell-systems/bibliomatics/commit/95140cf773e3284dfb285d2a8ed44b461d1dd5bd): internal fresh restricted TLS scope, historical generation seeding, pending local owner inode and create-only publication after durable retirement. Native and combined acceptance pending; no public PostgreSQL migration command or remote activation-resume path.

All three are candidates until combined native, controlled, rootless, MCP and packaging gates pass. The [external AWS acceptance checklist](https://github.com/blackwell-systems/bibliomatics/blob/main/storage/aws/DEPLOYMENT-ACCEPTANCE.md) remains separate: no live resources, IAM evidence, production distribution, automatic recovery, universal migration matrix or physical billing/accounting acceptance is implied.
