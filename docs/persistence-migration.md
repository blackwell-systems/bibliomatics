# Offline persistence migration candidate (P5)

The initial private export implementation reads only from an already exclusively owned, quiescent filesystem store. It refuses queued, running or interrupted jobs, quarantine, unknown directory entries, staging and scratch. It verifies exact canonical state and all committed artifacts, builds a deterministic bounded manifest with configuration identity, revision, sizes and digests, and checks the result through the existing ledger validator.

Export data contains private idempotency keys and evidence. It is not a public archive, approval, signature or cutover token. No import, source retirement, destination activation, CLI or transport selection is implemented. Full migration must add durable destination staging, a persistent nonexecuting marker, explicit source retirement and verified receipt/replay parity before cutover. No second execution owner may be enabled.
