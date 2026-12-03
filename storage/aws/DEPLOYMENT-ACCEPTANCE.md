# AWS deployment and acceptance boundary

This is a review checklist for a dedicated disposable scope, not infrastructure-as-code, a production authorization, or a credential request. The code cannot create or delete cloud resources. Review the exact effective policies in the target account before running a live acceptance test.

## Fixed deployment

- A reviewed single-region general-purpose S3 bucket, private, with Block Public Access and bucket-owner-enforced ownership. Review encryption, data classification, logging, and retention separately. Use SSE-S3 for the minimal fixture; any KMS configuration needs its own narrowly scoped permissions and acceptance.
- A regional DynamoDB table whose partition key is the string `scope`, with one independently provisioned fixture row containing `scope`, `owner`, numeric `budget_bytes`, `budget_objects`, `charged_bytes`, and `charged_objects`. No generation fields at initialization. No TTL, replication or administrative process changing the active row while the owner is in custody.
- One unique scope starting with `bibliomatics-fixture-` for the live harness; independently review the exact account, bucket, table ARN, scope and owner token. The test requires a 16 MiB / four-object cumulative budget and zero initial charges.
- Short-lived restricted credentials supplied by the trusted operator outside the repository. Never publish credentials, private manuscript, idempotency keys or result payloads in CI evidence.
- A single trusted local owner; the database token and budget are not distributed leases. No runtime takeover, cross-host restore, or external writes.

## Minimum permission review

| Service | Runtime scope | Required review |
| --- | --- | --- |
| DynamoDB | GetItem and UpdateItem on the exact table and partition key | Apply `dynamodb:LeadingKeys` to constrain the scope; deny broader writes, scans, deletes, table administration, and privilege expansion. IAM does not make the application conditional expression mandatory; the launcher and credentials remain trusted. |
| S3 objects | GetObject and PutObject on exactly the scope's generations and results prefixes | Enforce create-only conditional writes in the bucket policy, not merely in the client. Explicitly deny deletion and review all other grants. No other writer or lifecycle process may overwrite or remove current data while the owner operates. |
| S3 bucket | ListBucket on the exact results prefix for the S3-result profile | Restrict `s3:prefix` to the reviewed scope's results path. Listing is not a general bucket-discovery permission. |
| Control plane | No runtime authority | Provision, policy review, cleanup, billing and inventory performed separately by an authorized administrator. |

References: [S3 conditional write enforcement](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes-enforce.html), [DynamoDB fine-grained access](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/specifying-conditions.html), [S3 prefix policies](https://docs.aws.amazon.com/AmazonS3/latest/userguide/walkthrough1.html), [S3 consistency](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html), [S3 versioning](https://docs.aws.amazon.com/AmazonS3/latest/userguide/versioning-workflows.html). These describe provider capabilities, not verified permissions on a deployed account.

## Acceptance evidence

1. Record reviewed resource identities and policies, redacted session identity, exact fixture scope and pre-test empty state. Independently verify the role cannot address other scopes/prefixes, delete objects, mutate schema, or perform an unconditional overwrite. Use disposable fixtures only.
2. Run the documented opt-in bounded protocol test. Capture the exit status and redacted assertions for native generation size, exact successor, conditional refusal, immutable readback, exhaustion and retained charges. Ordinary CI is not evidence of AWS behavior.
3. For manager acceptance, execute only the reviewed local Docker parser; verify fresh admission, exact replay and receipt, result scope, local-owner refusal and recovery after controlled service denial. A native manager fixture and IAM denial exercise are still needed; do not infer them from SDK doubles.
4. Independently reconcile charged counters with current object inventory and, where applicable, version inventory, delete markers, retained generations and billing. Preserve orphans; no automatic refunds or cleanup. Logical cumulative attempted-write charges are not physical storage or cost guarantees.
5. Verify the operator can inspect and close the scope without exposing credentials or private evidence. Review dependency licenses/notices, vulnerabilities, distribution and operator documentation. No production release follows automatically.

If any step is uncertain, preserve the scope and local store. Do not recreate the row, reset counters, remove locks or rerun an uncertain execution. No automatic garbage collection or scope reuse.
