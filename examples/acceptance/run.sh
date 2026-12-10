#!/usr/bin/env bash
# Trusted public fixture only. No release approval is generated.
set -euo pipefail
export LC_ALL=C TZ=UTC
export PATH="$(ruby -r rubygems -e 'print Gem.user_dir')/bin:$PATH"
export SOURCE_DATE_EPOCH=1767225600
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tool=$(realpath "${1:?bibliomatics binary required}")
out=$(realpath -m "${2:?new output directory required}")
renderer=$(realpath "${3:?Vivliostyle executable required}")
image=${BOOKTOOL_PARSER_IMAGE:-booktool-parser:local}
browser=${BOOKTOOL_BROWSER:-chrome@143.0.7499.192}
mkdir "$out"
# A bound run passes the identity measured immediately before execution.
expected_identity=${4:-}
bash "$here/identify.sh" "$tool" "$renderer" > "$out/toolchain.txt"
if [ -n "$expected_identity" ]; then
  cmp "$expected_identity" "$out/toolchain.txt"
fi
"$tool" assets --dir "$out/assets"
"$tool" check --root "$here" --parser-image "$image" --run-examples --release --report "$out/diagnostics.json" --editorial-report "$out/editorial.json" --dependency-report "$out/dependency-graph.json"
"$tool" dependencies --root "$here" --parser-image "$image" --entry book.adoc --manifest > "$out/dependencies.json"
# Verify the actual parser dependency closure is represented by this plan.
if [ -n "$expected_identity" ]; then
  jq -e --slurpfile plan "$here/evidence-plan.json" '
    all(.required[]; ("examples/acceptance/" + .) as $p | any($plan[0].inputs[]; . as $i | $p == $i or ($p | startswith($i + "/")))) and
    all(.missing_optional[]; ("examples/acceptance/" + .) as $p | any($plan[0].optional_inputs[]; . == $p))
  ' "$out/dependencies.json"
fi
"$tool" parse --root "$here" --entry book.adoc --image "$image" --output "$out/document.json"
"$tool" document --input "$out/document.json" --registry "$here/claims.json" --registry "$here/findings.json" --report "$out/document-check.json"
# Recorded reviews, projected onto this snapshot and sealed for readiness.
"$tool" reviews status --document "$out/document.json" --reviews "$here/reviews.json" --findings "$here/findings.json" --root "$here" --config bookcheck.json --report "$out/reviews.json" > /dev/null
# Verified claims bound to their content, projected onto this snapshot.
"$tool" claims status --root "$here" --registry claims.json --document "$out/document.json" --config bookcheck.json --report "$out/claim-status.json" > /dev/null
"$tool" concepts --document "$out/document.json" --registry "$here/concepts.json" --report "$out/concepts.json" --dot "$out/concepts.dot" --release
"$tool" inventory --go-package errors --output "$out/inventory.json"
jq --slurpfile intent "$here/coverage-intent.json" '{schema_version:1,scope,rows:$intent[0]}' "$out/inventory.json" > "$out/coverage-plan.json"
"$tool" coverage --inventory "$out/inventory.json" --plan "$out/coverage-plan.json" --document "$out/document.json" --report "$out/coverage.json"
jq -e '.errors == [] and .states.drafted == 3 and .complete == false' "$out/coverage.json"
status=0
"$tool" coverage --inventory "$out/inventory.json" --plan "$out/coverage-plan.json" --document "$out/document.json" --report "$out/coverage-release-negative.json" --release || status=$?
test "$status" = 1
"$tool" index --input "$out/document.json" --concepts "$here/concepts.json" --subjects "$here/subjects.json" --coverage "$out/coverage.json" --json "$out/indexes.json" --adoc "$out/indexes.adoc"
jq -e '(.glossary|length)==2 and (.subjects|length)==2 and (.packages|length)==1 and (.apis|length)==2' "$out/indexes.json"

render() {
  local name=$1 theme=$2 dir="$out/$1"
  mkdir "$dir"
  cp -R "$here/chapters" "$here/example" "$dir/"
  cp "$here/book.adoc" "$dir/book.adoc"
  cat "$out/indexes.adoc" >> "$dir/book.adoc"
  cat "$here/layout.css" "$out/assets/print_index.css" "$here/index-layout.css" "$here/$theme.css" > "$dir/layout.css"
  (
    cd "$dir"
    BOOKTOOL_PRINT_INDEX_TARGETS="$dir/index-targets.json" asciidoctor -r "$out/assets/print_index.rb" -b html5 -a stylesheet=layout.css -a linkcss -a 'webfonts!' -o book.html book.adoc
    "$renderer" build book.html --browser "$browser" -o book.raw.pdf
  )
  # Explicit publishing stage, not verifier normalization: preserve the raw
  # renderer output and set only the two volatile Info dates before finalizing.
  local date_value
  date_value="u:$(date -u -d "@$SOURCE_DATE_EPOCH" +D:%Y%m%d%H%M%SZ)"
  qpdf --json=2 --json-key=qpdf --json-stream-data=none "$dir/book.raw.pdf" |
    jq -e --arg date "$date_value" '
      .qpdf[1].trailer.value["/Info"] as $info |
      ("obj:" + $info) as $key |
      .qpdf[1][$key].value as $old |
      if ($old|type) != "object" or ($old["/CreationDate"]|type) != "string" or ($old["/ModDate"]|type) != "string"
      then error("Expected renderer Info dictionary and dates")
      else {qpdf:[.qpdf[0],{($key):{value:($old + {"/CreationDate":$date,"/ModDate":$date})}}]} end
    ' > "$dir/metadata-update.json"
  qpdf --deterministic-id --update-from-json="$dir/metadata-update.json" "$dir/book.raw.pdf" "$dir/book.pdf"
  qpdf --check "$dir/book.pdf"
  "$tool" pdf-compare --mode edition --reference "$dir/book.raw.pdf" --candidate "$dir/book.pdf" --report "$dir/finalization-edition.json"
  "$tool" visual --reference "$dir/book.raw.pdf" --candidate "$dir/book.pdf" --report "$dir/finalization-visual.json"
  pdfinfo -dests "$dir/book.pdf" > "$dir/destinations.txt"
  # The pinned renderer namespaces local targets using its document URL.
  # The index heading itself is not linked, so find its unique physical page
  # by its exact heading line rather than assuming every HTML ID is exported.
  pdftotext -layout "$dir/book.pdf" "$dir/extracted.txt"
  local indexpage
  indexpage=$(awk 'BEGIN { RS="\f" } { n=split($0,lines,"\n"); for(i=1;i<=n;i++) if(lines[i] ~ /^[[:space:]]*Index[[:space:]]*$/) print NR }' "$dir/extracted.txt")
  [[ "$indexpage" =~ ^[1-9][0-9]*$ ]] || { echo "Expected exactly one Index heading, got: $indexpage" >&2; return 1; }
  local prefix="viv-id-http:003a:002f:002flocalhost:003a13000:002fvivliostyle:002fbook:002ehtml:0023"
  jq --argjson page "$indexpage" --arg prefix "$prefix" '{schema_version:1,embedded_fonts:true,internal_links:true,min_internal_links:3,print_index:{first_numbered_page:1,first_label:1,entries:[.entries[]|.+{page:$page}|.destinations|=map($prefix+.)]}}' "$dir/index-targets.json" > "$dir/expectations.json"
  # A real target-counter result must differ from fallback occurrence 1.
  "$tool" pdf-verify --input "$dir/book.pdf" --manifest "$dir/expectations.json" --report "$dir/preflight.json"
  jq -e 'any(.print_index[]; .term == "Wrapping" and .expected[0] > 1 and .passed)' "$dir/preflight.json"
}
render light light
render dark dark
render repeat light
cp "$out/light/preflight.json" "$out/pdf-light.json"
cp "$out/dark/preflight.json" "$out/pdf-dark.json"
# Generate passive, bounded page rasters during the trusted publishing run.
# The reader never invokes Poppler. Fixed labels avoid arbitrary paths.
for edition in light dark; do
  dir="$out/$edition"
  mkdir "$dir/preview"
  pages=$(jq -er '.pages' "$dir/preflight.json")
  digest=$(sha256sum "$dir/book.pdf" | cut -d' ' -f1)
  jq -e --arg digest "$digest" '.pdf_sha256 == $digest' "$dir/preflight.json"
  for page in $(seq 1 "$pages"); do
    pdftoppm -f "$page" -l "$page" -singlefile -scale-to 1200 -png "$dir/book.pdf" "$dir/preview/page-$page"
    test -s "$dir/preview/page-$page.png"
    test "$(wc -c < "$dir/preview/page-$page.png")" -le 1048576
  done
  jq -n --arg digest "$digest" --argjson pages "$pages" '{schema_version:1,pdf_sha256:$digest,pages:$pages}' > "$dir/preview.json"
done
"$tool" pdf-compare --mode edition --reference "$out/light/book.pdf" --candidate "$out/dark/book.pdf" --report "$out/edition-comparison.json"
"$tool" visual --reference "$out/light/book.pdf" --candidate "$out/repeat/book.pdf" --report "$out/repeat-visual-smoke.json"
# Keep raw repeat comparison as evidence. The final deliverables themselves
# must pass strict byte comparison, without any comparator exceptions.
status=0
"$tool" pdf-compare --mode bytes --reference "$out/light/book.raw.pdf" --candidate "$out/repeat/book.raw.pdf" --report "$out/raw-reproducibility.json" || status=$?
test -s "$out/raw-reproducibility.json"
if [ "$status" -ne 0 ]; then
  test "$status" = 1
  jq -e '.mode == "bytes" and .passed == false and (.findings|length)==1 and .findings[0].rule == "byte-identity"' "$out/raw-reproducibility.json"
fi
"$tool" pdf-compare --mode bytes --reference "$out/light/book.pdf" --candidate "$out/repeat/book.pdf" --report "$out/reproducibility.json"
# Check that an incorrect numbering contract fails on the actual rendered PDF.
jq '.print_index.first_label += 1' "$out/light/expectations.json" > "$out/wrong-index.json"
status=0
"$tool" pdf-verify --input "$out/light/book.pdf" --manifest "$out/wrong-index.json" --report "$out/wrong-index-report.json" || status=$?
test "$status" = 1
jq -e 'any(.findings[]; .rule == "print-index")' "$out/wrong-index-report.json"
"$tool" quality --build-dir "$out" --json "$out/quality.json" --html "$out/quality.html"
jq -e '.release_approved == false and .stages[2].status == "incomplete" and .stages[4].status == "not-run" and .stages[5].status == "not-run" and .stages[6].status == "pass" and .stages[7].status == "pass" and .stages[8].status == "pass" and .stages[9].status == "pass"' "$out/quality.json"
# Final delivered PDFs must be identical, not an approved visual baseline.
jq -e '.passed' "$out/reproducibility.json"
# Re-measure after rendering so a changed effective environment cannot
# produce a successful receipt. Keep the second measurement as evidence.
bash "$here/identify.sh" "$tool" "$renderer" > "$out/toolchain-after.txt"
cmp "$out/toolchain.txt" "$out/toolchain-after.txt"
