#!/usr/bin/env bash
# Candidate packaging only. This script never publishes.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root/mcp"
version="v$(cat ../VERSION)"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
commit=$(git rev-parse HEAD)
if [ -n "${GITHUB_SHA:-}" ]; then test "$commit" = "$GITHUB_SHA"; fi
out="$root/dist-mcp"
test ! -e "$out"
mkdir "$out"
go mod verify
goroot=$(go env GOROOT)
modcache=$(go env GOMODCACHE)
dirs=$(mktemp)
notices=$(mktemp)
trap 'rm -f "$dirs" "$notices"' EXIT
go list -mod=readonly -m all > "$out/MODULES.txt"
go list -mod=readonly -m -f '{{.Dir}}' all | while IFS= read -r dir; do
  if [[ "$dir" == "$modcache/"* ]]; then
    find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'NOTICE*' -o -iname 'COPYING*' -o -iname 'PATENTS*' \) -print
  fi
done >> "$notices"
: > "$out/GO-DEPENDENCIES.txt"
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  name="bibliomatics-mcp-$version-$os-$arch"
  if [ "$os" = windows ]; then name="$name.exe"; fi
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -o "$out/$name" ./cmd/bibliomatics-mcp
  test -s "$out/$name"
  go version -m "$out/$name" | grep -F "vcs.revision=$commit"
  printf '\n[%s]\n' "$target" >> "$out/GO-DEPENDENCIES.txt"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go list -mod=readonly -deps ./cmd/bibliomatics-mcp >> "$out/GO-DEPENDENCIES.txt"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go list -mod=readonly -deps -f '{{.Dir}}' ./cmd/bibliomatics-mcp >> "$dirs"
done
"$out/bibliomatics-mcp-$version-linux-amd64" --help
cp ../LICENSE "$out/LICENSE.txt"
cp "$goroot/LICENSE" "$out/GO-LICENSE.txt"
if [ -f "$goroot/PATENTS" ]; then cp "$goroot/PATENTS" "$out/GO-PATENTS.txt"; fi
while IFS= read -r dir; do
  while [[ "$dir" == "$goroot/src/"* || "$dir" == "$modcache/"* ]]; do
    if [ -d "$dir" ]; then
      find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'NOTICE*' -o -iname 'COPYING*' -o -iname 'PATENTS*' \) -print >> "$notices"
    fi
    dir=$(dirname "$dir")
  done
done < <(sort -u "$dirs")
{
  printf 'Conservative Go source and module notice inventory; not legal clearance.\n'
  while IFS= read -r notice; do
    label=$notice
    if [[ "$notice" == "$goroot/"* ]]; then label="GOROOT/${notice#"$goroot/"}"; fi
    if [[ "$notice" == "$modcache/"* ]]; then label="GOMODCACHE/${notice#"$modcache/"}"; fi
    printf '\n--- %s ---\n' "$label"
    cat "$notice"
    printf '\n'
  done < <(sort -u "$notices")
} > "$out/THIRD-PARTY-NOTICES.txt"
grep -F 'GOMODCACHE/github.com/modelcontextprotocol/go-sdk@v1.9.0/' "$out/THIRD-PARTY-NOTICES.txt"
printf 'version=%s\ncommit=%s\n' "$version" "$commit" > "$out/BUILD-INFO.txt"
go version >> "$out/BUILD-INFO.txt"
(cd "$out" && sha256sum bibliomatics-mcp-* *.txt > SHA256SUMS && sha256sum -c SHA256SUMS)
