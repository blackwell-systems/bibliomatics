# Persistence profiles and migration scope

This page defines the completed bounded experimental P0–P5 implementation. It is not a production-support declaration. Default filesystem state/artifacts, optional SQLite and PostgreSQL local-result profiles, AWS DynamoDB/S3 generations with explicit local or S3 result profiles, and one-way offline onboarding from filesystem into fresh SQLite, PostgreSQL or AWS local-result destinations. Restricted activation resume is available only for a durably retired source and exactly verified inert destination. The default module remains standard-library-only. Scratch and execution ownership remain local. No universal migration matrix, reverse migration, automatic takeover or distributed runtime fencing.

## Provider selection

| State provider | Results | Execution owner | Build | Evidence |
| --- | --- | --- | --- | --- |
| Filesystem (default) | Local | Local Docker / reviewed rootless Podman | Core | Accepted |
| SQLite | Local | Local Docker, dedicated ext4 | Optional Linux CGO | Native engine and CLI accepted |
| PostgreSQL | Local | Local Docker, fixed TLS deployment and local inode | Optional Linux | Native engine and CLI accepted |
| AWS DynamoDB + S3 generations | Local | Local Docker, fixed deployment and local inode | Optional Linux | SDK-double manager accepted; optional CLI passed CI |
| AWS DynamoDB + S3 generations | S3 results | Local Docker, separate fixed profile | Optional Linux | SDK-double manager and orphan recovery accepted; optional CLI passed CI |

All providers share core ledger semantics. No provider grants cross-host runtime takeover. Scratch stays local. SQLite's internal Podman fixture is not a public SQLite launcher profile. No arbitrary driver or agent-selected endpoint.

## Migration scope

| Source | Destination | Cutover | Restricted post-retirement resume |
| --- | --- | --- | --- |
| Default filesystem | Dedicated ext4 SQLite | Native internal and CLI accepted | Native passed |
| Default filesystem | Fresh TLS-restricted PostgreSQL scope | Native internal and CLI accepted | Native passed |
| Default filesystem | Fresh AWS scope, local results | SDK-double Docker passed | SDK-double Docker passed |
| Any provider | AWS S3-result profile | Unsupported | Unsupported |
| Any optional provider | Any other provider or filesystem | Unsupported | Unsupported |

The supported design is onboarding from the default filesystem provider into a fresh provider, not a universal migration matrix. Reverse migrations, in-place profile changes, remote result relocation and multi-hop conversion require an explicit separate design/acceptance decision. Never emulate them by copying state, removing bindings or recreating a scope.

## Operator safety

- Stop all source managers and require exclusive original owner custody; interrupted or quarantined histories refuse migration.
- Preserve the exact source, stage, destination, remote scope and credentials policy. Source retirement precedes destination activation.
- Cutover requires the original registration and `--confirm retire-filesystem-source`.
- Activation resume requires `--confirm activate-retired-PROVIDER-destination` (sqlite, postgres or aws). It only handles a fully retired source and an exactly verified inert destination. An active owner name, pending/active two-link state, partial source retirement, conflicting intent or altered evidence must remain refused.
- Never restore a retired source, reseed, retry an uncertain cutover, remove an owner lock, or treat an orphan as successful execution.

## Implementation acceptance

The bounded P0–P5 engineering scope is complete at **experimental local-owner scope**. Implementation source [c68c379](https://github.com/blackwell-systems/bibliomatics/commit/c68c3797f144b83078d255016fd5141a88708f95) passed [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323830), [native SQLite](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323754), [native PostgreSQL](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323773), [MCP](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180323716) and [core packaging](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180324128). [Controlled operations](https://github.com/blackwell-systems/bibliomatics/actions/runs/47179297265) passed on the same core migration implementation before the AWS pointer and CLI formatting fixes; [rootless Podman](https://github.com/blackwell-systems/bibliomatics/actions/runs/47178369152) passed on the integrated predecessor. The later [837f778](https://github.com/blackwell-systems/bibliomatics/commit/837f7780b7bb644c1ab59175103bf582131d1703) changes documentation and the PostgreSQL acceptance workflow only, not Go implementation source. Its [separately compiled PostgreSQL migration CLI](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180565020) and [AWS](https://github.com/blackwell-systems/bibliomatics/actions/runs/47180565338) passed. These are linked acceptance results across exact source checkpoints, not a claim that every job ran on one commit. The redundant older MCP run and repeat packaging on 837f778 were still pending at closure preparation. No release or production deployment is approved.

## Remaining release gates

Outstanding production acceptance is tracked in [#2](https://github.com/blackwell-systems/bibliomatics/issues/2): actual PostgreSQL server restart, authorized live AWS and IAM evidence, version/physical accounting, dependency/security/notices, supported distribution and explicit release approval. Whole-host resource envelope remains [#1](https://github.com/blackwell-systems/bibliomatics/issues/1). These are release gates, not additional P0–P5 features. No resources or credentials are requested or provisioned.

See [AWS deployment acceptance](../../storage/aws/DEPLOYMENT-ACCEPTANCE.md). Do not mark production complete based on mocks, or equate cumulative attempted-write limits with physical storage or cost caps.
