#!/usr/bin/env bash
set -euo pipefail
bin=./build/bibliomatics
root=examples/multi-language-book
out=build/multi-language-book
mkdir -p "$out"
go version
python3 --version
node --version
"$bin" check --root "$root" --run-examples --release --report "$out/diagnostics.json"
jq -e '.blocking == 0 and .check_scope.examples_requested == true' "$out/diagnostics.json"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$root/." "$tmp/"
printf 'wrong output\n' > "$tmp/stdout.txt"
status=0
"$bin" check --root "$tmp" --run-examples --report "$out/failure.json" || status=$?
test "$status" = 1
jq -e '[.diagnostics[] | select(.rule == "example-execution" and .message == "stdout differs from golden" and .disposition == "blocking")] | length == 3' "$out/failure.json"
