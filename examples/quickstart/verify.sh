#!/usr/bin/env bash
# Trusted, small inspection example; no renderer or PDF tools required.
set -euo pipefail
out=${1:?new output directory required}
identity() {
  go version
  docker image inspect --format '{{.Id}}' booktool-parser:local
}
identity | cmp - build/quickstart-toolchain.txt
mkdir "$out"
build/booktool check --root examples/quickstart --run-examples --release --report "$out/diagnostics.json" --editorial-report "$out/editorial.json" --dependency-report "$out/dependency-graph.json"
build/booktool parse --root examples/quickstart --entry book.adoc --image booktool-parser:local --output "$out/document.json"
build/booktool dependencies --root examples/quickstart --entry book.adoc --manifest > "$out/dependencies.json"
build/booktool document --input "$out/document.json" --registry examples/quickstart/claims.json --registry examples/quickstart/findings.json --report "$out/document-check.json"
build/booktool concepts --document "$out/document.json" --registry examples/quickstart/concepts.json --report "$out/concepts.json" --release
identity | cmp - build/quickstart-toolchain.txt
