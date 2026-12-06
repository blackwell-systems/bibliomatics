# Verification evidence

A report is evidence about particular inputs and a particular execution, not a timeless certificate. The evidence command wraps a trusted, explicitly declared verification workflow in a fresh run directory and records content identity for later checks.

## Plan

Keep a reviewed plan in the book workspace. Example:

```json
{
  "schema_version": 1,
  "edition": "light",
  "command": ["bash", "verify.sh", "{output}"],
  "inputs": ["book.adoc", "chapters", "metadata", "verify.sh", "toolchain.txt"],
  "optional_inputs": ["appendix.adoc"],
  "required_artifacts": ["diagnostics.json", "book.pdf", "pdf-light.json"]
}
```

Every path is canonical, root-relative and nonempty. Required inputs can be regular files or directories; directory membership (including empty directories) and file content are captured recursively. Optional inputs must be regular files when present; absence is recorded distinctly. Do not overlap declarations. Symbolic links and special files are rejected. Required artifacts are nonempty regular files under the run's artifacts directory. The plan's own raw bytes are hashed separately. The edition label and exact argument vector are bound to the receipt.

The command is defined by the trusted plan, not supplied as arbitrary CLI arguments. Exactly one occurrence of the literal output placeholder is required. It is replaced with the absolute path of a new artifacts directory; the command must create that directory. It runs from the workspace root without an implicit shell. Do not include secrets in arguments, files or reports.

Include every dependency relevant to the workflow: manuscript, registry, example source and golden, configuration and policy, styles, fonts or font identity, renderer script, binary and toolchain identity. Use the parser dependency manifest to inform this plan. There is no inference of undeclared dependencies, external toolchain bytes, environment variables or network inputs. In the public acceptance fixture a measured toolchain file is generated before the run and measured again before success; this file includes effective versions and selected executable/font digests. Re-measure it before verifying freshness on a different or changed environment.

### Binary identity across checkouts

For evidence-bound use, build from a clean Git checkout of the exact revision with the same Go toolchain, target, build flags and effective build environment. `-trimpath` removes checkout paths; `CGO_ENABLED=0` selects the native static core build; `-buildvcs=true` retains revision/time/dirty metadata (do not strip provenance to make hashes match). A different dirty state, revision, toolchain, target, build setting or measured dependency may legitimately change the binary or receipt. Rebuilding this way does not establish cross-platform reproducibility or guarantee that a receipt with other changed inputs remains current.

Copy the complete sealed run and reproduce the declared input tree (including the measured toolchain file) at the same relative paths. Re-measure identity locally; use `evidence verify` before inspection. A receipt made with a path-dependent legacy build may need one fresh run after adopting these flags. Never replace a recorded digest, ignore a changed binary, or reseal implicitly on inspection.

## Execute and recheck

```bash
bibliomatics evidence run --root . --plan verification.json --run-dir build/run-001
bibliomatics evidence verify --root . --plan verification.json --run-dir build/run-001
```

The runner rejects existing run directories, checks inputs before and after the command, requires a successful exit and all required artifacts, records all artifact files and directory membership, then atomically installs receipt.json in the run directory. An unsuccessful execution records a failed receipt when possible. An interrupted execution without a receipt cannot be mistaken for a successful one. The 30-minute CLI timeout cancels the direct process; it is not a process-tree sandbox.

Verification does not execute the command. It compares the current plan and declared input and artifact snapshots to the receipt.

| Status | Meaning |
| --- | --- |
| current | A successful receipt matches the declared plan, inputs and artifacts |
| stale | Plan, edition, command, input or artifact identity no longer matches |
| failed | The recorded run failed, was canceled, changed inputs or omitted required artifacts |
| incomplete | No completed receipt is present |

Only current returns exit 0; other statuses return 1. Invalid or inaccessible plans/receipts fail with a diagnostic. A result describes content equality at inspection time, not approval or universal correctness. A current receipt can correctly contain incomplete editorial coverage, a negative test result, or missing human approval if that is the planned workflow. The quality dashboard still describes the individual report semantics.

## Evidence-bound quality dashboard

```bash
bibliomatics quality --evidence-root . --evidence-plan verification.json \
  --evidence-run build/run-001 --json build/current-quality.json --html build/current-quality.html
```

Bound mode replaces `--build-dir` with the run's sealed artifacts directory. It verifies the receipt before and after reading the reports and records its digest. A stale, failed or incomplete receipt produces only an evidence-status dashboard and exit 1; it does not reuse individual stage results. Current evidence adds a separate stage and still never grants release approval. Write the dashboard outside the sealed run and declared inputs, within the workspace. Unbound quality remains an artifact-only summary without freshness claims.

Receipts are not signed or authenticated. They are designed for trusted operators and CI, not hostile writers, hostile plans or concurrent malicious modifications. Do not use a current receipt as proof of independently executed commands, authenticated reviewers, undeclared dependencies, or publication approval. Preserve receipts and artifacts as a bundle; do not write additional files into the sealed artifact directory after completion. The root module adds no third-party dependencies.

See the [public acceptance fixture](../../examples/acceptance/README.md) for a complete real-render example.
