#!/usr/bin/env bash
set -euo pipefail

# Run from the repository root after building the CLI and quickstart image.
bin=./build/bibliomatics
root=examples/concept-dependencies
out=build/concept-dependencies
mkdir -p "$out"
"$bin" parse --root "$root" --entry book.adoc --image booktool-parser:local --output "$out/document.json"
"$bin" concepts --document "$out/document.json" --registry "$root/concepts.json" \
  --report "$out/concepts.json" --dot "$out/concepts.dot" --release
jq -e '.topological_order == ["value","function"] and .layers == [["value"],["function"]] and .findings == [] and .edges == [{"prerequisite":"value","dependent":"function"}]' "$out/concepts.json"

# Same registry; only manuscript order changes.
"$bin" parse --root "$root" --entry reversed.adoc --image booktool-parser:local --output "$out/reversed.json"
status=0
"$bin" concepts --document "$out/reversed.json" --registry "$root/concepts.json" \
  --report "$out/reversed-concepts.json" --release || status=$?
test "$status" = 1
jq -e 'any(.findings[]; .message == "prerequisite not defined earlier: value") and any(.findings[]; .message == "declared prerequisite must appear in an earlier block: value")' "$out/reversed-concepts.json"
