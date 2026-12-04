# Bibliomatics verifies its own documentation

D11 starts with the maintained [CLI overview](../cli.md). This is an actual self-verification exercise, not a new Markdown support claim.

The CLI emits its real command catalog. A small projection script independently reads the authored three-column overview, creates an AsciiDoc chapter with one section per documented command, and records each section as drafted. Bibliomatics then parses the chapter, validates anchors, fingerprints declarations and reconciles coverage. An omitted command must appear as unplanned.

Prepare the CLI and parser image with the [quickstart](../quickstart.md), plus Python 3 and jq. From the repository root:

```bash
bash scripts/verify-doc-self-check.sh
```

The script verifies that every top-level registered command has a draft section, that release mode refuses the draft, and that removing the authored check row in a disposable copy produces an unplanned item. It retains reports under build/doc-self-check.* and never changes the source document.

Coverage here means presence and structural reconciliation, not the accuracy of every prose sentence, flag constraint or example. No reviewer or evidence is fabricated. Nested command paths and flag-specific documentation, full Markdown semantics, rendering, and receipt-bound self-publication remain separate work.

See [documentation roadmap](../documentation-roadmap.md), [inventory](../inventory.md), and [native command catalog](../command-catalog.md).
