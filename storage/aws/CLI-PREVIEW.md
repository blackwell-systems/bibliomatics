# Experimental AWS operator preview

Build from this optional module on Linux: `go build -mod=readonly -o bibliomatics-aws ./cmd/bibliomatics-aws`. This candidate is not a production release.

Use the existing jobs interface with `--state-provider aws`, Docker, explicit root/store/image/entry/input and `--allow parse`. The launcher accepts only jobs. No credentials in flags or output. The operator must independently provision a private general-purpose S3 bucket, one DynamoDB owner row with numeric limits/counters, and a short-lived narrowly scoped role. No automatic provisioning or cleanup.

Trusted environment: `BIBLIOMATICS_AWS_EXPERIMENTAL=local-owner-only`, `AWS_REGION`, `BIBLIOMATICS_AWS_ACCOUNT`, `BIBLIOMATICS_AWS_BUCKET`, `BIBLIOMATICS_AWS_TABLE_ARN`, `BIBLIOMATICS_AWS_SCOPE`, `BIBLIOMATICS_AWS_OWNER`, `BIBLIOMATICS_AWS_BUDGET_BYTES`, `BIBLIOMATICS_AWS_BUDGET_OBJECTS`, `BIBLIOMATICS_AWS_RESULTS=local|s3`, and short-lived `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`. Never store credentials in the repository. No custom endpoints; no automatic credential discovery. Changing deployment, budget or result profile is not migration.

Use a private local ext4/XFS/Btrfs store; the stable local lock and binding remain authoritative for execution. No cross-host takeover, remote execution, automatic retries of uncertain mutations or production distribution. Local artifacts are not backed up by AWS in the local profile. The S3 profile retains immutable remote results, not local scratch. Logical attempted-write charges are not billing or physical storage limits.

Ordinary CI tests compilation and explicit-selection refusal; native AWS acceptance requires independently authorized resources.

Remote migration/resume candidate: optional PostgreSQL and AWS executables expose explicit filesystem-to-provider cutover and resume-filesystem-to-provider, requiring original registration, exact paths and distinct confirmation tokens. Resume never seeds or resets state; only fully retired source plus exact pending-only destination, with no active owner name. The two-hardlink intermediate state is deliberately refused for manual review. AWS migration is local-result only. Native PostgreSQL and real Docker/SDK-double recovery fixtures inject failure after retirement; candidate CI pending. No cloud resources or live AWS acceptance.
