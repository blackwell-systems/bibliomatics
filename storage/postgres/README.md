# Experimental PostgreSQL provider

Storage-only candidate using pgx v5.13.0 (separate module). Provision Schema explicitly. The session holds a dedicated database connection and session advisory lock; no automatic reconnect, distributed owner transfer or runtime authority. Conditional replacement compares exact revision, configuration and digest inside a native transaction, with primary and durability checks. Unknown mutation outcome poisons the session. Reopen and inspect exact bytes, never repeat execution automatically.

The disposable CI service tests real transactions, contention, 8 MiB payloads and lost acknowledgments. The test service uses local unencrypted transport only; production TLS, role isolation, server restart and terminated connections, verified dependency lock and notices, and local runtime ownership integration remain gates. CI generates the candidate go.sum for review; it must be committed before acceptance. No supported provider selection or release.
