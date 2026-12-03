# Experimental PostgreSQL foreground operator preview

**Current scope:** The optional PostgreSQL Linux executable and filesystem-to-PostgreSQL cutover/resume are implemented and verified with native PostgreSQL TLS and real Docker. Native server restart remains a release gate. See [persistence profiles](../../docs/persistence-profiles.md) and [release acceptance #2](https://github.com/blackwell-systems/bibliomatics/issues/2). Historical checkpoint descriptions below are retained as evidence, not current blockers.

The optional Linux executable shares the standard job CLI and accepts foreground jobs and explicit offline migration. Jobs require `--state-provider postgres` on every action, with no implicit selection or fallback.

Build from this module:

```bash
CGO_ENABLED=0 go build -mod=readonly -o ../../build/bibliomatics-postgres ./cmd/bibliomatics-postgres
```

The trusted launcher must supply BIBLIOMATICS_POSTGRES_DSN (a postgres URL with explicit verify-full and sslrootcert), BIBLIOMATICS_POSTGRES_SCOPE (unique pre-reviewed scope) and BIBLIOMATICS_POSTGRES_DEPLOYMENT (a stable reviewed 64-character lowercase hexadecimal deployment identity). Do not put credentials in shell history, source files or logs. Inject these settings through a trusted local process environment. No cloud provisioning is performed. The deployment identifier is not a cryptographic server attestation. The launcher binds endpoint, database, user, scope and TLS hostname into the local durable configuration; credential rotation that preserves these identities is separate from relocation.

Use the existing [operator guide](../../docs/operator-jobs.md) for the reviewed parser image and explicit input allowlist. The private store must remain on its original local filesystem and machine. Docker only; no Podman, remote job API or automatic failover.

This is a verified experimental preview, not an accepted public distribution. Actual separately built binary, TLS/role isolation, active-attempt recovery and integrated packaging passed at 0dd2a93. Dependency/security/distribution review and actual server restart remain gates. Raw driver errors are redacted at the executable's state session boundary. The PostgreSQL administrator and launcher are trusted; this is not a multi-tenant isolation or distributed fencing mechanism.

### PostgreSQL active-disconnect and optional operator checkpoint

[0dd2a93](https://github.com/blackwell-systems/bibliomatics/commit/0dd2a93420947cf2157ae934dbbfe31a6eef2720) passed [actual PostgreSQL, active Docker disconnect, reconciliation and separate executable](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221350), [integrated packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221624) and [AWS contracts](https://github.com/blackwell-systems/bibliomatics/actions/runs/47168221381). Shared launcher code passed SQLite and MCP on 436f988 (47163709550, 47163709683). Merged at restricted experimental scope. The interrupted job returns an unavailable inspection without receipt/document/success digest; the prior failing assertion expected an error instead. The actual slow parser test confirms no successful acknowledgment, exact interrupted history/replay, explicit absence reconciliation and persistent quarantine. The optional jobs-only PostgreSQL launcher requires explicit selection, trusted verified TLS configuration, local owner and Docker. No automatic takeover, immediate watchdog, live production deployment or distribution approval.

AWS opt-in actual service acceptance harness 0ebdd12 compiled and passed ordinary SDK request-contract checks (47168460611); live test deliberately skipped absent explicit disposable scope and credentials. No external resources provisioned. Migration retirement a39cf0e passed controlled 47168827952; stacked one-way filesystem-to-SQLite cutover 21faaa8 is in acceptance. No public migration or automatic recovery.

Remote migration/resume candidate: optional PostgreSQL and AWS executables expose explicit filesystem-to-provider cutover and resume-filesystem-to-provider, requiring original registration, exact paths and distinct confirmation tokens. Resume never seeds or resets state; only fully retired source plus exact pending-only destination, with no active owner name. The two-hardlink intermediate state is deliberately refused for manual review. AWS migration is local-result only. Native PostgreSQL and real Docker/SDK-double recovery fixtures inject failure after retirement; candidate CI pending. No cloud resources or live AWS acceptance.

See [persistence profile and migration scope](../../docs/persistence-profiles.md) for the current compatibility matrix, evidence and explicit exclusions. Remote migration and activation-resume passed primary AWS SDK-double Docker and native PostgreSQL tests on d4b7133 ([AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179439846), [PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179439717)); strict Go formatting regressions were corrected on c68c379. A separate built PostgreSQL CLI cutover acceptance step now verifies actual source retirement, exact replay/result and fresh execution. Combined regression and new executable acceptance remain pending.


## Current migration usage

`bibliomatics-postgres migrate filesystem-to-postgres` takes the original Docker registration and `--store SOURCE --stage STAGE --destination STAGE.postgres --confirm retire-filesystem-source`. The distinct `migrate resume-filesystem-to-postgres` command requires `--confirm activate-retired-postgres-destination` and the same paths/registration. Only a fully retired source and exact inert destination may resume. Stop all source managers; preserve directories and scopes; never remove locks or retry an uncertain cutover. The destination uses a fresh restricted TLS scope.
