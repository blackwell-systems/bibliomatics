#!/usr/bin/env bash
# Explicit operator action: execute the trusted public quickstart, then inspect.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
test -z "$(git status --porcelain)" || { echo 'Use a clean reviewed checkout.' >&2; exit 1; }
test "$(go env GOVERSION)" = go1.27.4 || { echo 'Use Go 1.27.4.' >&2; exit 1; }
mkdir -p build
docker image inspect booktool-parser:local >/dev/null
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o build/bibliomatics ./cmd/bibliomatics
mkdir -p -m 700 build/parser-scratch
export BIBLIOMATICS_PARSER_TMPDIR="$PWD/build/parser-scratch"
{
  go version
  docker image inspect --format '{{.Id}}' booktool-parser:local
} > build/quickstart-toolchain.txt
parent=$(mktemp -d "build/studio-XXXXXXXX")
run="$parent/run"
plan=examples/quickstart/verification.json
build/bibliomatics evidence run --root . --plan "$plan" --run-dir "$run"
build/bibliomatics evidence verify --root . --plan "$plan" --run-dir "$run"
build/bibliomatics inspect --plan "$plan" --run-dir "$run" --edition quickstart --operation overview
exec build/bibliomatics serve --root . --plan "$plan" --run-dir "$run" --edition quickstart --allow all-read
