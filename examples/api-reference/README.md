# API coverage: account for a declared scope

This small language-neutral inventory declares three synthetic API items. The manuscript has one drafted section; the module is planned and the deprecated function has no disposition.

Prepare the CLI and parser image using the [quickstart](../../docs/quickstart.md), install jq, then run from the repository root:

```bash
bash examples/api-reference/verify.sh
```

The script produces declaration fingerprints and a reconciliation report under build/api-reference. A valid draft plan may be incomplete. Inspect coverage.json: one planned, one drafted, one unplanned item. No review or release approval is asserted. Release mode must fail, and a separate plan pointing at a missing anchor must fail even without release mode.

The review process must explicitly examine the declarations and corresponding manuscript sections before recording reviewer, evidence and exact fingerprint. Do not copy fingerprints automatically to manufacture complete coverage.

See [inventory and coverage](../../docs/inventory.md) for reviewed and excluded dispositions, fingerprint semantics and the installed Go inventory provider.
