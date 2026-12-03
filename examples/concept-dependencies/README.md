# Concept dependencies: teach prerequisites first

This synthetic miniature publication declares that a function requires a value. It contains a valid manuscript and the same concepts in a deliberately incorrect order.

## Run it

Prepare the CLI and local parser image using [the quickstart](../../docs/quickstart.md). Install jq. From the repository root:

```bash
bash examples/concept-dependencies/verify.sh
```

The script parses the actual AsciiDoc manuscripts, runs the concept analyzer and verifies that the valid manuscript has one prerequisite edge and no findings. The invalid manuscript must fail with exit status 1. The script succeeds only if both outcomes match.

## Inspect the outputs

Open `build/concept-dependencies/concepts.json`:

```json
{
  "edges": [{"prerequisite": "value", "dependent": "function"}],
  "topological_order": ["value", "function"],
  "layers": [["value"], ["function"]],
  "findings": []
}
```

This is an excerpt, not the complete report.

```mermaid
flowchart LR
  V[Value] --> F[Function]
```

The arrow means Value is a declared prerequisite of Function. The graph itself is identical for the reversed manuscript; the definition and use positions in the parser snapshot violate its required order. Inspect `reversed-concepts.json` for the blocking findings.

Optionally install Graphviz and render the exported DOT file:

```bash
dot -Tsvg build/concept-dependencies/concepts.dot -o build/concept-dependencies/concepts.svg
```

Bibliomatics checks explicit declarations, not inferred semantic truth. See [the concept contract](../../docs/concepts.md) for cycles, duplicate definitions and scope.
