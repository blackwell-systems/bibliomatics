#!/usr/bin/env bash
# GoReleaser post-build hook: require every distributed binary to be byte for
# byte identical to the binary that passed the release verification suites
# (dist/SHA256SUMS from the package job). Builds are reproducible, so any
# difference means the distribution build diverged and must not be published.
# Usage: bash scripts/release-verify-binary.sh PATH OS ARCH
set -euo pipefail
path=${1:?binary path required}
os=${2:?os required}
arch=${3:?arch required}
version="v$(cat VERSION)"
name="bibliomatics-$version-$os-$arch"
if [ "$os" = windows ]; then name="$name.exe"; fi
sums=dist/SHA256SUMS
if [ ! -f "$sums" ]; then
  if [ "${RELEASE_REQUIRE_VERIFIED:-}" = 1 ]; then
    echo "release-verify-binary: $sums is required but missing" >&2
    exit 1
  fi
  echo "release-verify-binary: $sums not present; skipping identity check for $name" >&2
  exit 0
fi
want=$(awk -v n="$name" '$2 == n || $2 == "*" n { print $1 }' "$sums")
if [ -z "$want" ]; then
  echo "release-verify-binary: no verified checksum for $name" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  got=$(sha256sum "$path" | awk '{ print $1 }')
else
  got=$(shasum -a 256 "$path" | awk '{ print $1 }')
fi
if [ "$got" != "$want" ]; then
  echo "release-verify-binary: $path ($got) differs from verified $name ($want)" >&2
  exit 1
fi
echo "release-verify-binary: $name identical to the verified build"
