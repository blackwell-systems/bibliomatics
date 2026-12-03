# Persistence profiles and migration scope

This page defines the intended experimental P0–P5 delivery scope. It is a status and compatibility reference, not a production-support declaration. The current accepted checkpoint is [main c233a9b](https://github.com/blackwell-systems/bibliomatics/commit/c233a9b803e381aa782e53c0faae3cca79749de3); subsequent candidates need combined acceptance before promotion.

## Provider selection

| State provider | Results | Execution owner | Build | Evidence |
| --- | --- | --- | --- | --- |
| Filesystem (default) | Local | Local Docker / reviewed rootless Podman | Core | Accepted |
| SQLite | Local | Local Docker, dedicated ext4 | Optional Linux CGO | Native engine and CLI accepted |
| PostgreSQL | Local | Local Docker, fixed TLS deployment and local inode | Optional Linux | Native engine and CLI accepted |
| AWS DynamoDB + S3 generations | Local | Local Docker, fixed deployment and local inode | Optional Linux | SDK-double manager accepted; optional CLI passed candidate CI |
| AWS DynamoDB + S3 generations | S3 results | Local Docker, separate fixed profile | Optional Linux | SDK-double manager and orphan recovery accepted; optional CLI passed candidate CI |

All providers share core ledger semantics. No provider grants cross-host runtime takeover. Scratch stays local. SQLite's internal Podman fixture is not a public SQLite launcher profile. No arbitrary driver or agent-selected endpoint.

## Migration scope

| Source | Destination | Cutover | Restricted post-retirement resume |
| --- | --- | --- | --- |
| Default filesystem | Dedicated ext4 SQLite | Internal accepted; CLI candidate passed native test | Native candidate passed |
| Default filesystem | Fresh TLS-restricted PostgreSQL scope | Native internal candidate passed; separate CLI acceptance added | Native candidate passed |
| Default filesystem | Fresh AWS scope, local results | SDK-double Docker candidate passed | SDK-double Docker candidate passed |
| Any provider | AWS S3-result profile | Unsupported | Unsupported |
| Any optional provider | Any other provider or filesystem | Unsupported | Unsupported |

The supported design is onboarding from the default filesystem provider into a fresh provider, not a universal migration matrix. Reverse migrations, in-place profile changes, remote result relocation and multi-hop conversion require an explicit separate design/acceptance decision. Never emulate them by copying state, removing bindings or recreating a scope.

## Operator safety

- Stop all source managers and require exclusive original owner custody; interrupted or quarantined histories refuse migration.
- Preserve the exact source, stage, destination, remote scope and credentials policy. Source retirement precedes destination activation.
- Cutover requires the original registration and `--confirm retire-filesystem-source`.
- Activation resume requires `--confirm activate-retired-PROVIDER-destination` (sqlite, postgres or aws). It only handles a fully retired source and an exactly verified inert destination. An active owner name, pending/active two-link state, partial source retirement, conflicting intent or altered evidence must remain refused.
- Never restore a retired source, reseed, retry an uncertain cutover, remove an owner lock, or treat an orphan as successful execution.

## Remaining acceptance gates

The [combined operator/migration candidate](https://github.com/blackwell-systems/bibliomatics/commit/989eca56f1a7a2dd7234b34e8a1642b08be85a8c) and [remote CLI/recovery candidate](https://github.com/blackwell-systems/bibliomatics/commit/c68c3797f144b83078d255016fd5141a88708f95) remain gated. AWS and PostgreSQL remote cutover/resume tests passed on d4b7133; strict core/SQLite formatting failed and a correction is in c68c379. A new native PostgreSQL CLI cutover test must run.

Actual AWS services, policy/IAM evidence, deployment-specific version and physical accounting, PostgreSQL server restart, dependency/security/notices and supported binary distribution are separate external or release acceptance gates. See [AWS deployment acceptance](../storage/aws/DEPLOYMENT-ACCEPTANCE.md). Do not mark production complete based on mocks, or equate cumulative attempted-write limits with physical storage or cost caps.
