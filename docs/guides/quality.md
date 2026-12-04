# Indexes and quality reports

The toolkit keeps generated reference material and verification summaries separate from canonical manuscript content.

## Curated indexes

`bibliomatics index` consumes the [document model](../document-model.md) and explicit editorial metadata.

| Output | Input |
| --- | --- |
| Glossary | Concepts with term, definition and defined_at |
| Subject index | Explicit subject terms with anchor arrays |
| Package index | Reconciled rows whose kind is package, module or namespace |
| API index | Other reconciled rows with valid anchors, excluding unplanned and excluded rows |

For example, a subject registry can contain:

```json
[
  {"term": "Streaming", "anchors": ["reader-interface", "copy-example"]}
]
```

The indexer rejects duplicate terms and unknown or unsafe anchors. It includes non-excluded coverage rows, including drafts, without claiming they are complete. Index text must not contain newlines or plus delimiters in generated AsciiDoc.

```bash
bibliomatics index --input build/document.json \
  --concepts metadata/concepts.json \
  --subjects metadata/subjects.json \
  --coverage build/coverage.json \
  --json build/indexes.json --adoc build/indexes.adoc
```

The coverage file is optional; supply the report produced by [bibliomatics coverage](../inventory.md), not the editorial plan. It must match the document snapshot. The generated fragment is a build artifact, not an automatically edited manuscript. These indexes link to section anchors; numeric page references use the separate [print-index extension](print-index.md).

## Quality reporting

`bibliomatics quality` reads the following named JSON reports from a build directory:

| Stage | Report |
| --- | --- |
| Manuscript and examples | diagnostics.json |
| Document structure | document-check.json |
| API coverage | coverage.json |
| Indexes | indexes.json |
| Light visual baseline | visual-light.json |
| Dark visual baseline | visual-dark.json |
| PDF preflight (light) | pdf-light.json |
| PDF preflight (dark) | pdf-dark.json |
| PDF edition consistency | edition-comparison.json |
| PDF byte reproducibility | reproducibility.json |

```bash
bibliomatics quality --build-dir build \
  --json build/quality.json --html build/quality.html
```

The HTML is standalone and can be opened locally or retained as a CI artifact.

| Stage status | Interpretation |
| --- | --- |
| pass | The supplied report indicates success under that stage's contract. |
| fail | The supplied report indicates findings or a failed comparison. |
| incomplete | The inventory reconciliation reports outstanding coverage. |
| reported-complete | A structurally consistent reconciliation report accounts for all supplied inventory entries as complete or excluded. |
| not-run | The expected report was not supplied. |

PDF preflight is a separate stage from pixel comparisons. A preflight report describes supplied expectations and a PDF digest; it does not prove freshness, link placement, remote reachability or visual correctness. See [PDF preflight](pdf-verification.md).

Comparison reports are validated against their own recorded evidence and required mode. Neither report proves independent builds or freshness. See [rendering](rendering.md).

The report never grants publication approval: `release_approved` remains false. It cannot establish input freshness or independently confirm that all examples executed. Run the source commands with the required flags, check exit codes, and collect reports from a fresh build directory.

Smoke comparisons of a PDF against itself are not approved-baseline comparisons and must not be saved under the approved baseline report names.

The [quickstart](../quickstart.md) generates a real example dashboard with both completed and not-run stages. Private-book reports may contain private manuscript diagnostics; do not publish them without permission.

## Check scope

The diagnostic report emitted by check records check_scope.examples_requested and check_scope.release_mode. The combined manuscript/example stage is incomplete when the report has no blocking findings but example execution was not requested. Blocking findings always fail the stage. Reports missing check scope or inconsistent blocking/stale-baseline accounting are rejected. A requested example run does not independently prove report freshness or that every API was exercised. Use explicit release-mode verification and the remaining publication gates.

Use the [evidence-bound dashboard](../evidence.md) to require current run evidence before interpreting the stage reports. The unbound dashboard does not establish freshness.
