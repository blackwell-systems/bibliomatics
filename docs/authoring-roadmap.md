# Reviewed authoring roadmap (A4)

The A3 reference workflow is intentionally separate from applying an agent's changes. A proposal is untrusted data, not an executable patch or permission.

| Milestone | Scope | Gate |
| --- | --- | --- |
| A4.0 | Immutable proposal contract | Exact preconditions, deterministic identity, bounded replacement, path policy, cancellation and mutation tests |
| A4.1 | Receipt-bound proposal preparation | Trusted workspace and allowlist, exact source reads, before/after receipt check, stale suppression |
| A4.2 | Isolated candidate workspace | Complete trusted input staging, no source writes, candidate fingerprint and separately recorded verification |
| A4.3 | Durable review and decision | Exact proposal and candidate evidence identities, authenticated operator authority, replay and stale refusal |
| A4.4 | Apply/recover | Explicit supported transaction boundary, exclusive coordination, crash/partial failure tests, audit and recovery |
| A4.5 | Studio review | Readable diff, affected objects, verification notices, separate approval credential; MCP proposal-only until separately accepted |

A4.0 is a native candidate. It does not open paths, stage real files, run checks, authenticate reviewers, approve or apply edits. The initial path policy only permits explicitly named existing chapter files. Extending to registered examples and draft coverage dispositions requires content-specific policy and tests. Do not include approval fingerprints, claims review status, toolchain/configuration changes, credentials, build plans or publication controls in the proposal authority.

The transaction design must not claim atomic multi-file replacement on an ordinary checkout. Evaluate immutable revision staging and a compare-and-swap publication pointer, or an explicitly journaled operator transaction with failure recovery and documented intermediate visibility. Arbitrary concurrent writers, hard-link aliases and unsupported host filesystem semantics remain outside the current workspace trust model. No implicit git push, external release or publication authority.

A4.1 candidate: separately constructed AuthoringService requires explicit edition, evidence/content reads and a trusted exact chapter allowlist. It matches the same local publication scope as graph inspection, validates the strict proposal envelope, reads only regular source bytes whose exact hashes were recorded by the pinned current receipt, and rechecks the receipt before returning an immutable preview. Unrecorded paths are denied even if allowlisted; stale receipts withhold proposals. No transport registration, filesystem writes or authenticated approval. Actual synthetic sealed-receipt acceptance covers allowed, denied, unrecorded and changed paths. This continues the trusted local workspace assumption, not race-free protection against hostile writers.

A4.0 accepted and merged at f2b6fcf. A4.1 publishing/MCP passed; native formatting failed on an extra blank line in artifact.go, corrected in A4.2 candidate. A4.2 stages the entire exact recorded input inventory (regular files, empty directories and absent optionals) into a unique private directory outside the source checkout, with the proposal applied only to copied bytes. Manifest binds proposal, baseline receipt, plan digest and candidate file identities; verifier rejects extra/missing/tampered paths and aliases. Limits: 4096 input/layout entries, 16 MiB/file, 64 MiB total. Files are non-executable byte copies; original modes, undeclared files and plan bytes are not copied. No verification commands run. No claim of a complete runnable checkout, crash-durable publication, authenticated approval or pointer update. Interrupted stages are scratch only; cleanup/recovery remains a separate gate. Native and sealed synthetic integration tests pending.

Stage path hardening: absent-only ancestors are not created; alias checks still include all ancestor spellings, and portable names reject trailing dots and reserved devices. The service staging binding rejects Windows until a reviewed private-directory ACL policy exists; the byte-manifest contract is portable, but POSIX mode checks do not establish Windows privacy. No new transport. Candidate stage readback is not a proof of execution isolation or crash durability.
