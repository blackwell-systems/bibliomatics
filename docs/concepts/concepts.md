# Concept prerequisite graphs

Technical publications teach concepts in a deliberate order. Bibliomatics makes the explicitly declared prerequisite relation inspectable and validates it against the manuscript.

## Registry and declarations

```json
{
  "value": {"defined_at": "value", "requires": [], "term": "Value"},
  "function": {"defined_at": "function", "requires": ["value"], "term": "Function"}
}
```

```asciidoc
[#value]
[booktool-defines=value]
== Values

A value represents data.

[#function]
[booktool-defines=function]
== Functions

[booktool-requires=value]
A function operates on values.
```

A marker may name several concepts separated by commas, but the value must be quoted: `[booktool-requires="value,function"]`. Asciidoctor ends an unquoted attribute value at the first comma, so `[booktool-requires=value,function]` records only `value`. The parser records IDs lost this way, and `concepts` and `check` report each one as a finding (in draft as well as release mode); the lost IDs are not treated as declared.

```asciidoc
[booktool-requires="value,function"]
A closure captures values for later calls.
```

Edges point from a prerequisite to a dependent concept. A definition marker must be attached to the registered anchor. Each concept may be defined once; prerequisites must be defined in earlier blocks, not merely listed earlier on the same block. Explicit use markers require an earlier definition. Release mode requires every registered concept to have an explicit definition.

## Analyze and export

```bash
bibliomatics concepts --document build/document.json \
  --registry metadata/concepts.json --report build/concepts.json \
  --dot build/concepts.dot --release
```

The JSON contains vertices, edges, definition/use events with block positions and available source locations, prerequisite-first topological order, layers of concepts with no unmet prerequisites, and findings. Cycles produce no complete topological order. Duplicate prerequisites, unknown concepts, missing anchors and incorrect manuscript order produce findings and a nonzero exit status.

Use Graphviz separately to visualize the DOT file:

```bash
dot -Tsvg build/concepts.dot -o build/concepts.svg
```

The checker and graph command share the same analyzer. The checker concatenates configured primary document entries in declared order; the standalone command analyzes one snapshot. For global prerequisite order use a canonical entry containing the intended manuscript. Referenced-only documents do not contribute to primary concept order.

The graph describes author declarations; it does not infer semantic dependencies, detect every undeclared use, or establish conceptual correctness. Use editorial review for those responsibilities.

Try the [runnable concept dependency tutorial](../../examples/concept-dependencies/README.md) to compare a correct manuscript and the same declared graph with reversed teaching order.
