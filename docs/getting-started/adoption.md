# Adopt Bibliomatics in an existing publication

Bibliomatics works alongside your text editor, Git repository and renderer. You do not have to move the book into a new proprietary format or replace your publishing pipeline. AsciiDoc is the currently supported manuscript parser; the semantic model and inventory format are designed to be independent of that choice.

## 1. Start with a trusted copy

Run the [quickstart](quickstart.md), pin the reviewed toolkit commit and parser/toolchain versions, then work in a disposable copy of your book. Keep generated reports outside canonical manuscript sources. Never commit a private book's content or reports to the public toolkit.

## 2. Make the minimum configuration

Copy the structure of the [sample configuration](../../examples/quickstart/bookcheck.json) and adapt it to your entry paths, examples, concepts, claims and findings. See the [configuration reference](../configuration.md) for required registries and policy profiles. Empty registries are appropriate only when there are genuinely no entries to record; do not use them to conceal unfinished review.

For example, with the binary on your PATH and the configured local parser image available:

```bash
bibliomatics check --root . --report build/diagnostics.json
bibliomatics dependencies --root . --entry book.adoc --manifest
```

The entry name is an example; use your configured manuscript path. These commands use the parser, but the first does not execute registered examples unless requested.

## 3. Introduce enforcement gradually

For an existing book, choose the documented compatibility-v1 policy when appropriate. Review its findings and baseline workflow rather than disabling integrity rules. Record existing editorial debt with a reviewed, count-aware baseline, and fix or explicitly review findings as you go. See [policies](../policies.md).

When the example commands are reviewed and their runtimes are installed, run `check --run-examples`. Link printed listings to tagged executable sources. Review expected exit codes and golden output before enabling release checks. See [adapters](../adapters.md).

## 4. Connect semantic and editorial data

Declare concept prerequisites, reconcile any API inventory with the actual manuscript, and add evidence for claims and review findings. Use [concepts](../concepts.md), [inventory](../inventory.md) and [quality](../quality.md) for the respective contracts. Start with the public examples; not every book is an API reference.

## 5. Seal a verification run

Try the [inspection quickstart](inspection-quickstart.md) before adapting its plan. A trusted plan lists the exact command, inputs, edition and required outputs. Use a fresh run directory. Include the actual toolchain identity; remeasure external tools before claiming freshness. An evidence receipt is not a signature or a guarantee of completeness.

## 6. Integrate rendering and CI

Keep your existing renderer. Use [rendering](../rendering.md), [PDF preflight](../pdf-verification.md) and [print indexing](../print-index.md) to select relevant checks. The [real publishing fixture](../../examples/acceptance/README.md) demonstrates one pinned renderer, not a requirement to use it.

Run the same reviewed plan in CI. Preserve its receipt and generated artifacts together. Gate on command exit status and the report semantics, not simply on whether a JSON or PDF file exists. Treat baseline updates, exclusions, editorial approvals and release decisions as separate human-controlled changes.

## What not to expect

Bibliomatics does not author your prose, prove all technical claims, render every format, guarantee accessibility, or sandbox arbitrary example commands. The CLI, [read-only MCP preview](../../mcp/README.md), and [Studio preview](../studio.md) inspect sealed evidence through shared services. Neither preview grants editing, execution or publication authority. For explicitly authorized Linux parser jobs, see [operator jobs](../operator-jobs.md).
