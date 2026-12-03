#!/usr/bin/env bash
set -euo pipefail
bin=./build/bibliomatics
root=examples/api-reference
out=build/api-reference
mkdir -p "$out"
"$bin" parse --root "$root" --entry book.adoc --image booktool-parser:local --output "$out/document.json"
"$bin" inventory --input "$root/inventory.json" > "$out/fingerprints.json"
"$bin" coverage --inventory "$root/inventory.json" --plan "$root/plan.json" --document "$out/document.json" --report "$out/coverage.json"
jq -e '.total == 3 and .states.planned == 1 and .states.drafted == 1 and .unplanned == 1 and .complete == false and .errors == []' "$out/coverage.json"
status=0
"$bin" coverage --inventory "$root/inventory.json" --plan "$root/plan.json" --document "$out/document.json" --report "$out/release.json" --release || status=$?
test "$status" = 1
jq -e '.complete == false' "$out/release.json"
# A draft cannot claim a nonexistent anchor.
jq '.rows[1].section = "missing"' "$root/plan.json" > "$out/invalid-plan.json"
status=0
"$bin" coverage --inventory "$root/inventory.json" --plan "$out/invalid-plan.json" --document "$out/document.json" --report "$out/invalid.json" || status=$?
test "$status" = 1
jq -e '.states.invalid == 1 and any(.errors[]; contains("unknown section anchor missing"))' "$out/invalid.json"
