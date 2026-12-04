#!/usr/bin/env bash
set -euo pipefail
bin=./build/bibliomatics
out=$(mktemp -d "$PWD/build/doc-self-check.XXXXXXXX")
"$bin" commands > "$out/commands.json"
python3 scripts/prepare-doc-self-check.py "$out/commands.json" docs/reference/cli.md "$out/current"

reconcile() {
  local root=$1
  "$bin" parse --root "$root" --entry book.adoc --image booktool-parser:local --output "$root/document.json"
  "$bin" document --input "$root/document.json"
  "$bin" inventory --input "$root/inventory.json" > "$root/fingerprints.json"
  "$bin" coverage --inventory "$root/inventory.json" --plan "$root/plan.json" --document "$root/document.json" --report "$root/coverage.json"
}
reconcile "$out/current"
jq -e '.total > 0 and .states.drafted == .total and .unplanned == 0 and .errors == [] and .complete == false' "$out/current/coverage.json"
status=0
"$bin" coverage --inventory "$out/current/inventory.json" --plan "$out/current/plan.json" --document "$out/current/document.json" --report "$out/current/release.json" --release || status=$?
test "$status" = 1
jq -e '.complete == false and .errors == []' "$out/current/release.json"

# Delete a real authored row in a disposable copy, not the generated plan.
python3 - "$out/missing.md" <<'PY'
import pathlib, sys
source = pathlib.Path("docs/reference/cli.md").read_text(encoding="utf-8")
prefix = "| " + chr(96) + "check" + chr(96) + " |"
lines = source.splitlines(keepends=True)
assert sum(line.startswith(prefix) for line in lines) == 1
pathlib.Path(sys.argv[1]).write_text("".join(line for line in lines if not line.startswith(prefix)), encoding="utf-8")
PY
python3 scripts/prepare-doc-self-check.py "$out/commands.json" "$out/missing.md" "$out/missing"
reconcile "$out/missing"
jq -e '.unplanned == 1 and any(.rows[]; .id == "check" and .status == "unplanned") and .complete == false' "$out/missing/coverage.json"
printf 'Self-verification reports: %s\n' "$out"
