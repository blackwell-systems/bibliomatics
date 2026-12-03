# Experimental PostgreSQL foreground operator candidate

The optional Linux executable shares the standard job CLI and accepts only its foreground jobs actions. It requires explicit `--state-provider postgres` on every operation, with no implicit selection, fallback or migration.

Build from this module:

```bash
CGO_ENABLED=0 go build -mod=readonly -o ../../build/bibliomatics-postgres ./cmd/bibliomatics-postgres
```

The trusted launcher must supply BIBLIOMATICS_POSTGRES_DSN (a postgres URL with explicit verify-full and sslrootcert), BIBLIOMATICS_POSTGRES_SCOPE (unique pre-reviewed scope) and BIBLIOMATICS_POSTGRES_DEPLOYMENT (a stable reviewed 64-character lowercase hexadecimal deployment identity). Do not put credentials in shell history, source files or logs. Inject these settings through a trusted local process environment. No cloud provisioning is performed. The deployment identifier is not a cryptographic server attestation. The launcher binds endpoint, database, user, scope and TLS hostname into the local durable configuration; credential rotation that preserves these identities is separate from relocation.

Use the existing [operator guide](../../docs/operator-jobs.md) for the reviewed parser image and explicit input allowlist. The private store must remain on its original local filesystem and machine. Docker only; no Podman, remote job API or automatic failover.

This is a candidate, not an accepted public distribution. Actual separately built binary, TLS/role isolation, active-attempt recovery, dependency review and combined regressions must pass before promotion. Raw driver errors are redacted at the executable's state session boundary. The PostgreSQL administrator and launcher are trusted; this is not a multi-tenant isolation or distributed fencing mechanism.
