#!/usr/bin/env bash
# Deterministic authored reference task; no model invocation or agent authority.
# Run only on the public fixture with the existing trusted CI toolchain.
set -euo pipefail
export LC_ALL=C TZ=UTC
repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$repo"
tool="$repo/build/bibliomatics"
fixture="$repo/examples/acceptance"
out="$repo/build/agent-rehearsal"
test ! -e "$out"
mkdir "$out"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
mkdir "$scratch/book"
book="$scratch/book"
for file in book.adoc bookcheck.json concepts.json claims.json findings.json reviews.json examples.json subjects.json coverage-intent.json chapters example; do
  cp -R "$fixture/$file" "$book/"
done
inspect() {
  "$tool" inspect --root "$repo" --plan examples/acceptance/evidence-plan.json --run-dir build/acceptance --edition light-dark-repeat "$@"
}
inspect --operation evidence > "$out/before-evidence.json"
snapshot=$(jq -er 'select(.status=="current") | .receipt_sha256' "$out/before-evidence.json")
inspect --operation knowledge-overview > "$out/graph.json"
graph=$(jq -er --arg snapshot "$snapshot" 'select(.status=="current" and .evidence.receipt_sha256==$snapshot) | .data.graph_digest' "$out/graph.json")
inspect --operation knowledge-atlas --snapshot "$snapshot" --graph-digest "$graph" > "$out/atlas.json"
jq -e --arg graph "$graph" '.status=="current" and .data.graph_digest==$graph and .data.total_nodes==2' "$out/atlas.json"
inspect --operation knowledge-coverage --snapshot "$snapshot" --graph-digest "$graph" --limit 16 > "$out/coverage-overlay.json"
jq -e --arg graph "$graph" '.status=="current" and .data.base_digest==$graph and any(.data.rows[]; .id.key=="errors.Unwrap" and .state=="unplanned")' "$out/coverage-overlay.json"
inspect --operation coverage-search --filter errors.Unwrap > "$out/gap.json"
jq -e --arg snapshot "$snapshot" '.evidence.receipt_sha256==$snapshot and .status=="current" and any(.rows[]; .id=="errors.Unwrap" and .status=="unplanned")' "$out/gap.json"
inspect --operation concept-edges --filter wrapping > "$out/prerequisites.json"
jq -e --arg snapshot "$snapshot" '.evidence.receipt_sha256==$snapshot and any(.rows[]; .prerequisite=="error-value" and .dependent=="wrapping")' "$out/prerequisites.json"
inspect --operation section-reference --snapshot "$snapshot" --filter wrapping > "$out/section.json"
jq -e --arg snapshot "$snapshot" '.status=="current" and .evidence.receipt_sha256==$snapshot' "$out/section.json"
# Fixed, scripted reference solution; no arbitrary input is executed.
cat >> "$book/chapters/wrapping.adoc" <<'ADOC'

The function `errors.Unwrap` returns the result of calling an error's
`Unwrap() error` method, if present; otherwise it returns nil.
It does not unwrap errors with an `Unwrap() []error` method.
The second printed result compares the single wrapped error with its target.
ADOC
sed -i '/fmt.Println(errors.Is(wrapped, target))/a\	fmt.Println(errors.Unwrap(wrapped) == target)' "$book/example/main.go"
printf 'true\ntrue\n' > "$book/example/stdout.txt"
jq '. + [{"id":"errors.Unwrap","status":"drafted","section":"wrapping"}]' "$book/coverage-intent.json" > "$scratch/intent.json"
mv "$scratch/intent.json" "$book/coverage-intent.json"
# Review artifact: exactly four declared files, no approval or policy changes.
for file in chapters/wrapping.adoc example/main.go example/stdout.txt coverage-intent.json; do
  status=0
  diff -u --label "a/$file" --label "b/$file" "$fixture/$file" "$book/$file" >> "$out/proposed.diff" || status=$?
  test "$status" = 1
done
for file in book.adoc bookcheck.json concepts.json claims.json findings.json reviews.json examples.json subjects.json; do
  cmp "$fixture/$file" "$book/$file"
done
# Existing trusted-local example checks, not an A2 arbitrary execution grant.
"$tool" check --root "$book" --parser-image booktool-parser:local --run-examples --release --report "$out/draft-diagnostics.json" > "$out/draft-check.log" 2>&1
"$tool" parse --root "$book" --entry book.adoc --image booktool-parser:local --output "$out/document.json"
"$tool" concepts --document "$out/document.json" --registry "$book/concepts.json" --report "$out/concepts.json" --release
"$tool" inventory --go-package errors --output "$out/inventory.json"
jq --slurpfile intent "$book/coverage-intent.json" '{schema_version:1,scope,rows:$intent[0]}' "$out/inventory.json" > "$out/coverage-plan.json"
"$tool" coverage --inventory "$out/inventory.json" --plan "$out/coverage-plan.json" --document "$out/document.json" --report "$out/coverage.json"
jq -e '.errors==[] and .states.drafted==4 and .complete==false and any(.rows[]; .id=="errors.Unwrap" and .status=="drafted" and .section=="wrapping")' "$out/coverage.json"
status=0
"$tool" coverage --inventory "$out/inventory.json" --plan "$out/coverage-plan.json" --document "$out/document.json" --report "$out/release-negative.json" --release || status=$?
test "$status" = 1
# Intentional semantic regression: %v loses the wrap chain. Keep expected
# output fixed, so the already registered example must reject this variant.
sed -i 's/lookup: %w/lookup: %v/' "$book/example/main.go"
status=0
"$tool" check --root "$book" --parser-image booktool-parser:local --run-examples --release --report "$out/broken-diagnostics.json" > "$out/broken-check.log" 2>&1 || status=$?
test "$status" = 1
test -s "$out/broken-diagnostics.json"
# Independently check the causal defect in the fixed disposable example.
(cd "$book" && GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go run example/main.go) > "$out/broken-stdout.txt"
printf 'false\nfalse\n' > "$scratch/expected-broken"
cmp "$scratch/expected-broken" "$out/broken-stdout.txt"
inspect --operation evidence > "$out/after-evidence.json"
jq -e --arg snapshot "$snapshot" '.status=="current" and .receipt_sha256==$snapshot' "$out/after-evidence.json"
jq -n --arg snapshot "$snapshot" '{schema_version:1,task:"draft-errors-Unwrap",baseline_receipt:$snapshot,mode:"scripted_reference_solution",model_calls:0,changed_paths:["chapters/wrapping.adoc","example/main.go","example/stdout.txt","coverage-intent.json"],draft_checks_passed:true,broken_example_rejected:true,release_denied:true,original_evidence_current:true,review_required:true,release_approved:false}' > "$out/outcome.json"
(cd "$out" && sha256sum *.json *.diff *.log *.txt > SHA256SUMS)
echo "A3 rehearsal: coverage gap, prerequisite, four-file draft, registered example, negative and original receipt verified"
