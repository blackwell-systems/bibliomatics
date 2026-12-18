#!/usr/bin/env bash
# Collect the license, notice, dependency and build-identity files that ship
# with every core release artifact (raw binaries, archives and packages).
# Usage: bash scripts/release-notices.sh OUTPUT_DIR VERSION
# The additional notice collection is conservative, not a legal clearance.
set -euo pipefail
out=${1:?output directory required}
version=${2:?version required, for example v0.1.0}
mkdir -p "$out"
goroot=$(go env GOROOT)
dirs=$(mktemp)
notices=$(mktemp)
trap 'rm -f "$dirs" "$notices"' EXIT
: > "$out/GO-DEPENDENCIES.txt"
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  printf '\n[%s]\n' "$target" >> "$out/GO-DEPENDENCIES.txt"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go list -deps ./cmd/bibliomatics >> "$out/GO-DEPENDENCIES.txt"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go list -deps -f '{{.Dir}}' ./cmd/bibliomatics >> "$dirs"
done
cp LICENSE "$out/LICENSE.txt"
cp NOTICE "$out/NOTICE.txt"
cp "$goroot/LICENSE" "$out/GO-LICENSE.txt"
if [ -f "$goroot/PATENTS" ]; then
  cp "$goroot/PATENTS" "$out/GO-PATENTS.txt"
fi
# Include notices from the Go source directories used across all targets,
# including ancestors of vendored standard-library packages.
while IFS= read -r dir; do
  while [[ "$dir" == "$goroot/src/"* ]]; do
    find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'NOTICE*' -o -iname 'COPYING*' -o -iname 'PATENTS*' \) -print >> "$notices"
    dir=$(dirname "$dir")
  done
done < <(sort -u "$dirs")
{
  printf 'Additional Go source notices for the dependency directories and their ancestors.\n'
  printf 'This conservative collection is not an exhaustive license audit.\n'
  while IFS= read -r notice; do
    printf '\n--- %s ---\n' "${notice#"$goroot/"}"
    cat "$notice"
    printf '\n'
  done < <(sort -u "$notices")
} > "$out/GO-SOURCE-NOTICES.txt"
printf 'version=%s\ncommit=%s\n' "$version" "$(git rev-parse HEAD)" > "$out/BUILD-INFO.txt"
go version >> "$out/BUILD-INFO.txt"
