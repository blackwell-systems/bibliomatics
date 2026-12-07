#!/bin/sh
# Bibliomatics installer for Linux and macOS.
# Usage: curl -fsSL https://raw.githubusercontent.com/blackwell-systems/bibliomatics/main/install.sh | sh
#
# Environment overrides:
#   INSTALL_DIR   destination directory (default: /usr/local/bin)
#   VERSION       version to install, for example v0.1.0 (default: latest release)
#
# The download is verified against the release's checksums.txt; installation
# stops if the checksum is missing or does not match.

set -eu

REPO="blackwell-systems/bibliomatics"
BINARY="bibliomatics"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"

OS=$(uname -s)
case "$OS" in
  Linux*)  OS="Linux" ;;
  Darwin*) OS="Darwin" ;;
  *) echo "Error: unsupported OS: $OS (on Windows use Scoop or the release zip)" >&2; exit 1 ;;
esac

ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64)  ARCH="x86_64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Error: unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

VERSION="${VERSION:-}"
if [ -z "$VERSION" ]; then
  VERSION=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    | grep '"tag_name"' \
    | sed -E 's/.*"tag_name": *"([^"]+)".*/\1/')
fi
if [ -z "$VERSION" ]; then
  echo "Error: could not determine the latest release" >&2
  exit 1
fi
case "$VERSION" in
  v*) ;;
  *) VERSION="v$VERSION" ;;
esac

VERSION_NUM="${VERSION#v}"
FILENAME="${BINARY}_${VERSION_NUM}_${OS}_${ARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"

echo "Installing ${BINARY} ${VERSION} (${OS}/${ARCH}) to ${INSTALL_DIR}/${BINARY}"

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

curl -fsSL "${BASE_URL}/${FILENAME}" -o "${TMP}/${FILENAME}"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP}/checksums.txt"

cd "$TMP"
EXPECTED=$(awk -v f="$FILENAME" '$2 == f { print $1 }' checksums.txt)
if [ -z "$EXPECTED" ]; then
  echo "Error: no checksum for ${FILENAME} in checksums.txt" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL=$(sha256sum "$FILENAME" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
  ACTUAL=$(shasum -a 256 "$FILENAME" | awk '{ print $1 }')
else
  echo "Error: sha256sum or shasum is required to verify the download" >&2
  exit 1
fi
if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "Error: checksum mismatch for ${FILENAME}" >&2
  exit 1
fi

tar -xzf "$FILENAME" "$BINARY"
chmod +x "$BINARY"
if [ -w "$INSTALL_DIR" ]; then
  mv "$BINARY" "${INSTALL_DIR}/${BINARY}"
else
  echo "  ${INSTALL_DIR} is not writable; using sudo"
  sudo mv "$BINARY" "${INSTALL_DIR}/${BINARY}"
fi

echo ""
echo "Installed ${BINARY} ${VERSION} to ${INSTALL_DIR}/${BINARY}"
echo "Next: run '${BINARY} doctor' to check Docker and the parser setup."
